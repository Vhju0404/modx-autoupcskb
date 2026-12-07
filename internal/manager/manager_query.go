package manager

import (
	"fmt"
	"strings"
	"time"

	"auto-up-cskb/internal/desktop"
	"auto-up-cskb/internal/model"
	"auto-up-cskb/internal/notify"
	"auto-up-cskb/internal/proxy"
	"auto-up-cskb/internal/socket"
	"auto-up-cskb/internal/tradehub"
)

// DashboardSummary chỉ số tổng quan cho /api/state khớp 1-1 docs/PROTOCOL.md.
type DashboardSummary struct {
	TotalFarmers             int   `json:"total_farmers"`
	RunningFarmers           int   `json:"running_farmers"`
	TotalStorages            int   `json:"total_storages"`
	StorageFullCount         int   `json:"storage_full_count"`
	StorageAvailableCount    int   `json:"storage_available_count"`
	StorageRemainingCapacity int   `json:"storage_remaining_capacity"`
	TotalSuppliers           int   `json:"total_suppliers"`
	SupplierEmptyCount       int   `json:"supplier_empty_count"`
	TotalCSKBStored          int   `json:"total_cskb_stored"`
	TotalCSKBBagFarmers      int   `json:"total_cskb_bag_farmers"`
	TotalMaydoStock          int   `json:"total_maydo_stock"`
	ActiveTrades             int   `json:"active_trades"`
	QueuedTrades             int   `json:"queued_trades"`
	WebPort                  int    `json:"web_port"`
	SocketPort               int    `json:"socket_port"`
	ServerTimestamp          int64  `json:"server_timestamp"`
	InMaintenance            bool   `json:"in_maintenance"`
	MaintReason              string `json:"maint_reason,omitempty"`
}

func (m *Manager) GetAccountRows(roleFilter, serverFilter string) []model.AccountRow {
	accs := m.store.GetAccounts()
	servers := m.store.GetServers()
	proxies := m.store.GetProxies()

	svMap := make(map[string]string, len(servers))
	for _, s := range servers {
		svMap[s.ID] = s.Name
	}
	prxMap := make(map[string]model.ProxyItem, len(proxies))
	for _, p := range proxies {
		prxMap[p.ID] = p
	}

	roleFilter = strings.TrimSpace(roleFilter)
	serverFilter = strings.TrimSpace(serverFilter)

	m.mu.RLock()
	defer m.mu.RUnlock()

	rows := make([]model.AccountRow, 0, len(accs))
	for _, a := range accs {
		if roleFilter != "" && !strings.EqualFold(a.Role, roleFilter) {
			continue
		}
		if serverFilter != "" && !strings.EqualFold(a.Server, serverFilter) {
			continue
		}
		rows = append(rows, m.buildRowLocked(a, svMap, prxMap))
	}
	return rows
}

func (m *Manager) GetAccountRow(accountID string) (model.AccountRow, bool) {
	acc, ok := m.store.GetAccountByID(accountID)
	if !ok {
		return model.AccountRow{}, false
	}
	servers := m.store.GetServers()
	proxies := m.store.GetProxies()
	svMap := make(map[string]string, len(servers))
	for _, s := range servers {
		svMap[s.ID] = s.Name
	}
	prxMap := make(map[string]model.ProxyItem, len(proxies))
	for _, p := range proxies {
		prxMap[p.ID] = p
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.buildRowLocked(acc, svMap, prxMap), true
}

func (m *Manager) buildRowLocked(a model.Account, svMap map[string]string, prxMap map[string]model.ProxyItem) model.AccountRow {
	var rt model.AccountRuntime
	if existing, ok := m.runtimes[a.ID]; ok {
		rt = *existing
		if len(existing.LearnedSkills) > 0 {
			rt.LearnedSkills = append([]model.SkillInfo(nil), existing.LearnedSkills...)
		}
		if len(existing.RecentEvents) > 0 {
			rt.RecentEvents = append([]string(nil), existing.RecentEvents...)
		}
	} else {
		state := "IDLE"
		status := ""
		if a.Role == model.RoleStorage || a.Role == model.RoleSupplier {
			state = "SLEEP_OFF"
			status = "Ngủ đông chờ gọi"
		}
		rt = model.AccountRuntime{
			AccountID:  a.ID,
			CharID:     a.CharID,
			CharName:   a.CharName,
			BagCSKB:    a.BagCSKB,
			BoxCSKB:    a.BoxCSKB,
			BagMaydo:   a.BagMaydo,
			BoxMaydo:   a.BoxMaydo,
			BagFree:    a.BagFree,
			BoxFree:    a.BoxFree,
			FSMState:   state,
			StatusText: status,
		}
	}

	safeAcc := a
	safeAcc.Password = ""
	safeAcc.PasswordEnc = ""

	prxLabel := "Home (IP gốc)"
	prxStatus := "live"
	if strings.TrimSpace(a.CustomProxy) != "" {
		if cp, err := proxy.ParseLine(a.CustomProxy, "http"); err == nil {
			prxLabel = fmt.Sprintf("%s:%d (riêng)", cp.Host, cp.Port)
		} else {
			prxLabel = "Proxy riêng (lỗi)"
			prxStatus = "die"
		}
	} else if a.ProxyID == "" || a.ProxyID == "home" {
		prxLabel = "Home (IP gốc)"
	} else if a.ProxyID == "auto" {
		if rt.ActiveProxy != "" {
			prxLabel = rt.ActiveProxy
		} else if len(prxMap) > 0 {
			prxLabel = "Tự động"
		}
	} else if p, ok := prxMap[a.ProxyID]; ok {
		prxLabel = fmt.Sprintf("%s:%d", p.Host, p.Port)
		prxStatus = p.Status
	}

	svName := svMap[a.Server]
	if svName == "" {
		svName = strings.ToUpper(a.Server)
	}

	return model.AccountRow{
		Account:     safeAcc,
		Runtime:     rt,
		ServerName:  svName,
		ProxyLabel:  prxLabel,
		ProxyStatus: prxStatus,
	}
}

func (m *Manager) GetSummary(webPort int) DashboardSummary {
	rows := m.GetAccountRows("", "")
	cfg := m.store.GetSettings()
	maxStack := cfg.MaxStack
	if maxStack <= 0 {
		maxStack = tradehub.DefaultMaxStack
	}
	tradeSnap := m.tradeHub.Snapshot()
	if webPort <= 0 {
		webPort = cfg.WebPort
	}

	inMaint, maintReason := m.GetMaintenanceStatus()
	sum := DashboardSummary{
		ActiveTrades:    len(tradeSnap.ActiveSessions),
		QueuedTrades:    len(tradeSnap.Queue),
		WebPort:         webPort,
		SocketPort:      m.hub.Port(),
		ServerTimestamp: model.NowUnixMs(),
		InMaintenance:   inMaint,
		MaintReason:     maintReason,
	}

	for _, r := range rows {
		acc := r.Account
		rt := r.Runtime
		bagCSKB := acc.BagCSKB
		boxCSKB := acc.BoxCSKB
		bagMaydo := acc.BagMaydo
		boxMaydo := acc.BoxMaydo
		if rt.Connected {
			bagCSKB = rt.BagCSKB
			bagMaydo = rt.BagMaydo
			if rt.BoxMax > 0 || rt.BoxCSKB > 0 {
				boxCSKB = rt.BoxCSKB
			}
			if rt.BoxMax > 0 || rt.BoxMaydo > 0 {
				boxMaydo = rt.BoxMaydo
			}
		}

		switch acc.Role {
		case model.RoleFarmer:
			sum.TotalFarmers++
			if rt.Running {
				sum.RunningFarmers++
			}
			sum.TotalCSKBBagFarmers += bagCSKB
		case model.RoleStorage:
			sum.TotalStorages++
			sum.TotalCSKBStored += bagCSKB + boxCSKB
			full := acc.StorageFull || tradehub.IsStorageFull(boxCSKB, bagCSKB, maxStack)
			if full {
				sum.StorageFullCount++
			} else {
				sum.StorageAvailableCount++
				sum.StorageRemainingCapacity += tradehub.StorageRemainingCapacity(boxCSKB, bagCSKB, maxStack)
			}
		case model.RoleSupplier:
			sum.TotalSuppliers++
			avail, synced := tradehub.SupplierAvailableMayDo(acc)
			if rt.Connected {
				avail = bagMaydo + boxMaydo
				synced = true
			}
			if acc.SupplierEmpty || (synced && avail <= 0) {
				sum.SupplierEmptyCount++
			} else if avail > 0 {
				sum.TotalMaydoStock += avail
			}
		}
	}
	return sum
}

func (m *Manager) GetTradeSnapshot() model.TradeStatusSnapshot {
	return m.tradeHub.Snapshot()
}

// GetLogs trả tối đa limit dòng nhật ký gần nhất theo thứ tự cũ → mới cho log console Web UI.
func (m *Manager) GetLogs(limit int) []model.LogEntry {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if limit <= 0 || limit > len(m.logs) {
		limit = len(m.logs)
	}
	start := len(m.logs) - limit
	out := make([]model.LogEntry, limit)
	copy(out, m.logs[start:])
	return out
}

func (m *Manager) ClearLogs() {
	m.mu.Lock()
	m.logs = m.logs[:0]
	m.mu.Unlock()
}

// SendConfigSyncTo bắn gói config_sync đầy đủ (role, quota, map, zone, settings) xuống 1 tab đang nối.
func (m *Manager) SendConfigSyncTo(accountID string) {
	if !m.hub.IsConnected(accountID) {
		return
	}
	acc, ok := m.store.GetAccountByID(accountID)
	if !ok {
		return
	}
	cfg := m.store.GetSettings()
	avoidZones := m.AvoidFarmZonesFor(accountID)
	_ = m.hub.SendTo(accountID, socket.ServerCmd{
		Cmd: "config_sync",
		Data: map[string]interface{}{
			"role":             acc.Role,
			"maydo_quota":      acc.MaydoQuota,
			"farm_map_id":      acc.FarmMapID,
			"farm_zone_id":     acc.FarmZoneID,
			"avoid_farm_zones": avoidZones,
			"settings":         cfg,
		},
	})
}

// BroadcastConfigSync đồng bộ live Settings mới nhất xuống mọi tab game đang mở.
func (m *Manager) BroadcastConfigSync() {
	for _, acc := range m.store.GetAccounts() {
		if m.hub.IsConnected(acc.ID) {
			m.SendConfigSyncTo(acc.ID)
		}
	}
}

func (m *Manager) CancelTrade(sessionID, accountID string, cancelAll bool, reason string) {
	effects := m.tradeHub.Cancel(sessionID, accountID, cancelAll, reason, m.store.GetAccounts(), m.store.GetSettings())
	m.applyTradeEffects(effects)
	m.emitTrade()
}

func (m *Manager) TriggerTradeSchedule() {
	effects := m.tradeHub.Schedule(m.store.GetAccounts(), m.store.GetSettings())
	m.applyTradeEffects(effects)
}

func (m *Manager) FocusAccountWindow(accountID string) {
	m.mu.RLock()
	rt, ok := m.runtimes[accountID]
	var hwnd uintptr
	var pid int
	if ok {
		hwnd = rt.HWND
		pid = rt.PID
	}
	m.mu.RUnlock()
	if hwnd == 0 && pid > 0 {
		hwnd = desktop.FindMainWindowByPID(pid)
	}
	if hwnd != 0 {
		desktop.FocusWindow(hwnd)
	}
}

func (m *Manager) ArrangeAllWindows() int {
	cfg := m.store.GetSettings()
	type winEntry struct {
		id   string
		pid  int
		hwnd uintptr
	}
	m.mu.RLock()
	entries := make([]winEntry, 0, len(m.runtimes))
	for id, rt := range m.runtimes {
		if rt.Running && !rt.Headless && rt.PID > 0 {
			entries = append(entries, winEntry{id: id, pid: rt.PID, hwnd: rt.HWND})
		}
	}
	m.mu.RUnlock()

	hwnds := make([]uintptr, 0, len(entries))
	resolved := make(map[string]uintptr)
	for _, e := range entries {
		h := e.hwnd
		if h == 0 {
			h = desktop.FindMainWindowByPID(e.pid)
			if h != 0 {
				resolved[e.id] = h
			}
		}
		if h != 0 {
			hwnds = append(hwnds, h)
		}
	}
	if len(resolved) > 0 {
		m.mu.Lock()
		for id, h := range resolved {
			if rt, ok := m.runtimes[id]; ok {
				rt.HWND = h
			}
		}
		m.mu.Unlock()
	}
	desktop.ArrangeGrid(hwnds, cfg.WindowWidth, cfg.WindowHeight)
	return len(hwnds)
}

// ScheduleAutoArrange gom nhịp 650ms rồi tự động xếp lưới nếu AutoArrangeWindows đang bật.
func (m *Manager) ScheduleAutoArrange() {
	if !m.store.GetSettings().AutoArrangeWindows {
		return
	}
	m.arrangeMu.Lock()
	if m.arrangePending {
		m.arrangeMu.Unlock()
		return
	}
	m.arrangePending = true
	m.arrangeMu.Unlock()

	go func() {
		defer func() {
			m.arrangeMu.Lock()
			m.arrangePending = false
			m.arrangeMu.Unlock()
		}()
		select {
		case <-time.After(650 * time.Millisecond):
		case <-m.ctx.Done():
			return
		}
		if m.store.GetSettings().AutoArrangeWindows {
			m.ArrangeAllWindows()
		}
	}()
}

func (m *Manager) SetPrivacyMode(on bool) {
	accs := m.store.GetAccounts()
	for _, acc := range accs {
		m.mu.RLock()
		rt, ok := m.runtimes[acc.ID]
		var hwnd uintptr
		var pid int
		var headless bool
		if ok {
			hwnd = rt.HWND
			pid = rt.PID
			headless = rt.Headless
		}
		m.mu.RUnlock()
		if !headless && hwnd == 0 && pid > 0 {
			hwnd = desktop.FindMainWindowByPID(pid)
		}
		if hwnd != 0 {
			sv, _ := m.store.GetServerByID(acc.Server)
			desktop.SetWindowTitle(hwnd, m.windowTitleForAccount(acc, sv, on))
		}
		if m.hub.IsConnected(acc.ID) {
			_ = m.hub.SendTo(acc.ID, socket.ServerCmd{
				Cmd:  "cmd",
				Data: map[string]interface{}{"action": "set_privacy", "enabled": on},
			})
		}
	}
}

func (m *Manager) TestTelegram(tokenOverride, chatOverride string) error {
	cfg := m.store.GetSettings()
	token := strings.TrimSpace(tokenOverride)
	if token == "" {
		token = cfg.TelegramToken
	}
	chatID := strings.TrimSpace(chatOverride)
	if chatID == "" {
		chatID = cfg.TelegramChatID
	}
	msg := fmt.Sprintf("<b>%s</b>\n✅ Kết nối Telegram thành công lúc %s!",
		notify.DefaultHeader, time.Now().Format("15:04:05 02/01/2006"))
	return m.telegram.Send(token, chatID, "", 0, msg)
}
