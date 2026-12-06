package manager

import (
	"fmt"
	"time"

	"auto-up-cskb/internal/desktop"
	"auto-up-cskb/internal/model"
	"auto-up-cskb/internal/socket"
	"auto-up-cskb/internal/store"
)

const (
	defaultStartupTimeoutMs = 45000
	defaultMaxRestarts10Min = 6
)

func (m *Manager) supervisorLoop() {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
			m.tickSupervisor()
		}
	}
}

func (m *Manager) tickSupervisor() {
	if !store.RuntimeIntegrityOK() {
		m.StopAllTabs()
		return
	}

	desktop.CloseCrashDialogs()
	if m.tickMaintenanceProbe(time.Now()) {
		return
	}
	cfg := m.store.GetSettings()
	accounts := m.store.GetAccounts()

	// 1. Watchdog Trade Hub (timeout chống kẹt phiên GD + đóng tab ngủ đông treo + xếp lịch mới).
	m.applyTradeEffects(m.tradeHub.Tick(accounts, cfg))

	// 2. Giám sát PID, treo cửa sổ, mất nhịp tim (check-lag/check-dis), và đo/dọn RAM.
	now := model.NowUnixMs()
	nowTime := time.Now()
	heartbeatLimitMs := int64(cfg.CheckLagSec+30) * 1000
	if heartbeatLimitMs < 75000 {
		heartbeatLimitMs = 75000
	}

	accMap := make(map[string]model.Account, len(accounts))
	for _, a := range accounts {
		accMap[a.ID] = a
	}

	m.mu.Lock()
	shouldSampleRam := nowTime.Sub(m.lastRamSampleAt) >= 10*time.Second
	if shouldSampleRam {
		m.lastRamSampleAt = nowTime
	}

	var deadOrHung []string
	var exitedUnexpectedly []string
	var headlessTrimPIDs []int

	for id, rt := range m.runtimes {
		acc, exists := accMap[id]
		if !exists {
			delete(m.runtimes, id)
			delete(m.desiredRunning, id)
			delete(m.wokenHelpers, id)
			delete(m.restartTimes, id)
			delete(m.fatalErrors, id)
			delete(m.headlessLastTrimAt, id)
			continue
		}
		if !rt.Running {
			rt.RamMB = 0
			continue
		}
		if rt.PID > 0 && ((m.isSwarmPID(rt.PID) && !m.swarm.IsAlive()) || (!m.isSwarmPID(rt.PID) && !desktop.IsProcessAlive(rt.PID))) {
			rt.Running = false
			rt.Connected = false
			rt.PID = 0
			rt.HWND = 0
			rt.RamMB = 0
			rt.ActiveSessionID = ""
			if rt.FSMState != "ERROR" {
				if acc.Role == model.RoleFarmer && m.desiredRunning[id] {
					rt.FSMState = "IDLE"
					rt.StatusText = "Tab vừa thoát — Watchdog chuẩn bị mở lại..."
					exitedUnexpectedly = append(exitedUnexpectedly, id)
				} else if acc.Role == model.RoleStorage || acc.Role == model.RoleSupplier {
					rt.FSMState = "SLEEP_OFF"
					rt.StatusText = "Ngủ đông chờ gọi"
					delete(m.wokenHelpers, id)
				} else {
					rt.FSMState = "IDLE"
					rt.StatusText = "Tiến trình đã thoát"
				}
			}
			continue
		}

		if !rt.Connected && now-rt.StartedAt > defaultStartupTimeoutMs {
			deadOrHung = append(deadOrHung, id)
			continue
		}
		if !rt.Headless && rt.HWND != 0 && desktop.IsWindowHung(rt.HWND) && now-rt.LastHeartbeat > 25000 {
			deadOrHung = append(deadOrHung, id)
			continue
		}
		if rt.Connected && now-rt.LastHeartbeat > heartbeatLimitMs {
			deadOrHung = append(deadOrHung, id)
			continue
		}

		if rt.Headless && rt.Connected && rt.PID > 0 && !m.isSwarmPID(rt.PID) && now-rt.StartedAt > 15000 {
			if lastT := m.headlessLastTrimAt[id]; lastT.IsZero() || nowTime.Sub(lastT) >= 90*time.Second {
				m.headlessLastTrimAt[id] = nowTime
				headlessTrimPIDs = append(headlessTrimPIDs, rt.PID)
			}
		}
		if shouldSampleRam && rt.PID > 0 {
			if m.isSwarmPID(rt.PID) {
				rt.RamMB = 1
			} else if mb := desktop.GetProcessMemoryMB(rt.PID); mb > 0 {
				rt.RamMB = mb
			}
		}
	}
	m.mu.Unlock()

	for _, pid := range headlessTrimPIDs {
		desktop.TrimProcessWorkingSet(pid)
	}
	for _, id := range exitedUnexpectedly {
		m.recordRestart(id)
		if acc, ok := accMap[id]; ok {
			m.addLog("WARN", acc.Username, "Phát hiện tab Acc Up tự thoát/crash → Watchdog 24/7 chuẩn bị mở lại!")
		}
		m.applyTradeEffects(m.tradeHub.OnDisconnect(id, accounts, cfg))
		m.emitAccount(id)
	}
	for _, id := range deadOrHung {
		acc, ok := accMap[id]
		if ok && acc.Role == model.RoleFarmer {
			m.recordRestart(id)
			m.addLog("WARN", acc.Username, "Watchdog phát hiện tab đơ/mất nhịp tim → khởi động lại!")
			m.stopOneInternal(id, "Watchdog diệt tab đơ (sẽ tự mở lại)", true)
		} else {
			m.addLog("WARN", id, "Tab helper treo/mất kết nối → đóng gọn & giải phóng phiên")
			m.stopOneInternal(id, "Tab helper treo — đã đóng", false)
		}
		m.applyTradeEffects(m.tradeHub.OnDisconnect(id, accounts, cfg))
		m.emitAccount(id)
	}

	// 3. Watchdog 24/7 Auto-Reopen: CHỈ áp dụng cho Acc Up (farmer) đang trong desiredRunning.
	// TUYỆT ĐỐI KHÔNG tự mở lại Acc Chứa / Acc Bơm đang ngủ đông!
	m.reopenDesiredFarmers(accMap, cfg)
}

func (m *Manager) reopenDesiredFarmers(accMap map[string]model.Account, cfg model.Settings) {
	m.mu.RLock()
	canLaunchNow := !time.Now().Before(m.nextLaunchAt)
	activeTabs := m.countActiveNonHelperTabsLocked()
	desiredIDs := make([]string, 0, len(m.desiredRunning))
	for id, want := range m.desiredRunning {
		if want {
			desiredIDs = append(desiredIDs, id)
		}
	}
	m.mu.RUnlock()

	if !canLaunchNow || len(desiredIDs) == 0 || (cfg.MaxTabs > 0 && activeTabs >= cfg.MaxTabs) {
		return
	}

	for _, id := range desiredIDs {
		acc, exists := accMap[id]
		if !exists || acc.Role != model.RoleFarmer || !acc.Enabled {
			m.mu.Lock()
			delete(m.desiredRunning, id)
			m.mu.Unlock()
			continue
		}

		m.mu.RLock()
		rt, ok := m.runtimes[id]
		isRunning := (ok && rt.Running) || m.launching[id]
		fatalReason, isFatal := m.fatalErrors[id]
		m.mu.RUnlock()
		if isRunning {
			continue
		}
		if isFatal {
			m.mu.Lock()
			delete(m.desiredRunning, id)
			r := m.getOrCreateRuntimeLocked(id)
			r.FSMState = "ERROR"
			r.LastError = fatalReason
			r.StatusText = fatalReason
			m.mu.Unlock()
			m.emitAccount(id)
			continue
		}
		if m.isCircuitOpen(id, defaultMaxRestarts10Min) {
			m.mu.Lock()
			delete(m.desiredRunning, id)
			r := m.getOrCreateRuntimeLocked(id)
			r.FSMState = "ERROR"
			r.LastError = fmt.Sprintf("Tạm ngưng (tự mở lại quá %d lần/10p)", defaultMaxRestarts10Min)
			r.StatusText = r.LastError
			m.mu.Unlock()
			m.addLog("ERROR", acc.Username, "Circuit breaker kích hoạt — dừng tự relog để tránh spam")
			m.emitAccount(id)
			continue
		}

		m.addLog("INFO", acc.Username, "Watchdog 24/7 tự mở lại tab Acc Up...")
		if err := m.startOneInternal(id, false, nil); err == nil {
			delay := time.Duration(cfg.StaggerMs) * time.Millisecond
			if delay < 1500*time.Millisecond {
				delay = 1500 * time.Millisecond
			}
			m.mu.Lock()
			m.nextLaunchAt = time.Now().Add(delay)
			m.mu.Unlock()
		}
		return
	}
}

// SendHotCommand gửi lệnh điều khiển nóng (pause, resume, sync_inventory, toggle_black_screen...) xuống các tab đang nối.
func (m *Manager) SendHotCommand(ids []string, action string, extra map[string]interface{}) int {
	payload := map[string]interface{}{"action": action}
	for k, v := range extra {
		payload[k] = v
	}
	sent := 0
	for _, id := range ids {
		if err := m.hub.SendTo(id, socket.ServerCmd{Cmd: "cmd", Data: payload}); err == nil {
			sent++
		}
	}
	return sent
}
