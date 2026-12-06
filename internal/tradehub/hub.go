package tradehub

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"auto-up-cskb/internal/model"
	"auto-up-cskb/internal/socket"
)

// Hub là bộ não điều phối giao dịch 3 vai (Acc Up <-> Acc Chứa / Acc Bơm) thuần Go, thread-safe,
// không chạm I/O trực tiếp để dễ unit-test 100% các kịch bản thực chiến 24/7.
type Hub struct {
	mu           sync.Mutex
	nowFn        func() time.Time
	seq          uint64
	queues       map[string][]queueEntry
	sessions     map[string]*activeSession
	helperBusy   map[string]string
	farmerBusy   map[string]string
	awakeHelpers map[string]*helperState
	pendingSleep map[string]*sleepWait
	lastNoHelper map[string]time.Time
}

func NewHub(nowFn func() time.Time) *Hub {
	if nowFn == nil {
		nowFn = time.Now
	}
	return &Hub{
		nowFn:        nowFn,
		queues:       make(map[string][]queueEntry),
		sessions:     make(map[string]*activeSession),
		helperBusy:   make(map[string]string),
		farmerBusy:   make(map[string]string),
		awakeHelpers: make(map[string]*helperState),
		pendingSleep: make(map[string]*sleepWait),
		lastNoHelper: make(map[string]time.Time),
	}
}

func (h *Hub) nextID(prefix string) string {
	h.seq++
	return fmt.Sprintf("%s_%d", prefix, h.seq)
}

func (h *Hub) now() time.Time {
	return h.nowFn()
}

// EnqueueRequest tiếp nhận yêu cầu giao CSKB hoặc bơm Máy Dò từ 1 Acc Up và lập lịch ngay nếu rảnh.
func (h *Hub) EnqueueRequest(farmer model.Account, req socket.TradeRequestPayload, accounts []model.Account, settings model.Settings) []Effect {
	h.mu.Lock()
	defer h.mu.Unlock()

	maxStack := positiveOr(settings.MaxStack, DefaultMaxStack)
	kind := strings.TrimSpace(req.Kind)
	if kind != model.TradeKindDepositCSKB && kind != model.TradeKindRefillMayDo {
		if req.NeedDepositCSKB {
			kind = model.TradeKindDepositCSKB
		} else {
			kind = model.TradeKindRefillMayDo
		}
	}

	if kind == model.TradeKindDepositCSKB && req.BagCSKB <= 0 {
		return []Effect{{
			Kind:      EffectSendPostTradeAction,
			AccountID: farmer.ID,
			PostTradeAction: &PostTradeActionData{
				Action: "return_farm",
				Reason: "Hành trang không có CSKB để giao",
			},
		}}
	}
	if kind == model.TradeKindRefillMayDo && req.BagMaydo >= maxStack {
		return []Effect{{
			Kind:      EffectSendPostTradeAction,
			AccountID: farmer.ID,
			PostTradeAction: &PostTradeActionData{
				Action: "return_farm",
				Reason: "Hành trang đã đầy Máy Dò",
			},
		}}
	}

	if sid := h.farmerBusy[farmer.ID]; sid != "" {
		if sess, ok := h.sessions[sid]; ok {
			if req.NeedRefillMaydo {
				sess.NeedRefillMaydo = true
			}
			return nil
		}
		delete(h.farmerBusy, farmer.ID)
	}

	desiredQty := req.BagCSKB
	if kind == model.TradeKindRefillMayDo {
		quota := EffectiveMayDoQuota(farmer.MaydoQuota, settings.MaydoDefaultQuota, maxStack)
		desiredQty = CalcMayDoTradeQty(quota, maxStack, req.BagMaydo, maxStack)
	}
	charID := req.CharID
	if charID <= 0 {
		charID = farmer.CharID
	}
	charName := strings.TrimSpace(req.CharName)
	if charName == "" {
		charName = farmer.CharName
	}

	entry := queueEntry{
		Item: model.TradeQueueItem{
			ID:         h.nextID("q"),
			Server:     farmer.Server,
			Kind:       kind,
			AccountID:  farmer.ID,
			Username:   farmer.Username,
			CharID:     charID,
			CharName:   charName,
			BagCSKB:    req.BagCSKB,
			BagMaydo:   req.BagMaydo,
			DesiredQty: desiredQty,
			EnqueuedAt: h.now().UnixMilli(),
		},
		NeedDepositCSKB: req.NeedDepositCSKB || kind == model.TradeKindDepositCSKB,
		NeedRefillMaydo: req.NeedRefillMaydo || (req.BagMaydo <= settings.MaydoRefillTrigger),
		BagFree:         req.BagFree,
	}

	var effects []Effect
	if h.enqueueLocked(entry, false) {
		effects = append(effects, Effect{
			Kind:      EffectLog,
			LogLevel:  "TRADE",
			AccountID: farmer.ID,
			Server:    farmer.Server,
			Reason:    fmt.Sprintf("Xếp hàng %s (%s · SL dự kiến %d)", kindLabel(kind), farmer.Server, desiredQty),
		})
	}
	effects = append(effects, h.tryScheduleLocked(accounts, settings)...)
	return effects
}

// OnHelperConnected ghi nhận tab Acc Chứa/Acc Bơm vừa nối socket.
func (h *Hub) OnHelperConnected(acc model.Account, accounts []model.Account, settings model.Settings) []Effect {
	h.mu.Lock()
	defer h.mu.Unlock()
	if acc.Role != model.RoleStorage && acc.Role != model.RoleSupplier {
		return nil
	}
	hs, ok := h.awakeHelpers[acc.ID]
	if !ok {
		hs = &helperState{
			AccountID: acc.ID,
			Role:      acc.Role,
			Server:    acc.Server,
			CharID:    acc.CharID,
			CharName:  acc.CharName,
			BagCSKB:   acc.BagCSKB,
			BoxCSKB:   acc.BoxCSKB,
			BagMaydo:  acc.BagMaydo,
			BoxMaydo:  acc.BoxMaydo,
			BagFree:   acc.BagFree,
			BoxFree:   acc.BoxFree,
		}
		h.awakeHelpers[acc.ID] = hs
	}
	hs.Connected = true
	return nil
}

// OnInventorySynced xử lý ảnh chụp túi + rương thật từ Client (sau khi đăng nhập, sau khi cất/rút rương, hoặc trước khi ngủ đông).
func (h *Hub) OnInventorySynced(acc model.Account, inv socket.InventorySyncedPayload, accounts []model.Account, settings model.Settings) []Effect {
	h.mu.Lock()
	defer h.mu.Unlock()

	maxStack := positiveOr(settings.MaxStack, DefaultMaxStack)
	var effects []Effect

	if acc.Role != model.RoleStorage && acc.Role != model.RoleSupplier {
		return nil
	}

	hs, ok := h.awakeHelpers[acc.ID]
	if !ok {
		hs = &helperState{AccountID: acc.ID, Role: acc.Role, Server: acc.Server}
		h.awakeHelpers[acc.ID] = hs
	}
	hs.Connected = true
	hs.Synced = true
	if inv.CharID > 0 {
		hs.CharID = inv.CharID
	}
	if strings.TrimSpace(inv.CharName) != "" {
		hs.CharName = strings.TrimSpace(inv.CharName)
	}
	hs.BagCSKB = inv.BagCSKB
	hs.BoxCSKB = inv.BoxCSKB
	hs.BagMaydo = inv.BagMaydo
	hs.BoxMaydo = inv.BoxMaydo
	hs.BagFree = inv.BagFree
	hs.BoxFree = inv.BoxFree

	isFull := acc.Role == model.RoleStorage && (inv.StorageFull || IsStorageFull(inv.BoxCSKB, inv.BagCSKB, maxStack))
	isEmpty := acc.Role == model.RoleSupplier && (inv.SupplierEmpty || (inv.BagMaydo+inv.BoxMaydo <= 0))

	if isFull {
		effects = append(effects, Effect{
			Kind:      EffectMarkStorageFull,
			AccountID: acc.ID,
			Server:    acc.Server,
			Flag:      true,
			Reason:    fmt.Sprintf("Acc Chứa đầy cứng %d/%d + %d/%d", inv.BoxCSKB, maxStack, inv.BagCSKB, maxStack),
		})
	}
	if isEmpty {
		effects = append(effects, Effect{
			Kind:      EffectMarkSupplierEmpty,
			AccountID: acc.ID,
			Server:    acc.Server,
			Flag:      true,
			Reason:    "Acc Bơm đã cạn sạch Máy Dò (0)",
		})
	}

	updatedAccounts := patchAccountInSlice(accounts, acc.ID, func(a *model.Account) {
		a.CharID = hs.CharID
		a.CharName = hs.CharName
		a.BagCSKB = hs.BagCSKB
		a.BoxCSKB = hs.BoxCSKB
		a.BagMaydo = hs.BagMaydo
		a.BoxMaydo = hs.BoxMaydo
		a.BagFree = hs.BagFree
		a.BoxFree = hs.BoxFree
		a.LastInventorySync = h.now().UnixMilli()
		if isFull {
			a.StorageFull = true
		}
		if isEmpty {
			a.SupplierEmpty = true
		}
	})

	if _, waitingSleep := h.pendingSleep[acc.ID]; waitingSleep && inv.ReadyToSleep {
		wantKind := model.TradeKindDepositCSKB
		if acc.Role == model.RoleSupplier {
			wantKind = model.TradeKindRefillMayDo
		}
		if settings.BatchTradeQueue && !isFull && !isEmpty && h.hasQueuedForLocked(acc.Server, wantKind) {
			delete(h.pendingSleep, acc.ID)
			effects = append(effects, h.tryScheduleLocked(updatedAccounts, settings)...)
			return effects
		}
		delete(h.pendingSleep, acc.ID)
		delete(h.awakeHelpers, acc.ID)
		effects = append(effects, Effect{
			Kind:      EffectSleepHelper,
			AccountID: acc.ID,
			Server:    acc.Server,
			Reason:    "Đã đồng bộ tồn kho — đóng tab ngủ đông",
		})
		return effects
	}

	if sid := h.helperBusy[acc.ID]; sid != "" {
		if sess, exists := h.sessions[sid]; exists {
			sess.HelperBagCSKB = hs.BagCSKB
			sess.HelperBoxCSKB = hs.BoxCSKB
			sess.HelperBagMaydo = hs.BagMaydo
			sess.HelperBoxMaydo = hs.BoxMaydo
			sess.HelperBagFree = hs.BagFree
			if sess.Session.Kind == model.TradeKindDepositCSKB {
				sess.Session.ReceiverCharID = hs.CharID
				if hs.CharName != "" {
					sess.Session.ReceiverName = hs.CharName
				}
			} else {
				sess.Session.GiverCharID = hs.CharID
				if hs.CharName != "" {
					sess.Session.GiverName = hs.CharName
				}
			}

			if sess.Session.Stage == "waking_partner" {
				if (sess.Session.Kind == model.TradeKindDepositCSKB && (isFull || EffectiveCskbCapacityAfterPrep(hs.BagCSKB, hs.BoxCSKB, hs.BagFree, maxStack) <= 0)) ||
					(sess.Session.Kind == model.TradeKindRefillMayDo && isEmpty) {
					effects = append(effects, h.rotateBusyHelperLocked(sess, updatedAccounts, settings, "Kho thực tế đã đầy/cạn — tự xoay sang acc kế tiếp")...)
					return effects
				}
				effects = append(effects, h.dispatchTradeAssignLocked(sess, updatedAccounts, settings)...)
				return effects
			}
		}
	}

	effects = append(effects, h.tryScheduleLocked(updatedAccounts, settings)...)
	return effects
}
