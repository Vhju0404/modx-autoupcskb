package manager

import (
	"fmt"
	"strings"
	"time"

	"auto-up-cskb/internal/model"
	"auto-up-cskb/internal/proxy"
	"auto-up-cskb/internal/store"
)

func (m *Manager) resolveProxyForAccount(acc model.Account) (string, string, string) {
	if strings.TrimSpace(acc.CustomProxy) != "" {
		if cp, err := proxy.ParseLine(acc.CustomProxy, "http"); err == nil {
			return proxy.FormatForClient(cp), cp.Type, fmt.Sprintf("%s:%d (riêng)", cp.Host, cp.Port)
		}
	}
	if acc.ProxyID == "" || acc.ProxyID == "home" {
		return "home", "http", "Home (IP gốc)"
	}
	proxies := m.store.GetProxies()
	if len(proxies) == 0 {
		return "home", "http", "Home (IP gốc)"
	}

	if acc.ProxyID != "auto" {
		for _, p := range proxies {
			if p.ID == acc.ProxyID {
				return proxy.FormatForClient(p), p.Type, fmt.Sprintf("%s:%d", p.Host, p.Port)
			}
		}
	}

	// Chế độ "auto": chọn ổn định từ danh sách proxy live/unknown theo vị trí tài khoản.
	candidates := make([]model.ProxyItem, 0, len(proxies))
	for _, p := range proxies {
		if p.Status != "die" {
			candidates = append(candidates, p)
		}
	}
	if len(candidates) == 0 {
		return "home", "http", "Home (Hết proxy sống)"
	}
	accs := m.store.GetAccounts()
	accIdx := 0
	for i, a := range accs {
		if a.ID == acc.ID {
			accIdx = i
			break
		}
	}
	chosen := candidates[accIdx%len(candidates)]
	return proxy.FormatForClient(chosen), chosen.Type, fmt.Sprintf("%s:%d", chosen.Host, chosen.Port)
}

func (m *Manager) recordRestart(accountID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-10 * time.Minute)
	var recent []time.Time
	for _, ts := range m.restartTimes[accountID] {
		if ts.After(cutoff) {
			recent = append(recent, ts)
		}
	}
	recent = append(recent, now)
	m.restartTimes[accountID] = recent
	m.getOrCreateRuntimeLocked(accountID).RestartCount = len(recent)
}

func (m *Manager) isCircuitOpen(accountID string, limit int) bool {
	if limit <= 0 {
		limit = defaultMaxRestarts10Min
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	cutoff := time.Now().Add(-10 * time.Minute)
	cnt := 0
	for _, ts := range m.restartTimes[accountID] {
		if ts.After(cutoff) {
			cnt++
		}
	}
	return cnt >= limit
}

// ResetCircuitBreaker xóa bộ đếm lỗi và trạng thái ERROR cho danh sách tài khoản.
func (m *Manager) ResetCircuitBreaker(ids []string) {
	m.mu.Lock()
	for _, id := range ids {
		delete(m.restartTimes, id)
		delete(m.fatalErrors, id)
		if rt, ok := m.runtimes[id]; ok {
			rt.RestartCount = 0
			rt.LastError = ""
			if rt.FSMState == "ERROR" {
				rt.FSMState = "IDLE"
				rt.StatusText = ""
			}
		}
	}
	m.mu.Unlock()
}

func (m *Manager) getOrCreateRuntimeLocked(accountID string) *model.AccountRuntime {
	rt, ok := m.runtimes[accountID]
	if !ok {
		rt = &model.AccountRuntime{AccountID: accountID, FSMState: "IDLE"}
		m.runtimes[accountID] = rt
	}
	return rt
}

func appendAccHistoryLocked(rt *model.AccountRuntime, msg string) {
	if rt == nil || strings.TrimSpace(msg) == "" {
		return
	}
	if len(rt.RecentEvents) > 0 && strings.HasSuffix(rt.RecentEvents[0], " "+msg) {
		return
	}
	line := time.Now().Format("15:04:05") + " " + msg
	rt.RecentEvents = append([]string{line}, rt.RecentEvents...)
	if len(rt.RecentEvents) > 25 {
		rt.RecentEvents = rt.RecentEvents[:25]
	}
}

func (m *Manager) addLog(level, account, msg string) {
	entry := model.LogEntry{
		Time:      time.Now().Format("15:04:05"),
		Level:     level,
		Account:   account,
		Message:   msg,
		Timestamp: model.NowUnixMs(),
	}
	m.mu.Lock()
	m.logs = append(m.logs, entry)
	if len(m.logs) > maxLogEntries {
		m.logs = m.logs[len(m.logs)-maxLogEntries:]
	}
	m.mu.Unlock()
	m.emit("log", entry)
}

func (m *Manager) accountDisplayAlias(accountID string) string {
	for i, a := range m.store.GetAccounts() {
		if a.ID == accountID {
			return fmt.Sprintf("Acc #%d", i+1)
		}
	}
	return "Acc ***"
}

func (m *Manager) windowTitleForAccount(acc model.Account, sv model.ServerConfig, privacy bool) string {
	name := acc.Username
	if privacy {
		name = m.accountDisplayAlias(acc.ID)
	}
	return fmt.Sprintf("%s [%s] | %s | %s", store.WindowTitlePrefix(), strings.ToUpper(acc.Role), name, sv.Name)
}

func (m *Manager) emit(event string, data interface{}) {
	if m.emitEvent != nil {
		m.emitEvent(event, data)
	}
}

func (m *Manager) emitAccount(accountID string) {
	if row, ok := m.GetAccountRow(accountID); ok {
		m.emit("account", row)
	}
}

func (m *Manager) emitTrade() {
	m.emit("trade", m.tradeHub.Snapshot())
}

func (m *Manager) emitStateChanged() {
	m.emit("state_dirty", nil)
}
