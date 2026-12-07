package manager

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"auto-up-cskb/internal/desktop"
	"auto-up-cskb/internal/model"
	"auto-up-cskb/internal/notify"
	"auto-up-cskb/internal/socket"
	"auto-up-cskb/internal/store"
	"auto-up-cskb/internal/tradehub"
)

const maxLogEntries = 500

// EventEmitter đẩy sự kiện thời gian thực (state | account | trade | history | log) lên SSE Hub.
type EventEmitter func(event string, data interface{})

// Manager điều phối đa tab game, Socket Hub 20298, Trade Hub 3 vai, Watchdog 24/7 (chỉ relog Acc Up) và Telegram.
type Manager struct {
	store    *store.Store
	hub      *socket.Hub
	tradeHub *tradehub.Hub
	telegram *notify.TelegramClient
	swarm    *desktop.SwarmDaemon

	mu                      sync.RWMutex
	runtimes                map[string]*model.AccountRuntime
	desiredRunning          map[string]bool // CHỈ dành cho Acc Up (farmer) cần chạy 24/7; Acc Chứa/Bơm ngủ đông KHÔNG nằm ở đây
	sessionHeadless         map[string]bool // nhớ chế độ Hiện/Ẩn tab người dùng chọn cho từng acc
	preferredHelperHeadless *bool           // chế độ Hiện/Ẩn tab gần nhất để đánh thức Acc Chứa/Bơm đồng bộ
	wokenHelpers            map[string]bool // Acc Chứa/Bơm đang được Trade Hub gọi dậy tạm thời
	restartTimes       map[string][]time.Time
	fatalErrors        map[string]string
	headlessLastTrimAt map[string]time.Time
	lastZoneSplitAt    map[string]time.Time
	bossZones          map[string]time.Time
	bossAlertSentAt    map[string]time.Time
	launching          map[string]bool
	arrangeMu          sync.Mutex
	arrangePending     bool
	lastRamSampleAt    time.Time
	nextLaunchAt       time.Time
	inMaintenance      bool
	maintUntil         time.Time
	lastMaintProbeAt   time.Time
	maintReason        string
	logs               []model.LogEntry
	emitEvent          EventEmitter

	ctx    context.Context
	cancel context.CancelFunc
}

func New(st *store.Store, emit EventEmitter) *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{
		store:              st,
		tradeHub:           tradehub.NewHub(nil),
		telegram:           notify.NewTelegramClient(),
		runtimes:           make(map[string]*model.AccountRuntime),
		desiredRunning:     make(map[string]bool),
		sessionHeadless:    make(map[string]bool),
		wokenHelpers:       make(map[string]bool),
		restartTimes:       make(map[string][]time.Time),
		fatalErrors:        make(map[string]string),
		headlessLastTrimAt: make(map[string]time.Time),
		lastZoneSplitAt:    make(map[string]time.Time),
		bossZones:          make(map[string]time.Time),
		bossAlertSentAt:    make(map[string]time.Time),
		launching:          make(map[string]bool),
		logs:               make([]model.LogEntry, 0, maxLogEntries),
		emitEvent:          emit,
		ctx:                ctx,
		cancel:             cancel,
	}

	cfg := st.GetSettings()
	m.hub = socket.NewHub(cfg.SocketPort, socket.Handlers{
		CanAcceptHello:    m.canAcceptHello,
		OnHello:           m.handleHello,
		OnTelemetry:       m.handleTelemetry,
		OnTradeRequest:    m.handleTradeRequest,
		OnMeetZoneLocked:  m.handleMeetZoneLocked,
		OnMeetZoneFailed:  m.handleMeetZoneFailed,
		OnTradeProgress:   m.handleTradeProgress,
		OnInventorySynced: m.handleInventorySynced,
		OnEvent:           m.handleEvent,
		OnCaptcha:         m.handleCaptcha,
		OnDisconnect:      m.handleDisconnect,
	})
	m.swarm = desktop.NewSwarmDaemon(m.handleSwarmSessionExit)
	return m
}

func (m *Manager) isSwarmPID(pid int) bool {
	return pid > 0 && m.swarm != nil && pid == m.swarm.PID()
}

func (m *Manager) handleSwarmSessionExit(accountID, reason string) {
	acc, exists := m.store.GetAccountByID(accountID)
	m.mu.Lock()
	var wasFarmerDesired bool
	var didTransition bool
	if rt, ok := m.runtimes[accountID]; ok {
		if m.launching[accountID] || !rt.Running || !rt.Headless {
			m.mu.Unlock()
			return
		}
		if reason == "StoppedByControl" && model.NowUnixMs()-rt.StartedAt < 3000 {
			m.mu.Unlock()
			return
		}
		didTransition = true
		rt.Running = false
		rt.Connected = false
		rt.PID = 0
		rt.HWND = 0
		rt.RamMB = 0
		rt.ActiveSessionID = ""
		if rt.FSMState != "ERROR" {
			if exists && (acc.Role == model.RoleStorage || acc.Role == model.RoleSupplier) {
				rt.FSMState = "SLEEP_OFF"
				rt.StatusText = "Ngủ đông chờ gọi"
				delete(m.wokenHelpers, accountID)
			} else if exists && acc.Role == model.RoleFarmer && m.desiredRunning[accountID] {
				rt.FSMState = "IDLE"
				rt.StatusText = "Phiên ẩn vừa thoát — Watchdog chuẩn bị mở lại..."
				wasFarmerDesired = true
			} else {
				rt.FSMState = "IDLE"
				rt.StatusText = "Đã dừng phiên ẩn"
			}
		}
	}
	m.mu.Unlock()
	if exists && didTransition {
		if wasFarmerDesired {
			m.recordRestart(accountID)
		}
		m.applyTradeEffects(m.tradeHub.OnDisconnect(accountID, m.store.GetAccounts(), m.store.GetSettings()))
		m.emitAccount(accountID)
	}
}

func (m *Manager) SocketPort() int {
	return m.hub.Port()
}

func (m *Manager) Start() error {
	if err := m.hub.Start(m.ctx); err != nil {
		m.addLog("ERROR", "SYSTEM", err.Error())
		return err
	}
	m.addLog("INFO", "SYSTEM", fmt.Sprintf("Đài Socket NDJSON CSKB sẵn sàng tại 127.0.0.1:%d", m.hub.Port()))
	go m.supervisorLoop()
	return nil
}

func (m *Manager) Stop() {
	m.StopAllTabs()
	if m.swarm != nil {
		m.swarm.Shutdown()
	}
	m.cancel()
	m.hub.Close()
}

// StartOne mở 1 tab game. Chỉ Acc Up (farmer) mới được đưa vào desiredRunning để Watchdog 24/7 tự relog.
func (m *Manager) StartOne(accountID string) error {
	return m.startOneInternal(accountID, false, nil)
}

func (m *Manager) startOneInternal(accountID string, asHelperWake bool, headlessOverride *bool) error {
	if !store.RuntimeIntegrityOK() {
		return fmt.Errorf("phát hiện bản cài đặt đã bị chỉnh sửa — dừng khởi chạy")
	}
	acc, ok := m.store.GetAccountByID(accountID)
	if !ok {
		return fmt.Errorf("không tìm thấy tài khoản %s", accountID)
	}

	m.mu.Lock()
	if m.launching[accountID] {
		m.mu.Unlock()
		return nil
	}
	rt := m.getOrCreateRuntimeLocked(accountID)
	if rt.Running && ((rt.Headless && m.isSwarmPID(rt.PID)) || (!rt.Headless && desktop.IsProcessAlive(rt.PID))) {
		m.mu.Unlock()
		return nil
	}
	cfg := m.store.GetSettings()
	// Kẹp MaxTabs cho tab mở tay / Acc Up; luôn cho phép đánh thức Acc Chứa/Bơm (asHelperWake) để không deadlock giao dịch.
	if !asHelperWake && cfg.MaxTabs > 0 && m.countActiveNonHelperTabsLocked() >= cfg.MaxTabs {
		m.mu.Unlock()
		return fmt.Errorf("đã đạt giới hạn %d tab tối đa (tăng MaxTabs ở Cài Đặt để mở thêm)", cfg.MaxTabs)
	}
	headless := cfg.Headless
	if headlessOverride != nil {
		headless = *headlessOverride
		v := headless
		m.sessionHeadless[accountID] = v
		m.preferredHelperHeadless = &v
	} else if asHelperWake && m.preferredHelperHeadless != nil {
		headless = *m.preferredHelperHeadless
	} else if saved, ok := m.sessionHeadless[accountID]; ok {
		headless = saved
	}
	m.launching[accountID] = true
	m.mu.Unlock()

	defer func() {
		m.mu.Lock()
		delete(m.launching, accountID)
		m.mu.Unlock()
	}()

	sv, _ := m.store.GetServerByID(acc.Server)

	proxyStr, proxyType, proxyLabel := m.resolveProxyForAccount(acc)
	markStarted := func(pid int, isHeadless bool) {
		now := model.NowUnixMs()
		m.mu.Lock()
		delete(m.fatalErrors, accountID)
		if acc.Role == model.RoleFarmer && !asHelperWake {
			m.desiredRunning[accountID] = true
		}
		if asHelperWake {
			m.wokenHelpers[accountID] = true
		}
		r := m.getOrCreateRuntimeLocked(accountID)
		r.Running = true
		r.Connected = false
		r.Headless = isHeadless
		r.PID = pid
		r.HWND = 0
		r.ActiveProxy = proxyLabel
		r.StartedAt = now
		r.LastHeartbeat = now
		if isHeadless && m.isSwarmPID(pid) {
			r.RamMB = 1
		} else {
			r.RamMB = 0
		}
		r.LastError = ""
		r.FSMState = "INIT_SYNC"
		if asHelperWake {
			r.StatusText = "Đang thức dậy phục vụ giao dịch..."
		} else if isHeadless {
			r.StatusText = "Đang khởi động ngầm (Siêu nhẹ ~1MB)..."
		} else {
			r.StatusText = "Đang khởi động & đăng nhập..."
		}
		appendAccHistoryLocked(r, fmt.Sprintf("[START] Mở tab %s (%s · Proxy: %s)", strings.ToUpper(acc.Role), sv.Name, proxyLabel))
		delete(m.headlessLastTrimAt, accountID)
		m.mu.Unlock()
	}

	if headless && m.swarm != nil {
		if _, _, err := m.swarm.ResolveBinary(cfg.GameExePath); err == nil {
			swarmPID, err := m.swarm.StartSession(cfg.GameExePath, desktop.SwarmStartReq{
				AccountID:      acc.ID,
				Username:       acc.Username,
				Password:       acc.Password,
				Host:           sv.Host,
				Port:           sv.Port,
				Proxy:          desktop.FormatProxyURI(proxyStr, proxyType),
				HubPort:        m.hub.Port(),
				Role:           acc.Role,
				MaydoQuota:     acc.MaydoQuota,
				FarmMapID:      acc.FarmMapID,
				FarmZoneID:     acc.FarmZoneID,
				AvoidFarmZones: m.AvoidFarmZonesFor(acc.ID),
				Settings:       cfg,
			})
			if err != nil {
				m.mu.Lock()
				r := m.getOrCreateRuntimeLocked(accountID)
				r.LastError = err.Error()
				r.FSMState = "ERROR"
				r.StatusText = err.Error()
				delete(m.wokenHelpers, accountID)
				m.mu.Unlock()
				m.emitAccount(accountID)
				return err
			}
			markStarted(swarmPID, true)
			m.addLog("INFO", acc.Username, fmt.Sprintf("Mở phiên ẩn [%s] IOCP PID=%d (%s · Proxy: %s)", strings.ToUpper(acc.Role), swarmPID, sv.Name, proxyLabel))
			m.emitAccount(accountID)
			return nil
		}
	}

	res, err := desktop.StartGame(desktop.LaunchSpec{
		GameExePath:  cfg.GameExePath,
		RuntimeDir:   m.store.RuntimeDir(),
		Account:      acc,
		Server:       sv,
		Settings:     cfg,
		ProxyStr:     proxyStr,
		ProxyType:    proxyType,
		SocketPort:   m.hub.Port(),
		WindowWidth:  cfg.WindowWidth,
		WindowHeight: cfg.WindowHeight,
		Headless:     headless,
		PrivacyMode:  cfg.PrivacyMode,
		DisplayAlias: m.accountDisplayAlias(acc.ID),
		TitlePrefix:  store.WindowTitlePrefix(),
		OnProcessStarted: func(pid int) {
			markStarted(pid, headless)
		},
	})
	if err != nil {
		m.mu.Lock()
		r := m.getOrCreateRuntimeLocked(accountID)
		r.LastError = err.Error()
		r.FSMState = "ERROR"
		r.StatusText = err.Error()
		delete(m.wokenHelpers, accountID)
		m.mu.Unlock()
		m.emitAccount(accountID)
		return err
	}

	if res.HWND != 0 {
		m.mu.Lock()
		r := m.getOrCreateRuntimeLocked(accountID)
		r.HWND = res.HWND
		m.mu.Unlock()
		if !headless {
			m.ScheduleAutoArrange()
		}
	}

	m.addLog("INFO", acc.Username, fmt.Sprintf("Mở tab [%s] PID=%d (%s · Proxy: %s)", strings.ToUpper(acc.Role), res.PID, sv.Name, proxyLabel))
	m.emitAccount(accountID)
	return nil
}

// StartAccounts mở danh sách acc có giãn nhịp stagger_ms.
func (m *Manager) StartAccounts(ids []string, headlessOverride *bool) int {
	valid := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, ok := m.store.GetAccountByID(id); ok {
			valid = append(valid, id)
		}
	}
	if len(valid) == 0 {
		return 0
	}
	m.ResetCircuitBreaker(valid)
	go func() {
		cfg := m.store.GetSettings()
		stagger := time.Duration(cfg.StaggerMs) * time.Millisecond
		if stagger < 300*time.Millisecond {
			stagger = 1500 * time.Millisecond
		}
		for i, id := range valid {
			if m.ctx.Err() != nil {
				return
			}
			if err := m.startOneInternal(id, false, headlessOverride); err != nil {
				if strings.Contains(err.Error(), "giới hạn") {
					m.addLog("WARN", "SYSTEM", err.Error())
					return
				}
				m.addLog("ERROR", id, err.Error())
			}
			if i < len(valid)-1 {
				select {
				case <-time.After(stagger):
				case <-m.ctx.Done():
					return
				}
			}
		}
	}()
	return len(valid)
}

// StartAllFarmers chỉ khởi chạy các Acc Up (role == "farmer" & enabled == true), giữ Acc Chứa & Acc Bơm ngủ đông.
func (m *Manager) StartAllFarmers(serverFilter string, headlessOverride *bool) int {
	accs := m.store.GetAccounts()
	serverFilter = strings.TrimSpace(serverFilter)
	ids := make([]string, 0, len(accs))
	for _, a := range accs {
		if a.Role != model.RoleFarmer || !a.Enabled {
			continue
		}
		if serverFilter != "" && !strings.EqualFold(a.Server, serverFilter) {
			continue
		}
		ids = append(ids, a.ID)
	}
	if len(ids) == 0 {
		return 0
	}
	m.addLog("INFO", "SYSTEM", fmt.Sprintf("Bắt đầu khởi chạy %d Acc Up (Acc Chứa & Acc Bơm giữ ngủ đông)", len(ids)))
	return m.StartAccounts(ids, headlessOverride)
}

func (m *Manager) StopOne(accountID, reason string) {
	m.stopOneInternal(accountID, reason, false)
	m.emitAccount(accountID)
}

func (m *Manager) stopOneInternal(accountID, reason string, keepDesired bool) {
	acc, hasAcc := m.store.GetAccountByID(accountID)

	m.mu.Lock()
	if !keepDesired {
		delete(m.desiredRunning, accountID)
	}
	delete(m.wokenHelpers, accountID)
	delete(m.headlessLastTrimAt, accountID)
	rt, ok := m.runtimes[accountID]
	var pid int
	var isSwarm bool
	if ok {
		pid = rt.PID
		isSwarm = rt.Headless && m.isSwarmPID(pid)
		rt.Running = false
		rt.Connected = false
		rt.Headless = false
		rt.PID = 0
		rt.HWND = 0
		rt.RamMB = 0
		rt.ActiveSessionID = ""
		if rt.FSMState != "ERROR" {
			if hasAcc && (acc.Role == model.RoleStorage || acc.Role == model.RoleSupplier) {
				rt.FSMState = "SLEEP_OFF"
				rt.StatusText = "Ngủ đông chờ gọi"
			} else {
				rt.FSMState = "IDLE"
				rt.StatusText = reason
			}
		}
	}
	m.mu.Unlock()

	if isSwarm {
		if m.hub.IsConnected(accountID) {
			_ = m.hub.SendTo(accountID, socket.ServerCmd{Cmd: "exit"})
		}
		if m.swarm != nil {
			m.swarm.StopSession(accountID)
		}
		m.hub.Disconnect(accountID)
		if hasAcc {
			m.addLog("INFO", acc.Username, fmt.Sprintf("Đã đóng phiên ẩn (%s)", reason))
		}
		return
	}

	if m.hub.IsConnected(accountID) {
		_ = m.hub.SendTo(accountID, socket.ServerCmd{Cmd: "exit"})
		for waited := 0; waited < 700 && pid > 0 && desktop.IsProcessAlive(pid); waited += 50 {
			time.Sleep(50 * time.Millisecond)
		}
	}
	m.hub.Disconnect(accountID)
	if pid > 0 && !m.isSwarmPID(pid) && desktop.IsProcessAlive(pid) {
		_ = desktop.KillProcess(pid)
	}
	if hasAcc && pid > 0 {
		m.addLog("INFO", acc.Username, fmt.Sprintf("Đã đóng tab (%s)", reason))
		m.ScheduleAutoArrange()
	}
}

func (m *Manager) StopAccounts(ids []string) int {
	if len(ids) == 0 {
		return 0
	}
	accounts := m.store.GetAccounts()
	cfg := m.store.GetSettings()
	for _, id := range ids {
		m.applyTradeEffects(m.tradeHub.Cancel("", id, false, "Người dùng dừng tab", accounts, cfg))
	}

	sem := make(chan struct{}, 24)
	var wg sync.WaitGroup
	for _, id := range ids {
		accID := id
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			m.stopOneInternal(accID, "Người dùng dừng", false)
		}()
	}
	wg.Wait()
	for _, id := range ids {
		m.emitAccount(id)
	}
	m.emitTrade()
	return len(ids)
}

func (m *Manager) StopAllTabs() int {
	accounts := m.store.GetAccounts()
	cfg := m.store.GetSettings()
	m.applyTradeEffects(m.tradeHub.Cancel("", "", true, "Dừng toàn bộ hệ thống", accounts, cfg))

	m.mu.Lock()
	ids := make([]string, 0, len(m.runtimes))
	for id, rt := range m.runtimes {
		if rt.Running || rt.PID > 0 {
			ids = append(ids, id)
		}
	}
	m.desiredRunning = make(map[string]bool)
	m.wokenHelpers = make(map[string]bool)
	m.inMaintenance = false
	m.maintUntil = time.Time{}
	m.maintReason = ""
	m.mu.Unlock()

	if len(ids) == 0 {
		m.emitTrade()
		return 0
	}

	sem := make(chan struct{}, 24)
	var wg sync.WaitGroup
	for _, id := range ids {
		accID := id
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			m.stopOneInternal(accID, "Dừng toàn bộ tab", false)
		}()
	}
	wg.Wait()
	m.emitStateChanged()
	return len(ids)
}

// PurgeAccount dừng tab, xóa khỏi Trade Hub và dọn bộ nhớ khi xóa tài khoản.
func (m *Manager) PurgeAccount(accountID string) {
	accounts := m.store.GetAccounts()
	cfg := m.store.GetSettings()
	m.applyTradeEffects(m.tradeHub.Cancel("", accountID, false, "Đã xóa tài khoản", accounts, cfg))
	m.stopOneInternal(accountID, "Đã xóa tài khoản", false)
	_ = os.Remove(filepath.Join(m.store.RuntimeDir(), fmt.Sprintf("profile_%s.json", accountID)))

	m.mu.Lock()
	delete(m.runtimes, accountID)
	delete(m.desiredRunning, accountID)
	delete(m.wokenHelpers, accountID)
	delete(m.restartTimes, accountID)
	delete(m.fatalErrors, accountID)
	delete(m.headlessLastTrimAt, accountID)
	delete(m.launching, accountID)
	m.mu.Unlock()
	m.emitTrade()
}

func (m *Manager) countActiveNonHelperTabsLocked() int {
	n := 0
	for id, rt := range m.runtimes {
		if m.wokenHelpers[id] {
			continue
		}
		if rt.Running || m.launching[id] {
			n++
		}
	}
	for id, l := range m.launching {
		if !l || m.wokenHelpers[id] {
			continue
		}
		if rt, ok := m.runtimes[id]; !ok || !rt.Running {
			n++
		}
	}
	return n
}
