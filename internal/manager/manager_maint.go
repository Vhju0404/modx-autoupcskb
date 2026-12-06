package manager

import (
	"context"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"auto-up-cskb/internal/model"
	"auto-up-cskb/internal/notify"
	"auto-up-cskb/internal/proxy"
)

// handleServerMaintenance đóng toàn bộ tab khi server báo bảo trì (<=1p hoặc đang bảo trì),
// giữ nguyên desiredRunning của Acc Up và tự dò bắt tay NRO (cmd -27) mỗi 60s để tự mở lại.
func (m *Manager) handleServerMaintenance(accountID, username, server, rawMsg string) {
	clean := strings.TrimSpace(rawMsg)
	isImminent := strings.HasPrefix(clean, "imminent|")
	dispMsg := strings.TrimPrefix(clean, "imminent|")

	waitBeforeProbe := 60 * time.Second
	reasonText := "Server đang bảo trì — tự dò bắt tay NRO mỗi 60s"
	if isImminent {
		waitBeforeProbe = 2 * time.Minute
		reasonText = "Server sắp bảo trì (≤ 1p) — tạm đóng tab, bắt đầu dò mở lại sau 2p"
	}

	m.mu.Lock()
	appendAccHistoryLocked(m.getOrCreateRuntimeLocked(accountID), "[MAINT] "+dispMsg)
	alreadyActive := m.inMaintenance
	m.inMaintenance = true
	m.maintUntil = time.Now().Add(waitBeforeProbe)
	m.lastMaintProbeAt = time.Time{}
	m.maintReason = reasonText
	m.mu.Unlock()

	cfg := m.store.GetSettings()
	if cfg.TelegramEnabled {
		go m.telegram.Send(cfg.TelegramToken, cfg.TelegramChatID, "maint_"+server, 10*time.Minute,
			notify.FormatCSKBAlert(server, "Server bảo trì — tạm nghỉ VPS", dispMsg))
	}

	if !alreadyActive {
		if isImminent {
			m.addLog("WARN", username, "Server báo bảo trì còn ≤ 1 phút ("+dispMsg+") → tự đóng tab cho VPS nghỉ, dò bắt tay NRO sau 2 phút!")
		} else {
			m.addLog("WARN", username, "Server đang bảo trì ("+dispMsg+") → tự đóng tab cho VPS nghỉ, dò bắt tay NRO mỗi 60s!")
		}
		go m.stopAllTabsForMaintenance(reasonText)
		m.emitStateChanged()
	}
}

// stopAllTabsForMaintenance hủy phiên GD và đóng toàn bộ tab game nhưng GIỮ NGUYÊN desiredRunning cho Acc Up.
func (m *Manager) stopAllTabsForMaintenance(reason string) {
	accounts := m.store.GetAccounts()
	cfg := m.store.GetSettings()
	m.applyTradeEffects(m.tradeHub.Cancel("", "", true, reason, accounts, cfg))

	m.mu.Lock()
	ids := make([]string, 0, len(m.runtimes))
	for id, rt := range m.runtimes {
		if rt.Running || rt.PID > 0 {
			ids = append(ids, id)
		}
	}
	m.wokenHelpers = make(map[string]bool)
	m.mu.Unlock()

	sem := make(chan struct{}, 24)
	var wg sync.WaitGroup
	for _, id := range ids {
		accID := id
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			acc, ok := m.store.GetAccountByID(accID)
			keepDesired := ok && acc.Role == model.RoleFarmer
			m.stopOneInternal(accID, reason, keepDesired)
		}()
	}
	wg.Wait()
	m.emitStateChanged()
}

// tickMaintenanceProbe trả true nếu hệ thống đang tạm nghỉ bảo trì (chưa mở lại tab).
func (m *Manager) tickMaintenanceProbe(nowTime time.Time) bool {
	m.mu.RLock()
	active := m.inMaintenance
	until := m.maintUntil
	lastProbe := m.lastMaintProbeAt
	m.mu.RUnlock()

	if !active {
		return false
	}
	if !until.IsZero() && nowTime.Before(until) {
		return true
	}
	if !lastProbe.IsZero() && nowTime.Sub(lastProbe) < 60*time.Second {
		return true
	}

	m.mu.Lock()
	m.lastMaintProbeAt = nowTime
	m.mu.Unlock()

	if !m.probeAnyServerPort() {
		m.mu.Lock()
		m.maintReason = "Server NRO chưa mở (đã dò bắt tay) — thử lại sau 60s"
		m.mu.Unlock()
		m.addLog("WARN", "SYSTEM", "Dò bắt tay server NRO chưa mở → đợi tiếp 60s...")
		m.emitStateChanged()
		return true
	}

	m.mu.Lock()
	m.inMaintenance = false
	m.maintUntil = time.Time{}
	m.maintReason = ""
	m.mu.Unlock()
	m.addLog("INFO", "SYSTEM", "Server NRO đã mở lại & bắt tay thành công → tự động mở lại dàn Acc Up!")
	m.emitStateChanged()
	return false
}

// GetMaintenanceStatus trả trạng thái bảo trì hiện tại cho DashboardSummary.
func (m *Manager) GetMaintenanceStatus() (bool, string) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.inMaintenance, m.maintReason
}

func (m *Manager) probeAnyServerPort() bool {
	type probeTarget struct {
		host     string
		port     int
		prx      model.ProxyItem
		useProxy bool
	}

	seen := make(map[string]bool)
	targets := make([]probeTarget, 0, 8)
	proxies := m.store.GetProxies()
	prxByID := make(map[string]model.ProxyItem, len(proxies))
	for _, p := range proxies {
		prxByID[p.ID] = p
	}

	for _, acc := range m.store.GetAccounts() {
		sv, ok := m.store.GetServerByID(acc.Server)
		if !ok || strings.TrimSpace(sv.Host) == "" {
			continue
		}
		port := sv.Port
		if port <= 0 {
			port = 14445
		}
		if p, okPrx := prxByID[acc.ProxyID]; okPrx && p.Status != "die" && len(targets) < 6 {
			key := fmt.Sprintf("%s:%d@%s:%d", sv.Host, port, p.Host, p.Port)
			if !seen[key] {
				seen[key] = true
				targets = append(targets, probeTarget{host: sv.Host, port: port, prx: p, useProxy: true})
			}
		}
		directKey := fmt.Sprintf("direct|%s:%d", sv.Host, port)
		if !seen[directKey] && len(targets) < 8 {
			seen[directKey] = true
			targets = append(targets, probeTarget{host: sv.Host, port: port})
		}
	}

	if len(targets) == 0 {
		for _, sv := range m.store.GetServers() {
			if strings.TrimSpace(sv.Host) == "" {
				continue
			}
			port := sv.Port
			if port <= 0 {
				port = 14445
			}
			targets = append(targets, probeTarget{host: sv.Host, port: port})
			if len(targets) >= 3 {
				break
			}
		}
	}

	for _, t := range targets {
		if t.useProxy {
			if ProbeNROHandshakeViaProxy(t.prx, t.host, t.port, 5*time.Second) {
				return true
			}
		} else {
			addr := fmt.Sprintf("%s:%d", t.host, t.port)
			if ProbeNROHandshake(addr, 4*time.Second) {
				return true
			}
		}
	}
	return false
}

// ProbeNROHandshakeViaProxy kiểm tra bắt tay cmd -27 của NRO xuyên qua Proxy HTTP/SOCKS5.
func ProbeNROHandshakeViaProxy(p model.ProxyItem, host string, port int, timeout time.Duration) bool {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	conn, err := proxy.DialTarget(ctx, p, host, port, timeout)
	if err != nil {
		return false
	}
	defer conn.Close()
	return ProbeNROHandshakeOnConn(conn, timeout)
}

// ProbeNROHandshake kiểm tra TCP + bắt tay giao thức NRO (cmd -27 = 0xE5 xin session key).
func ProbeNROHandshake(addr string, timeout time.Duration) bool {
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return false
	}
	defer conn.Close()
	return ProbeNROHandshakeOnConn(conn, timeout)
}

// ProbeNROHandshakeOnConn thực thi trao đổi gói cmd -27 trên 1 kết nối TCP/Tunnel.
func ProbeNROHandshakeOnConn(conn net.Conn, timeout time.Duration) bool {
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if _, err := conn.Write([]byte{0xE5, 0x00, 0x00}); err != nil {
		return false
	}
	var hdr [3]byte
	if _, err := io.ReadFull(conn, hdr[:]); err != nil {
		return false
	}
	if hdr[0] != 0xE5 {
		return false
	}
	bodyLen := int(hdr[1])<<8 | int(hdr[2])
	if bodyLen < 2 || bodyLen > 4096 {
		return false
	}
	body := make([]byte, bodyLen)
	if _, err := io.ReadFull(conn, body); err != nil {
		return false
	}
	keyLen := int(body[0])
	return keyLen >= 1 && keyLen <= bodyLen-1
}
