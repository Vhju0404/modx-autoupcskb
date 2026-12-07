package socket

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"time"

	"auto-up-cskb/internal/model"
)

const DefaultPort = 20298

// ClientMsg gói tin NDJSON từ Client Mod C# -> Go Hub (127.0.0.1:20298).
// Supported Type:
//   "hello" | "telemetry" | "trade_request" | "meet_zone_locked" |
//   "meet_zone_failed" | "trade_progress" | "inventory_synced" | "event"
type ClientMsg struct {
	Type      string          `json:"type"`
	AccountID string          `json:"account_id"`
	Username  string          `json:"username"`
	Role      string          `json:"role,omitempty"`
	PID       int             `json:"pid,omitempty"`
	BuildSig  string          `json:"sig,omitempty"`
	Payload   json.RawMessage `json:"payload,omitempty"`
}

// TelemetryPayload trạng thái live đẩy định kỳ từ Client CSKB.
type TelemetryPayload struct {
	CharID          int    `json:"char_id"`
	CharName        string `json:"char_name"`
	Gender          int    `json:"gender"`
	Role            string `json:"role,omitempty"`
	MapID           int    `json:"map_id"`
	MapName         string `json:"map_name"`
	ZoneID          int    `json:"zone_id"`
	ZonePlayers     int    `json:"zone_players"`
	ZoneMax         int    `json:"zone_max"`
	CX              int    `json:"cx"`
	CY              int    `json:"cy"`
	HP              int64  `json:"hp"`
	HPMax           int64  `json:"hp_max"`
	MP              int64  `json:"mp"`
	MPMax           int64  `json:"mp_max"`
	Power           int64  `json:"power"`
	Gold            int64  `json:"gold"`
	Gem             int    `json:"gem"`
	GemLock         int    `json:"gem_lock"`
	BagUsed         int    `json:"bag_used"`
	BagMax          int    `json:"bag_max"`
	BagFree         int    `json:"bag_free"`
	BoxUsed         int    `json:"box_used"`
	BoxMax          int    `json:"box_max"`
	BoxFree         int    `json:"box_free"`
	BagCSKB         int    `json:"bag_cskb"`
	BoxCSKB         int    `json:"box_cskb"`
	BagMaydo        int    `json:"bag_maydo"`
	BoxMaydo        int    `json:"box_maydo"`
	MaydoBuffActive bool   `json:"maydo_buff_active"`
	TdltActive      bool   `json:"tdlt_active"`
	FSMState        string `json:"fsm_state"`
	StatusText      string `json:"status_text"`
	Paused          bool              `json:"paused"`
	BlackScreen     bool              `json:"black_screen"`
	ActiveProxy     string            `json:"active_proxy"`
	LearnedSkills   []model.SkillInfo `json:"learned_skills,omitempty"`
}

// TradeRequestPayload Farmer gửi lên Trade Hub khi đạt mốc giao CSKB hoặc cần bơm Máy Dò.
type TradeRequestPayload struct {
	Kind            string `json:"kind"` // "deposit_cskb" | "refill_maydo"
	NeedDepositCSKB bool   `json:"need_deposit_cskb,omitempty"`
	NeedRefillMaydo bool   `json:"need_refill_maydo,omitempty"`
	CharID          int    `json:"char_id"`
	CharName        string `json:"char_name"`
	BagCSKB         int    `json:"bag_cskb"`
	BagMaydo        int    `json:"bag_maydo"`
	BagFree         int    `json:"bag_free"`
}

// MeetZoneLockedPayload acc tới điểm hẹn trước chốt khu vắng báo Go Hub chuyển tiếp sang đối tác.
type MeetZoneLockedPayload struct {
	SessionID   string `json:"session_id"`
	MeetMapID   int    `json:"meet_map_id"`
	MeetZoneID  int    `json:"meet_zone_id"`
	ZonePlayers int    `json:"zone_players"`
	ZoneMax     int    `json:"zone_max"`
}

// MeetZoneFailedPayload acc báo không thể vào khu hẹn (khu đầy / timeout) để chọn khu mới hoặc hủy.
type MeetZoneFailedPayload struct {
	SessionID  string `json:"session_id"`
	MeetMapID  int    `json:"meet_map_id"`
	MeetZoneID int    `json:"meet_zone_id"`
	Reason     string `json:"reason"`
}

// TradeProgressPayload báo tiến độ từng bước trong phiên giao dịch 1-1.
type TradeProgressPayload struct {
	SessionID        string `json:"session_id"`
	Stage            string `json:"stage"` // "arrived" | "invited" | "accepted" | "items_put" | "locked" | "confirmed" | "completed" | "failed" | "cancelled"
	ActualQty        int    `json:"actual_qty,omitempty"`
	GiverAfterBag    int    `json:"giver_after_bag,omitempty"`
	ReceiverAfterBag int    `json:"receiver_after_bag,omitempty"`
	ReceiverAfterBox int    `json:"receiver_after_box,omitempty"`
	Reason           string `json:"reason,omitempty"`
}

// InventorySyncedPayload ảnh chụp túi + rương thật (dùng khi mới vào game, sau khi cất/rút rương, hoặc trước khi ngủ đông).
type InventorySyncedPayload struct {
	CharID        int    `json:"char_id"`
	CharName      string `json:"char_name"`
	BagCSKB       int    `json:"bag_cskb"`
	BoxCSKB       int    `json:"box_cskb"`
	BagMaydo      int    `json:"bag_maydo"`
	BoxMaydo      int    `json:"box_maydo"`
	BagFree       int    `json:"bag_free"`
	BoxFree       int    `json:"box_free"`
	StorageFull   bool   `json:"storage_full"`
	SupplierEmpty bool   `json:"supplier_empty"`
	ReadyToSleep  bool   `json:"ready_to_sleep"`
	Reason        string `json:"reason,omitempty"`
}

// EventPayload sự kiện nóng chung từ Client Mod.
type EventPayload struct {
	Kind    string `json:"kind"` // "login_status" | "login_heartbeat" | "maint_notice" | "server_maintenance" | "stuck" | "fatal_error"
	Message string `json:"message"`
}

// CaptchaPayload ảnh PNG base64 từ Controller case -85 gửi lên Go QLTK giải hộ.
type CaptchaPayload struct {
	RequestID string `json:"request_id"`
	ImageB64  string `json:"image_b64"`
	Hint      string `json:"hint,omitempty"`
}

// ServerCmd gói tin NDJSON từ Go Hub -> Client Mod.
// Supported Cmd:
//   "session_sync" | "config_sync" | "trade_assign" | "trade_zone_update" |
//   "trade_cancel" | "post_trade_action" | "cmd" | "pause" | "resume" | "exit"
type ServerCmd struct {
	Cmd  string      `json:"cmd"`
	Data interface{} `json:"data,omitempty"`
}

type clientConn struct {
	accountID string
	conn      net.Conn
	writeMu   sync.Mutex
}

func (c *clientConn) send(cmd ServerCmd) error {
	b, err := json.Marshal(cmd)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, err = c.conn.Write(b)
	return err
}

// Handlers callback khi nhận gói từ Client Mod hoặc khi ngắt kết nối.
type Handlers struct {
	CanAcceptHello    func(accountID, username, role string, pid int, sig string) bool
	OnHello           func(accountID, username, role string, pid int, sig string)
	OnTelemetry       func(accountID string, t TelemetryPayload)
	OnTradeRequest    func(accountID string, req TradeRequestPayload)
	OnMeetZoneLocked  func(accountID string, z MeetZoneLockedPayload)
	OnMeetZoneFailed  func(accountID string, f MeetZoneFailedPayload)
	OnTradeProgress   func(accountID string, p TradeProgressPayload)
	OnInventorySynced func(accountID string, inv InventorySyncedPayload)
	OnEvent           func(accountID string, e EventPayload)
	OnCaptcha         func(accountID string, req CaptchaPayload)
	OnDisconnect      func(accountID string)
}

// Hub quản lý kết nối TCP NDJSON duy nhất trên 127.0.0.1:20298.
type Hub struct {
	port     int
	handlers Handlers

	mu       sync.RWMutex
	listener net.Listener
	clients  map[string]*clientConn
	closed   bool
}

func NewHub(port int, handlers Handlers) *Hub {
	if port <= 0 {
		port = DefaultPort
	}
	return &Hub{
		port:     port,
		handlers: handlers,
		clients:  make(map[string]*clientConn),
	}
}

func (h *Hub) Port() int {
	return h.port
}

func (h *Hub) Start(ctx context.Context) error {
	addr := fmt.Sprintf("127.0.0.1:%d", h.port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("không mở được cổng Socket %s: %w", addr, err)
	}
	h.mu.Lock()
	h.listener = ln
	h.mu.Unlock()

	go func() {
		<-ctx.Done()
		h.Close()
	}()

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				h.mu.RLock()
				closed := h.closed
				h.mu.RUnlock()
				if closed {
					return
				}
				continue
			}
			go h.serveConn(conn)
		}
	}()
	return nil
}

func (h *Hub) Close() {
	h.mu.Lock()
	h.closed = true
	ln := h.listener
	conns := make([]*clientConn, 0, len(h.clients))
	for _, c := range h.clients {
		conns = append(conns, c)
	}
	h.clients = make(map[string]*clientConn)
	h.mu.Unlock()

	if ln != nil {
		_ = ln.Close()
	}
	for _, c := range conns {
		_ = c.conn.Close()
	}
}

func (h *Hub) serveConn(conn net.Conn) {
	defer conn.Close()
	cc := &clientConn{conn: conn}

	scanner := bufio.NewScanner(conn)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 1024*1024)

	var accountID string
	_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	for scanner.Scan() {
		_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var msg ClientMsg
		if err := json.Unmarshal(line, &msg); err != nil {
			continue
		}
		if msg.AccountID != "" && accountID == "" {
			if msg.Type == "hello" && h.handlers.CanAcceptHello != nil {
				if !h.handlers.CanAcceptHello(msg.AccountID, msg.Username, msg.Role, msg.PID, msg.BuildSig) {
					_ = cc.send(ServerCmd{Cmd: "exit"})
					return
				}
			}
			accountID = msg.AccountID
			cc.accountID = accountID
			h.registerClient(accountID, cc)
		}
		if accountID == "" {
			continue
		}
		switch msg.Type {
		case "hello":
			if h.handlers.OnHello != nil {
				h.handlers.OnHello(accountID, msg.Username, msg.Role, msg.PID, msg.BuildSig)
			}
		case "telemetry":
			if h.handlers.OnTelemetry != nil && len(msg.Payload) > 0 {
				var tp TelemetryPayload
				if err := json.Unmarshal(msg.Payload, &tp); err == nil {
					h.handlers.OnTelemetry(accountID, tp)
				}
			}
		case "trade_request":
			if h.handlers.OnTradeRequest != nil && len(msg.Payload) > 0 {
				var tr TradeRequestPayload
				if err := json.Unmarshal(msg.Payload, &tr); err == nil {
					h.handlers.OnTradeRequest(accountID, tr)
				}
			}
		case "meet_zone_locked":
			if h.handlers.OnMeetZoneLocked != nil && len(msg.Payload) > 0 {
				var mz MeetZoneLockedPayload
				if err := json.Unmarshal(msg.Payload, &mz); err == nil {
					h.handlers.OnMeetZoneLocked(accountID, mz)
				}
			}
		case "meet_zone_failed":
			if h.handlers.OnMeetZoneFailed != nil && len(msg.Payload) > 0 {
				var mf MeetZoneFailedPayload
				if err := json.Unmarshal(msg.Payload, &mf); err == nil {
					h.handlers.OnMeetZoneFailed(accountID, mf)
				}
			}
		case "trade_progress":
			if h.handlers.OnTradeProgress != nil && len(msg.Payload) > 0 {
				var tp TradeProgressPayload
				if err := json.Unmarshal(msg.Payload, &tp); err == nil {
					h.handlers.OnTradeProgress(accountID, tp)
				}
			}
		case "inventory_synced":
			if h.handlers.OnInventorySynced != nil && len(msg.Payload) > 0 {
				var inv InventorySyncedPayload
				if err := json.Unmarshal(msg.Payload, &inv); err == nil {
					h.handlers.OnInventorySynced(accountID, inv)
				}
			}
		case "event":
			if h.handlers.OnEvent != nil && len(msg.Payload) > 0 {
				var ep EventPayload
				if err := json.Unmarshal(msg.Payload, &ep); err == nil {
					h.handlers.OnEvent(accountID, ep)
				}
			}
		case "captcha":
			if h.handlers.OnCaptcha != nil && len(msg.Payload) > 0 {
				var cp CaptchaPayload
				if err := json.Unmarshal(msg.Payload, &cp); err == nil {
					h.handlers.OnCaptcha(accountID, cp)
				}
			}
		}
	}

	if accountID != "" {
		if h.unregisterClient(accountID, cc) && h.handlers.OnDisconnect != nil {
			h.handlers.OnDisconnect(accountID)
		}
	}
}

func (h *Hub) registerClient(accountID string, cc *clientConn) {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		_ = cc.conn.Close()
		return
	}
	old, exists := h.clients[accountID]
	h.clients[accountID] = cc
	h.mu.Unlock()
	if exists && old != cc {
		_ = old.conn.Close()
	}
}

func (h *Hub) unregisterClient(accountID string, cc *clientConn) bool {
	h.mu.Lock()
	removed := false
	if cur, ok := h.clients[accountID]; ok && cur == cc {
		delete(h.clients, accountID)
		removed = true
	}
	h.mu.Unlock()
	return removed
}

func (h *Hub) SendTo(accountID string, cmd ServerCmd) error {
	h.mu.RLock()
	cc, ok := h.clients[accountID]
	h.mu.RUnlock()
	if !ok {
		return fmt.Errorf("acc %s chưa kết nối socket", accountID)
	}
	return cc.send(cmd)
}

func (h *Hub) Broadcast(cmd ServerCmd) {
	h.mu.RLock()
	list := make([]*clientConn, 0, len(h.clients))
	for _, cc := range h.clients {
		list = append(list, cc)
	}
	h.mu.RUnlock()
	for _, cc := range list {
		_ = cc.send(cmd)
	}
}

func (h *Hub) IsConnected(accountID string) bool {
	h.mu.RLock()
	_, ok := h.clients[accountID]
	h.mu.RUnlock()
	return ok
}

func (h *Hub) Disconnect(accountID string) {
	h.mu.Lock()
	cc, ok := h.clients[accountID]
	if ok {
		delete(h.clients, accountID)
	}
	h.mu.Unlock()
	if ok && cc != nil && cc.conn != nil {
		_ = cc.conn.Close()
	}
}
