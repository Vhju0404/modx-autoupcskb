package tradehub

import (
	"time"

	"auto-up-cskb/internal/model"
)

// EffectKind các hành động đầu ra thuần túy do Trade Hub phát sinh để tầng Manager thực thi.
type EffectKind string

const (
	EffectWakeHelper          EffectKind = "wake_helper"
	EffectSleepHelper         EffectKind = "sleep_helper"
	EffectSendTradeAssign     EffectKind = "send_trade_assign"
	EffectSendZoneUpdate      EffectKind = "send_zone_update"
	EffectSendTradeCancel     EffectKind = "send_trade_cancel"
	EffectSendPostTradeAction EffectKind = "send_post_trade_action"
	EffectRecordHistory       EffectKind = "record_history"
	EffectUpdateInventory     EffectKind = "update_inventory"
	EffectMarkStorageFull     EffectKind = "mark_storage_full"
	EffectMarkSupplierEmpty   EffectKind = "mark_supplier_empty"
	EffectAlertTelegram       EffectKind = "alert_telegram"
	EffectLog                 EffectKind = "log"
)

// TradeAssignData payload JSON khớp 1-1 docs/PROTOCOL.md (cmd: "trade_assign").
type TradeAssignData struct {
	SessionID        string `json:"session_id"`
	Kind             string `json:"kind"` // "deposit_cskb" | "refill_maydo"
	ItemID           int    `json:"item_id"`
	Side             string `json:"side"` // "giver" | "receiver"
	PartnerAccountID string `json:"partner_account_id"`
	PartnerCharID    int    `json:"partner_char_id"`
	PartnerCharName  string `json:"partner_char_name"`
	Qty              int    `json:"qty"`
	MaxStack         int    `json:"max_stack"`
	MeetMapID        int    `json:"meet_map_id"`
	MeetZoneID       int    `json:"meet_zone_id"`
	IsZonePicker     bool   `json:"is_zone_picker"`
	TimeoutSec       int    `json:"timeout_sec"`
	PreAction        string `json:"pre_action"` // "none" | "store_cskb" | "withdraw_maydo"
}

// TradeZoneUpdateData payload JSON khớp 1-1 docs/PROTOCOL.md (cmd: "trade_zone_update").
type TradeZoneUpdateData struct {
	SessionID  string `json:"session_id"`
	MeetMapID  int    `json:"meet_map_id"`
	MeetZoneID int    `json:"meet_zone_id"`
}

// TradeCancelData payload JSON khớp 1-1 docs/PROTOCOL.md (cmd: "trade_cancel").
type TradeCancelData struct {
	SessionID string `json:"session_id"`
	Reason    string `json:"reason"`
}

// PostTradeActionData payload JSON khớp 1-1 docs/PROTOCOL.md (cmd: "post_trade_action").
type PostTradeActionData struct {
	SessionID string `json:"session_id"`
	Action    string `json:"action"` // "store_and_sleep" | "sleep" | "stay_for_next" | "return_farm"
	Reason    string `json:"reason,omitempty"`
}

// InventoryDelta dữ liệu tồn kho mới suy ra từ kết quả giao dịch để cập nhật ngay vào Store.
type InventoryDelta struct {
	AccountID string
	BagCSKB   int // -1 = không đổi
	BoxCSKB   int // -1 = không đổi
	BagMaydo  int // -1 = không đổi
	BoxMaydo  int // -1 = không đổi
}

// Effect 1 tác vụ cụ thể mà Manager cần thực thi sau bước chuyển trạng thái của Trade Hub.
type Effect struct {
	Kind       EffectKind
	AccountID  string
	Server     string
	SessionID  string
	Reason     string
	LogLevel   string
	AlertTitle string
	Flag       bool

	Assign          *TradeAssignData
	ZoneUpdate      *TradeZoneUpdateData
	Cancel          *TradeCancelData
	PostTradeAction *PostTradeActionData
	History         *model.TradeHistoryRecord
	InvDelta        *InventoryDelta
}

type queueEntry struct {
	Item            model.TradeQueueItem
	NeedDepositCSKB bool
	NeedRefillMaydo bool
	BagFree         int
}

type helperState struct {
	AccountID string
	Role      string
	Server    string
	Connected bool
	Synced    bool
	CharID    int
	CharName  string
	BagCSKB   int
	BoxCSKB   int
	BagMaydo  int
	BoxMaydo  int
	BagFree   int
	BoxFree   int
}

type sleepWait struct {
	AccountID string
	Server    string
	Role      string
	Deadline  time.Time
	Reason    string
}

type activeSession struct {
	Session          model.TradeSession
	FarmerID         string
	HelperID         string
	FarmerUsername   string
	HelperUsername   string
	FarmerBagCSKB    int
	FarmerBagMaydo   int
	FarmerBagFree    int
	NeedRefillMaydo  bool
	HelperBagCSKB    int
	HelperBoxCSKB    int
	HelperBagMaydo   int
	HelperBoxMaydo   int
	HelperBagFree    int
	PreAction        string
	ZonePickerID     string
	FailedZones      map[int]bool
	StartedAtTime    time.Time
	DeadlineTime     time.Time
}

func (h *Hub) enqueueLocked(entry queueEntry, toFront bool) bool {
	sv := entry.Item.Server
	q := h.queues[sv]
	for i := range q {
		if q[i].Item.AccountID == entry.Item.AccountID && q[i].Item.Kind == entry.Item.Kind {
			q[i].Item.BagCSKB = entry.Item.BagCSKB
			q[i].Item.BagMaydo = entry.Item.BagMaydo
			q[i].Item.DesiredQty = entry.Item.DesiredQty
			if entry.Item.CharID > 0 {
				q[i].Item.CharID = entry.Item.CharID
			}
			if entry.Item.CharName != "" {
				q[i].Item.CharName = entry.Item.CharName
			}
			q[i].NeedDepositCSKB = q[i].NeedDepositCSKB || entry.NeedDepositCSKB
			q[i].NeedRefillMaydo = q[i].NeedRefillMaydo || entry.NeedRefillMaydo
			q[i].BagFree = entry.BagFree
			h.queues[sv] = q
			return false
		}
	}
	if toFront {
		h.queues[sv] = append([]queueEntry{entry}, q...)
	} else {
		h.queues[sv] = append(q, entry)
	}
	return true
}

func (h *Hub) removeQueueByAccountLocked(accountID string) {
	for sv, q := range h.queues {
		kept := q[:0]
		for _, item := range q {
			if item.Item.AccountID != accountID {
				kept = append(kept, item)
			}
		}
		if len(kept) == 0 {
			delete(h.queues, sv)
		} else {
			h.queues[sv] = kept
		}
	}
}

func (h *Hub) hasQueuedForLocked(server, kind string) bool {
	for _, entry := range h.queues[server] {
		if entry.Item.Kind == kind && h.farmerBusy[entry.Item.AccountID] == "" {
			return true
		}
	}
	return false
}
