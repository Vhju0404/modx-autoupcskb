package manager

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"auto-up-cskb/internal/desktop"
	"auto-up-cskb/internal/model"
	"auto-up-cskb/internal/notify"
	"auto-up-cskb/internal/socket"
	"auto-up-cskb/internal/store"
	"auto-up-cskb/internal/tradehub"
)

func (m *Manager) canAcceptHello(accountID, username, role string, pid int, sig string) bool {
	acc, exists := m.store.GetAccountByID(accountID)
	if !exists || (username != "" && !strings.EqualFold(acc.Username, username)) {
		return false
	}
	if !store.RuntimeIntegrityOK() || !strings.EqualFold(strings.TrimSpace(sig), store.ComputeSessionSig(accountID)) {
		reason := "Phát hiện file client sai chữ ký MOD X — dừng auto"
		m.mu.Lock()
		delete(m.desiredRunning, accountID)
		delete(m.wokenHelpers, accountID)
		m.fatalErrors[accountID] = reason
		rt := m.getOrCreateRuntimeLocked(accountID)
		rt.FSMState = "ERROR"
		rt.LastError = reason
		rt.StatusText = reason
		m.mu.Unlock()
		m.addLog("ERROR", acc.Username, reason)
		m.emitAccount(accountID)
		return false
	}

	m.mu.Lock()
	rt := m.getOrCreateRuntimeLocked(accountID)
	if rt.Running && rt.PID > 0 && pid > 0 && rt.PID != pid && !m.isSwarmPID(rt.PID) && !m.isSwarmPID(pid) && desktop.IsProcessAlive(rt.PID) {
		keepPID := rt.PID
		m.mu.Unlock()
		go desktop.KillProcess(pid)
		m.addLog("WARN", acc.Username, fmt.Sprintf("Dọn tiến trình trùng PID=%d (giữ tab chính PID=%d)", pid, keepPID))
		return false
	}
	m.mu.Unlock()
	return true
}

func (m *Manager) handleHello(accountID, username, role string, pid int, sig string) {
	acc, exists := m.store.GetAccountByID(accountID)
	if !exists || !store.RuntimeIntegrityOK() || !strings.EqualFold(strings.TrimSpace(sig), store.ComputeSessionSig(accountID)) {
		_ = m.hub.SendTo(accountID, socket.ServerCmd{Cmd: "exit"})
		m.hub.Disconnect(accountID)
		return
	}

	m.mu.Lock()
	rt := m.getOrCreateRuntimeLocked(accountID)
	rt.Connected = true
	rt.Running = true
	if pid > 0 {
		rt.PID = pid
		if !rt.Headless && rt.HWND == 0 {
			rt.HWND = desktop.FindMainWindowByPID(pid)
		}
	}
	rt.LastHeartbeat = model.NowUnixMs()
	appendAccHistoryLocked(rt, fmt.Sprintf("[SOCKET] Client [%s] PID=%d đã kết nối", strings.ToUpper(acc.Role), pid))
	hwnd := rt.HWND
	m.mu.Unlock()

	_ = m.hub.SendTo(accountID, socket.ServerCmd{
		Cmd: "session_sync",
		Data: map[string]string{
			"ack": store.ComputeServerAck(accountID),
			"tag": store.HudHeaderLabel(),
		},
	})
	m.SendConfigSyncTo(accountID)
	m.SendActiveBossAlertsTo(accountID)

	cfg := m.store.GetSettings()
	if hwnd != 0 {
		sv, _ := m.store.GetServerByID(acc.Server)
		desktop.SetWindowTitle(hwnd, m.windowTitleForAccount(acc, sv, cfg.PrivacyMode))
		m.ScheduleAutoArrange()
	}

	if acc.Role == model.RoleStorage || acc.Role == model.RoleSupplier {
		m.applyTradeEffects(m.tradeHub.OnHelperConnected(acc, m.store.GetAccounts(), cfg))
	}

	m.addLog("INFO", acc.Username, fmt.Sprintf("Client [%s] đã kết nối Socket", strings.ToUpper(acc.Role)))
	m.emitAccount(accountID)
}

func (m *Manager) handleTelemetry(accountID string, t socket.TelemetryPayload) {
	acc, exists := m.store.GetAccountByID(accountID)
	if !exists {
		_ = m.hub.SendTo(accountID, socket.ServerCmd{Cmd: "exit"})
		m.hub.Disconnect(accountID)
		return
	}

	m.mu.Lock()
	rt := m.getOrCreateRuntimeLocked(accountID)
	prevState := rt.FSMState
	prevStatus := rt.StatusText
	rt.Connected = true
	rt.Running = true
	rt.CharID = t.CharID
	rt.CharName = t.CharName
	rt.Gender = t.Gender
	rt.MapID = t.MapID
	rt.MapName = t.MapName
	rt.ZoneID = t.ZoneID
	rt.ZonePlayers = t.ZonePlayers
	rt.ZoneMax = t.ZoneMax
	rt.CX = t.CX
	rt.CY = t.CY
	rt.HP = t.HP
	rt.HPMax = t.HPMax
	rt.MP = t.MP
	rt.MPMax = t.MPMax
	rt.Power = t.Power
	rt.Gold = t.Gold
	rt.Gem = t.Gem
	rt.GemLock = t.GemLock
	rt.BagUsed = t.BagUsed
	rt.BagMax = t.BagMax
	rt.BagFree = t.BagFree
	rt.BoxUsed = t.BoxUsed
	rt.BoxMax = t.BoxMax
	rt.BoxFree = t.BoxFree
	rt.BagCSKB = t.BagCSKB
	rt.BoxCSKB = t.BoxCSKB
	rt.BagMaydo = t.BagMaydo
	rt.BoxMaydo = t.BoxMaydo
	rt.MaydoBuffActive = t.MaydoBuffActive
	rt.TdltActive = t.TdltActive
	rt.FSMState = t.FSMState
	rt.StatusText = t.StatusText
	rt.Paused = t.Paused
	rt.BlackScreen = t.BlackScreen
	if t.ActiveProxy != "" {
		rt.ActiveProxy = t.ActiveProxy
	}
	if len(t.LearnedSkills) > 0 {
		rt.LearnedSkills = append([]model.SkillInfo(nil), t.LearnedSkills...)
	}
	rt.LastHeartbeat = model.NowUnixMs()

	if prevState != t.FSMState || prevStatus != t.StatusText {
		loc := t.MapName
		if loc != "" {
			loc += fmt.Sprintf(" K%d", t.ZoneID)
		}
		appendAccHistoryLocked(rt, fmt.Sprintf("[%s] %s · %s", t.FSMState, t.StatusText, loc))
	}
	m.mu.Unlock()

	// Lưu bền khi tồn kho CSKB/Máy Dò hoặc tên nhân vật thay đổi để lúc tắt tab vẫn giữ số thật.
	if t.BagCSKB != acc.BagCSKB || t.BagMaydo != acc.BagMaydo ||
		(t.CharID > 0 && t.CharID != acc.CharID) ||
		(t.BoxMax > 0 && (t.BoxCSKB != acc.BoxCSKB || t.BoxMaydo != acc.BoxMaydo)) {
		boxCSKB, boxMaydo, boxFree := -1, -1, -1
		if t.BoxMax > 0 || t.BoxCSKB > 0 || t.BoxMaydo > 0 {
			boxCSKB, boxMaydo, boxFree = t.BoxCSKB, t.BoxMaydo, t.BoxFree
		}
		_, _, _ = m.store.UpdateAccountInventory(accountID, store.InventoryUpdate{
			CharID:   t.CharID,
			CharName: t.CharName,
			BagCSKB:  t.BagCSKB,
			BoxCSKB:  boxCSKB,
			BagMaydo: t.BagMaydo,
			BoxMaydo: boxMaydo,
			BagFree:  t.BagFree,
			BoxFree:  boxFree,
			SyncedAt: model.NowUnixMs(),
		})
	}

	m.emitAccount(accountID)
	m.checkFarmerZoneCollision(accountID)
}

func (m *Manager) handleTradeRequest(accountID string, req socket.TradeRequestPayload) {
	acc, ok := m.store.GetAccountByID(accountID)
	if !ok {
		return
	}
	effects := m.tradeHub.EnqueueRequest(acc, req, m.store.GetAccounts(), m.store.GetSettings())
	m.applyTradeEffects(effects)
}

func (m *Manager) handleMeetZoneLocked(accountID string, z socket.MeetZoneLockedPayload) {
	effects := m.tradeHub.OnMeetZoneLocked(accountID, z, m.store.GetAccounts(), m.store.GetSettings())
	m.applyTradeEffects(effects)
}

func (m *Manager) handleMeetZoneFailed(accountID string, f socket.MeetZoneFailedPayload) {
	effects := m.tradeHub.OnMeetZoneFailed(accountID, f, m.store.GetAccounts(), m.store.GetSettings())
	m.applyTradeEffects(effects)
}

func (m *Manager) handleTradeProgress(accountID string, p socket.TradeProgressPayload) {
	effects := m.tradeHub.OnTradeProgress(accountID, p, m.store.GetAccounts(), m.store.GetSettings())
	m.applyTradeEffects(effects)
}

func (m *Manager) handleInventorySynced(accountID string, inv socket.InventorySyncedPayload) {
	acc, ok := m.store.GetAccountByID(accountID)
	if !ok {
		return
	}
	cfg := m.store.GetSettings()
	maxStack := cfg.MaxStack
	if maxStack <= 0 {
		maxStack = tradehub.DefaultMaxStack
	}

	var fullPtr *bool
	var emptyPtr *bool
	if acc.Role == model.RoleStorage {
		f := inv.StorageFull || tradehub.IsStorageFull(inv.BoxCSKB, inv.BagCSKB, maxStack)
		fullPtr = &f
	}
	if acc.Role == model.RoleSupplier {
		e := inv.SupplierEmpty || (inv.BagMaydo+inv.BoxMaydo <= 0)
		emptyPtr = &e
	}

	updatedAcc, _, _ := m.store.UpdateAccountInventory(accountID, store.InventoryUpdate{
		CharID:        inv.CharID,
		CharName:      inv.CharName,
		BagCSKB:       inv.BagCSKB,
		BoxCSKB:       inv.BoxCSKB,
		BagMaydo:      inv.BagMaydo,
		BoxMaydo:      inv.BoxMaydo,
		BagFree:       inv.BagFree,
		BoxFree:       inv.BoxFree,
		StorageFull:   fullPtr,
		SupplierEmpty: emptyPtr,
		SyncedAt:      model.NowUnixMs(),
	})

	m.mu.Lock()
	rt := m.getOrCreateRuntimeLocked(accountID)
	rt.CharID = updatedAcc.CharID
	rt.CharName = updatedAcc.CharName
	rt.BagCSKB = updatedAcc.BagCSKB
	rt.BoxCSKB = updatedAcc.BoxCSKB
	rt.BagMaydo = updatedAcc.BagMaydo
	rt.BoxMaydo = updatedAcc.BoxMaydo
	rt.BagFree = updatedAcc.BagFree
	rt.BoxFree = updatedAcc.BoxFree
	rt.LastHeartbeat = model.NowUnixMs()
	m.mu.Unlock()

	effects := m.tradeHub.OnInventorySynced(updatedAcc, inv, m.store.GetAccounts(), cfg)
	m.applyTradeEffects(effects)
	m.emitAccount(accountID)
}

func (m *Manager) handleEvent(accountID string, e socket.EventPayload) {
	acc, exists := m.store.GetAccountByID(accountID)
	if !exists {
		return
	}
	cfg := m.store.GetSettings()

	switch e.Kind {
	case "login_status", "login_heartbeat":
		m.mu.Lock()
		rt := m.getOrCreateRuntimeLocked(accountID)
		rt.LastHeartbeat = model.NowUnixMs()
		if e.Message != "" {
			rt.StatusText = e.Message
			if e.Kind == "login_status" {
				appendAccHistoryLocked(rt, "[LOGIN] "+e.Message)
			}
		}
		m.mu.Unlock()
	case "boss_spotted":
		mapID, zoneID := -1, -1
		bossName := strings.TrimSpace(e.Message)
		parts := strings.SplitN(bossName, "|", 3)
		if len(parts) >= 2 {
			if mid, err := strconv.Atoi(strings.TrimSpace(parts[0])); err == nil {
				mapID = mid
			}
			if zid, err := strconv.Atoi(strings.TrimSpace(parts[1])); err == nil {
				zoneID = zid
			}
			if len(parts) >= 3 {
				bossName = strings.TrimSpace(parts[2])
			} else {
				bossName = "Boss/PK"
			}
		}
		if mapID < 0 || zoneID < 0 {
			m.mu.RLock()
			if rt, ok := m.runtimes[accountID]; ok {
				if mapID < 0 {
					mapID = rt.MapID
				}
				if zoneID < 0 {
					zoneID = rt.ZoneID
				}
			}
			m.mu.RUnlock()
		}
		if mapID >= 0 && zoneID >= 0 {
			m.RecordBossSpotted(accountID, mapID, zoneID, bossName)
		}
	case "stuck":
		m.mu.Lock()
		appendAccHistoryLocked(m.getOrCreateRuntimeLocked(accountID), "[STUCK] "+e.Message)
		m.mu.Unlock()
		m.addLog("WARN", acc.Username, "Chống kẹt: "+e.Message)
	case "maint_notice":
		m.addLog("WARN", acc.Username, "Thông báo bảo trì: "+e.Message)
	case "server_maintenance":
		m.handleServerMaintenance(accountID, acc.Username, acc.Server, e.Message)
	case "fatal_error":
		reason := strings.TrimSpace(e.Message)
		if reason == "" {
			reason = "Lỗi đăng nhập nghiêm trọng (sai mật khẩu / khóa acc)"
		}
		m.mu.Lock()
		delete(m.desiredRunning, accountID)
		delete(m.wokenHelpers, accountID)
		m.fatalErrors[accountID] = reason
		rt := m.getOrCreateRuntimeLocked(accountID)
		rt.FSMState = "ERROR"
		rt.LastError = reason
		rt.StatusText = reason
		appendAccHistoryLocked(rt, "[ERROR] "+reason)
		m.mu.Unlock()
		m.addLog("ERROR", acc.Username, "Dừng tự đăng nhập lại: "+reason)
		if cfg.TelegramEnabled {
			go m.telegram.Send(cfg.TelegramToken, cfg.TelegramChatID, "fatal_"+accountID, 30*time.Minute,
				notify.FormatCSKBAlert(acc.Server, "Lỗi đăng nhập "+acc.Username, reason))
		}
		go func() {
			time.Sleep(1200 * time.Millisecond)
			m.StopOne(accountID, reason)
		}()
	default:
		if e.Message != "" {
			m.addLog("INFO", acc.Username, e.Message)
		}
	}
	m.emitAccount(accountID)
}

func (m *Manager) handleDisconnect(accountID string) {
	ClearPendingCaptcha(accountID)
	acc, exists := m.store.GetAccountByID(accountID)
	m.mu.Lock()
	if !exists {
		delete(m.runtimes, accountID)
		delete(m.desiredRunning, accountID)
		delete(m.wokenHelpers, accountID)
	} else if rt, ok := m.runtimes[accountID]; ok {
		rt.Connected = false
		if m.isSwarmPID(rt.PID) || !desktop.IsProcessAlive(rt.PID) {
			rt.Running = false
			rt.PID = 0
			rt.HWND = 0
			rt.RamMB = 0
			if rt.FSMState != "ERROR" {
				if acc.Role == model.RoleStorage || acc.Role == model.RoleSupplier {
					rt.FSMState = "SLEEP_OFF"
					rt.StatusText = "Ngủ đông chờ gọi"
				} else {
					rt.FSMState = "IDLE"
					rt.StatusText = "Đã ngắt kết nối"
				}
			}
		}
	}
	m.mu.Unlock()

	if exists {
		effects := m.tradeHub.OnDisconnect(accountID, m.store.GetAccounts(), m.store.GetSettings())
		m.applyTradeEffects(effects)
		m.emitAccount(accountID)
	}
}

func (m *Manager) applyTradeEffects(effects []tradehub.Effect) {
	if len(effects) == 0 {
		return
	}
	cfg := m.store.GetSettings()
	touchedTrade := false

	for _, eff := range effects {
		switch eff.Kind {
		case tradehub.EffectWakeHelper:
			touchedTrade = true
			accID := eff.AccountID
			go func() {
				if err := m.startOneInternal(accID, true, nil); err != nil {
					m.addLog("ERROR", accID, "Không thể đánh thức acc helper: "+err.Error())
					m.applyTradeEffects(m.tradeHub.OnDisconnect(accID, m.store.GetAccounts(), m.store.GetSettings()))
				}
			}()

		case tradehub.EffectSleepHelper:
			touchedTrade = true
			accID := eff.AccountID
			reason := eff.Reason
			go func() {
				m.StopOne(accID, reason)
			}()

		case tradehub.EffectSendTradeAssign:
			touchedTrade = true
			if eff.Assign != nil {
				m.mu.Lock()
				m.getOrCreateRuntimeLocked(eff.AccountID).ActiveSessionID = eff.Assign.SessionID
				m.mu.Unlock()
				_ = m.hub.SendTo(eff.AccountID, socket.ServerCmd{Cmd: "trade_assign", Data: eff.Assign})
				m.emitAccount(eff.AccountID)
			}

		case tradehub.EffectSendZoneUpdate:
			touchedTrade = true
			if eff.ZoneUpdate != nil {
				_ = m.hub.SendTo(eff.AccountID, socket.ServerCmd{Cmd: "trade_zone_update", Data: eff.ZoneUpdate})
			}

		case tradehub.EffectSendTradeCancel:
			touchedTrade = true
			if eff.Cancel != nil {
				m.mu.Lock()
				if rt, ok := m.runtimes[eff.AccountID]; ok {
					rt.ActiveSessionID = ""
				}
				m.mu.Unlock()
				_ = m.hub.SendTo(eff.AccountID, socket.ServerCmd{Cmd: "trade_cancel", Data: eff.Cancel})
				m.emitAccount(eff.AccountID)
			}

		case tradehub.EffectSendPostTradeAction:
			touchedTrade = true
			if eff.PostTradeAction != nil {
				if eff.PostTradeAction.Action == "return_farm" || eff.PostTradeAction.Action == "sleep" {
					m.mu.Lock()
					if rt, ok := m.runtimes[eff.AccountID]; ok {
						rt.ActiveSessionID = ""
					}
					m.mu.Unlock()
				}
				_ = m.hub.SendTo(eff.AccountID, socket.ServerCmd{Cmd: "post_trade_action", Data: eff.PostTradeAction})
			}

		case tradehub.EffectRecordHistory:
			touchedTrade = true
			if eff.History != nil {
				_ = m.store.AppendTradeHistory(*eff.History)
				m.emit("history", *eff.History)
				if eff.History.Status == "success" {
					m.addLog("TRADE", eff.History.GiverName, fmt.Sprintf("Hoàn tất %s → %s: %d món (Map %d K%d)",
						eff.History.GiverName, eff.History.ReceiverName, eff.History.Qty, eff.History.MeetMapID, eff.History.MeetZoneID))
					if cfg.TelegramEnabled {
						h := *eff.History
						go m.telegram.Send(cfg.TelegramToken, cfg.TelegramChatID, "", 0,
							notify.FormatCSKBTrade(h.Server, h.Kind, h.GiverName, h.ReceiverName, h.Qty, h.ReceiverAfterBag, h.ReceiverAfterBox))
					}
				}
			}

		case tradehub.EffectUpdateInventory:
			if eff.InvDelta != nil {
				d := eff.InvDelta
				_, _, _ = m.store.UpdateAccountInventory(d.AccountID, store.InventoryUpdate{
					BagCSKB:  d.BagCSKB,
					BoxCSKB:  d.BoxCSKB,
					BagMaydo: d.BagMaydo,
					BoxMaydo: d.BoxMaydo,
					BagFree:  -1,
					BoxFree:  -1,
					SyncedAt: model.NowUnixMs(),
				})
				m.emitAccount(d.AccountID)
			}

		case tradehub.EffectMarkStorageFull:
			touchedTrade = true
			_, _, _ = m.store.SetStorageFull(eff.AccountID, eff.Flag)
			m.addLog("TRADE", eff.AccountID, eff.Reason)
			m.emitAccount(eff.AccountID)
			if cfg.TelegramEnabled && eff.Flag {
				go m.telegram.Send(cfg.TelegramToken, cfg.TelegramChatID, "full_"+eff.AccountID, 15*time.Minute,
					notify.FormatCSKBAlert(eff.Server, "Acc Chứa đã đầy 2×MaxStack", eff.Reason))
			}

		case tradehub.EffectMarkSupplierEmpty:
			touchedTrade = true
			_, _, _ = m.store.SetSupplierEmpty(eff.AccountID, eff.Flag)
			m.addLog("WARN", eff.AccountID, eff.Reason)
			m.emitAccount(eff.AccountID)
			if cfg.TelegramEnabled && eff.Flag {
				go m.telegram.Send(cfg.TelegramToken, cfg.TelegramChatID, "empty_"+eff.AccountID, 15*time.Minute,
					notify.FormatCSKBAlert(eff.Server, "Acc Bơm đã cạn Máy Dò", eff.Reason))
			}

		case tradehub.EffectAlertTelegram:
			if cfg.TelegramEnabled {
				dedup := eff.Server + "_" + eff.AlertTitle
				go m.telegram.Send(cfg.TelegramToken, cfg.TelegramChatID, dedup, 10*time.Minute,
					notify.FormatCSKBAlert(eff.Server, eff.AlertTitle, eff.Reason))
			}

		case tradehub.EffectLog:
			lvl := eff.LogLevel
			if lvl == "" {
				lvl = "INFO"
			}
			accLabel := eff.AccountID
			if acc, ok := m.store.GetAccountByID(eff.AccountID); ok {
				accLabel = acc.Username
			}
			m.addLog(lvl, accLabel, eff.Reason)
		}
	}

	if touchedTrade {
		m.emitTrade()
	}
}
