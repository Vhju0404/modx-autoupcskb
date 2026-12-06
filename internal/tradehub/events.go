package tradehub

import (
	"fmt"
	"sort"
	"strings"

	"auto-up-cskb/internal/model"
	"auto-up-cskb/internal/socket"
)

// OnMeetZoneLocked xử lý khi 1 bên tới điểm hẹn trước chốt được khu vắng -> bắn trade_zone_update cho đối tác.
func (h *Hub) OnMeetZoneLocked(accountID string, z socket.MeetZoneLockedPayload, accounts []model.Account, settings model.Settings) []Effect {
	h.mu.Lock()
	defer h.mu.Unlock()

	sess := h.findSessionLocked(z.SessionID, accountID)
	if sess == nil || z.MeetZoneID < 0 {
		return nil
	}
	mapID := z.MeetMapID
	if mapID <= 0 {
		mapID = sess.Session.MeetMapID
	}

	// Nếu khu đã chốt trước đó bởi bên kia -> đồng bộ ngược lại khu đã chốt để 2 bên không lệch khu!
	if sess.Session.MeetZoneID >= 0 {
		return []Effect{{
			Kind:      EffectSendZoneUpdate,
			AccountID: accountID,
			SessionID: sess.Session.SessionID,
			ZoneUpdate: &TradeZoneUpdateData{
				SessionID:  sess.Session.SessionID,
				MeetMapID:  sess.Session.MeetMapID,
				MeetZoneID: sess.Session.MeetZoneID,
			},
		}}
	}

	sess.Session.MeetMapID = mapID
	sess.Session.MeetZoneID = z.MeetZoneID
	sess.Session.Stage = "zone_locked"
	partnerID := sess.partnerOf(accountID)

	return []Effect{
		{
			Kind:      EffectSendZoneUpdate,
			AccountID: partnerID,
			SessionID: sess.Session.SessionID,
			ZoneUpdate: &TradeZoneUpdateData{
				SessionID:  sess.Session.SessionID,
				MeetMapID:  mapID,
				MeetZoneID: z.MeetZoneID,
			},
		},
		{
			Kind:      EffectLog,
			LogLevel:  "TRADE",
			AccountID: accountID,
			Server:    sess.Session.Server,
			Reason:    fmt.Sprintf("Chốt khu vắng K%d (Map %d, %d/%d người) → báo đối tác", z.MeetZoneID, mapID, z.ZonePlayers, z.ZoneMax),
		},
	}
}

// OnMeetZoneFailed xử lý khi khu hẹn bị đầy/lỗi -> xóa khu cũ và đổi vai trò tìm khu vắng mới.
func (h *Hub) OnMeetZoneFailed(accountID string, f socket.MeetZoneFailedPayload, accounts []model.Account, settings model.Settings) []Effect {
	h.mu.Lock()
	defer h.mu.Unlock()

	sess := h.findSessionLocked(f.SessionID, accountID)
	if sess == nil {
		return nil
	}
	if f.MeetZoneID >= 0 {
		sess.FailedZones[f.MeetZoneID] = true
	}
	sess.Session.RetryCount++
	if sess.Session.RetryCount > 4 {
		return h.cancelSessionLocked(sess, "failed", "Đổi khu hẹn thất bại quá nhiều lần ("+f.Reason+")", accounts, settings)
	}

	sess.Session.MeetZoneID = -1
	sess.Session.Stage = "navigating"
	partnerID := sess.partnerOf(accountID)
	if sess.ZonePickerID != "" {
		sess.ZonePickerID = sess.partnerOf(sess.ZonePickerID)
	} else {
		sess.ZonePickerID = partnerID
	}

	effects := []Effect{
		{
			Kind:      EffectLog,
			LogLevel:  "WARN",
			AccountID: accountID,
			Server:    sess.Session.Server,
			Reason:    fmt.Sprintf("Khu hẹn K%d lỗi (%s) → tìm khu vắng khác (lần %d)", f.MeetZoneID, f.Reason, sess.Session.RetryCount),
		},
		{
			Kind:      EffectSendZoneUpdate,
			AccountID: accountID,
			SessionID: sess.Session.SessionID,
			ZoneUpdate: &TradeZoneUpdateData{
				SessionID:  sess.Session.SessionID,
				MeetMapID:  sess.Session.MeetMapID,
				MeetZoneID: -1,
			},
		},
		{
			Kind:      EffectSendZoneUpdate,
			AccountID: partnerID,
			SessionID: sess.Session.SessionID,
			ZoneUpdate: &TradeZoneUpdateData{
				SessionID:  sess.Session.SessionID,
				MeetMapID:  sess.Session.MeetMapID,
				MeetZoneID: -1,
			},
		},
	}
	effects = append(effects, h.buildAssignEffectsLocked(sess, settings)...)
	return effects
}

// OnTradeProgress xử lý tiến độ giao dịch 1-1 và hoàn tất phiên (Batching + Combined Trip + Post-Store + Sleep).
func (h *Hub) OnTradeProgress(accountID string, p socket.TradeProgressPayload, accounts []model.Account, settings model.Settings) []Effect {
	h.mu.Lock()
	defer h.mu.Unlock()

	sess := h.findSessionLocked(p.SessionID, accountID)
	if sess == nil {
		return nil
	}

	stage := strings.ToLower(strings.TrimSpace(p.Stage))
	switch stage {
	case "arrived", "invited", "accepted", "items_put", "locked", "confirmed":
		sess.Session.Stage = stage
		return nil
	case "failed", "cancelled":
		reason := strings.TrimSpace(p.Reason)
		if reason == "" {
			reason = "Phiên giao dịch bị hủy (" + stage + ")"
		}
		return h.cancelSessionLocked(sess, stage, reason, accounts, settings)
	case "completed":
		return h.completeSessionLocked(sess, accountID, p, accounts, settings)
	default:
		return nil
	}
}

// OnDisconnect xử lý khi 1 acc mất kết nối giữa phiên GD hoặc đang xếp hàng.
func (h *Hub) OnDisconnect(accountID string, accounts []model.Account, settings model.Settings) []Effect {
	h.mu.Lock()
	defer h.mu.Unlock()

	delete(h.awakeHelpers, accountID)
	delete(h.pendingSleep, accountID)
	h.removeQueueByAccountLocked(accountID)

	sess := h.findSessionLocked("", accountID)
	if sess == nil {
		return nil
	}
	return h.cancelSessionLocked(sess, "cancelled", "Đối tác ngắt kết nối giữa phiên", accounts, settings)
}

// Cancel hủy phiên giao dịch theo session_id, account_id, hoặc toàn bộ (all=true).
func (h *Hub) Cancel(sessionID, accountID string, cancelAll bool, reason string, accounts []model.Account, settings model.Settings) []Effect {
	h.mu.Lock()
	defer h.mu.Unlock()

	if strings.TrimSpace(reason) == "" {
		reason = "Người dùng hủy phiên giao dịch"
	}
	var targets []*activeSession
	if cancelAll {
		h.queues = make(map[string][]queueEntry)
		for _, s := range h.sessions {
			targets = append(targets, s)
		}
	} else if sessionID != "" {
		if s, ok := h.sessions[sessionID]; ok {
			targets = append(targets, s)
		}
	} else if accountID != "" {
		h.removeQueueByAccountLocked(accountID)
		if s := h.findSessionLocked("", accountID); s != nil {
			targets = append(targets, s)
		}
	}

	var effects []Effect
	for _, s := range targets {
		effects = append(effects, h.cancelSessionLocked(s, "cancelled", reason, accounts, settings)...)
	}
	return effects
}

// Schedule kích hoạt ghép phiên ngay (dùng khi user vừa thêm acc chứa/bơm hoặc reset cờ đầy/cạn).
func (h *Hub) Schedule(accounts []model.Account, settings model.Settings) []Effect {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.tryScheduleLocked(accounts, settings)
}

// Tick kiểm tra Watchdog Timeout cho phiên giao dịch & tab chờ ngủ đông.
func (h *Hub) Tick(accounts []model.Account, settings model.Settings) []Effect {
	h.mu.Lock()
	defer h.mu.Unlock()

	now := h.now()
	var effects []Effect

	var timedOut []*activeSession
	for _, sess := range h.sessions {
		if !sess.DeadlineTime.IsZero() && !now.Before(sess.DeadlineTime) {
			timedOut = append(timedOut, sess)
		}
	}
	for _, sess := range timedOut {
		timeoutSec := positiveOr(settings.TradeTimeoutSec, 100)
		effects = append(effects, h.cancelSessionLocked(sess, "timeout", fmt.Sprintf("Quá thời gian giao dịch (%ds) — tự hủy chống kẹt", timeoutSec), accounts, settings)...)
		effects = append(effects, Effect{
			Kind:       EffectAlertTelegram,
			Server:     sess.Session.Server,
			AlertTitle: "Timeout phiên giao dịch CSKB",
			Reason:     fmt.Sprintf("Phiên %s (%s → %s) quá hạn %ds, đã tự hủy và giải phóng hàng đợi.", sess.Session.SessionID, sess.Session.GiverName, sess.Session.ReceiverName, timeoutSec),
		})
	}

	for id, sw := range h.pendingSleep {
		if !now.Before(sw.Deadline) {
			delete(h.pendingSleep, id)
			delete(h.awakeHelpers, id)
			effects = append(effects, Effect{
				Kind:      EffectSleepHelper,
				AccountID: id,
				Server:    sw.Server,
				Reason:    "Hết thời gian chờ thoát mềm — đóng gọn tab ngủ đông",
			})
		}
	}

	effects = append(effects, h.tryScheduleLocked(accounts, settings)...)
	return effects
}

// Snapshot trả ảnh chụp trạng thái phiên đang chạy & hàng đợi cho Web UI (/api/trade/status).
func (h *Hub) Snapshot() model.TradeStatusSnapshot {
	h.mu.Lock()
	defer h.mu.Unlock()

	active := make([]model.TradeSession, 0, len(h.sessions))
	for _, s := range h.sessions {
		active = append(active, s.Session)
	}
	sort.Slice(active, func(i, j int) bool { return active[i].StartedAt < active[j].StartedAt })

	queue := make([]model.TradeQueueItem, 0)
	servers := make([]string, 0, len(h.queues))
	for sv := range h.queues {
		servers = append(servers, sv)
	}
	sort.Strings(servers)
	for _, sv := range servers {
		for _, entry := range h.queues[sv] {
			queue = append(queue, entry.Item)
		}
	}

	return model.TradeStatusSnapshot{
		ActiveSessions: active,
		Queue:          queue,
		UpdatedAt:      h.now().UnixMilli(),
	}
}

// ActiveSessionForAccount trả phiên hiện tại của 1 tài khoản nếu có.
func (h *Hub) ActiveSessionForAccount(accountID string) (model.TradeSession, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s := h.findSessionLocked("", accountID); s != nil {
		return s.Session, true
	}
	return model.TradeSession{}, false
}

// IsHelperBusyOrWaitingSleep cho biết Acc Chứa/Acc Bơm đang làm nhiệm vụ hay đang ngủ đông.
func (h *Hub) IsHelperBusyOrWaitingSleep(accountID string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.helperBusy[accountID] != "" {
		return true
	}
	if _, ok := h.pendingSleep[accountID]; ok {
		return true
	}
	if hs, ok := h.awakeHelpers[accountID]; ok && hs.Connected {
		return true
	}
	return false
}
