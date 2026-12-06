package tradehub

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"auto-up-cskb/internal/model"
)

func (s *activeSession) partnerOf(accountID string) string {
	if s.Session.GiverID == accountID {
		return s.Session.ReceiverID
	}
	return s.Session.GiverID
}

func (h *Hub) findSessionLocked(sessionID, accountID string) *activeSession {
	if sessionID != "" {
		if s, ok := h.sessions[sessionID]; ok {
			return s
		}
	}
	if accountID != "" {
		if sid := h.farmerBusy[accountID]; sid != "" {
			if s, ok := h.sessions[sid]; ok {
				return s
			}
		}
		if sid := h.helperBusy[accountID]; sid != "" {
			if s, ok := h.sessions[sid]; ok {
				return s
			}
		}
	}
	return nil
}

func (h *Hub) tryScheduleLocked(accounts []model.Account, settings model.Settings) []Effect {
	var effects []Effect
	maxStack := positiveOr(settings.MaxStack, DefaultMaxStack)
	timeoutSec := positiveOr(settings.TradeTimeoutSec, 100)
	meetMap := settings.MeetMapID
	if meetMap != 5 && meetMap != 84 {
		meetMap = 5
	}

	accByID := make(map[string]model.Account, len(accounts))
	for _, a := range accounts {
		accByID[a.ID] = a
	}

	servers := make([]string, 0, len(h.queues))
	for sv := range h.queues {
		servers = append(servers, sv)
	}
	sort.Strings(servers)

	for _, sv := range servers {
		q := h.queues[sv]
		i := 0
		for i < len(q) {
			entry := q[i]
			farmerID := entry.Item.AccountID
			if h.farmerBusy[farmerID] != "" {
				i++
				continue
			}
			farmer, ok := accByID[farmerID]
			if !ok {
				q = append(q[:i], q[i+1:]...)
				continue
			}

			helper, hasNonExhausted, pickEffects := h.pickHelperLocked(sv, entry.Item.Kind, accounts, maxStack)
			effects = append(effects, pickEffects...)
			if helper == nil {
				if !hasNonExhausted {
					key := sv + ":" + entry.Item.Kind
					if last := h.lastNoHelper[key]; last.IsZero() || h.now().Sub(last) >= 5*time.Minute {
						h.lastNoHelper[key] = h.now()
						title := "Hết Acc Chứa CSKB còn trống"
						detail := fmt.Sprintf("Server %s không còn Acc Chứa trống (đã đầy 2×%d hoặc chưa cấu hình). Vui lòng thêm Acc Chứa hoặc Reset kho!", sv, maxStack)
						if entry.Item.Kind == model.TradeKindRefillMayDo {
							title = "Hết Acc Bơm Máy Dò"
							detail = fmt.Sprintf("Server %s không còn Acc Bơm còn Máy Dò (đều cạn 0 hoặc chưa cấu hình). Vui lòng nạp thêm Máy Dò hoặc thêm Acc Bơm!", sv)
						}
						effects = append(effects,
							Effect{Kind: EffectLog, LogLevel: "WARN", AccountID: farmerID, Server: sv, Reason: detail},
							Effect{Kind: EffectAlertTelegram, Server: sv, AlertTitle: title, Reason: detail},
						)
					}
				}
				i++
				continue
			}

			q = append(q[:i], q[i+1:]...)
			delete(h.pendingSleep, helper.ID)

			sid := h.nextID("trd")
			now := h.now()
			itemID := model.ItemIDCSKB
			giverID, giverName, giverCharID := farmer.ID, bestName(entry.Item.CharName, farmer.Username), entry.Item.CharID
			recvID, recvName, recvCharID := helper.ID, bestName(helper.CharName, helper.Username), helper.CharID
			if entry.Item.Kind == model.TradeKindRefillMayDo {
				itemID = model.ItemIDMayDo
				giverID, giverName, giverCharID = helper.ID, bestName(helper.CharName, helper.Username), helper.CharID
				recvID, recvName, recvCharID = farmer.ID, bestName(entry.Item.CharName, farmer.Username), entry.Item.CharID
			}

			hs := h.awakeHelpers[helper.ID]
			helperBagCSKB, helperBoxCSKB := helper.BagCSKB, helper.BoxCSKB
			helperBagMaydo, helperBoxMaydo := helper.BagMaydo, helper.BoxMaydo
			helperBagFree := helper.BagFree
			if helper.LastInventorySync == 0 && helperBagFree == 0 {
				helperBagFree = 20
			}
			if hs != nil && hs.Synced {
				helperBagCSKB, helperBoxCSKB = hs.BagCSKB, hs.BoxCSKB
				helperBagMaydo, helperBoxMaydo = hs.BagMaydo, hs.BoxMaydo
				helperBagFree = hs.BagFree
				if hs.CharID > 0 {
					if entry.Item.Kind == model.TradeKindDepositCSKB {
						recvCharID = hs.CharID
						if hs.CharName != "" {
							recvName = hs.CharName
						}
					} else {
						giverCharID = hs.CharID
						if hs.CharName != "" {
							giverName = hs.CharName
						}
					}
				}
			}

			sess := &activeSession{
				Session: model.TradeSession{
					SessionID:      sid,
					Server:         sv,
					Kind:           entry.Item.Kind,
					ItemID:         itemID,
					GiverID:        giverID,
					GiverName:      giverName,
					GiverCharID:    giverCharID,
					ReceiverID:     recvID,
					ReceiverName:   recvName,
					ReceiverCharID: recvCharID,
					PlannedQty:     entry.Item.DesiredQty,
					MeetMapID:      meetMap,
					MeetZoneID:     settings.MeetZoneID,
					Stage:          "waking_partner",
					StartedAt:      now.UnixMilli(),
					DeadlineAt:     now.Add(time.Duration(timeoutSec) * time.Second).UnixMilli(),
				},
				FarmerID:        farmer.ID,
				HelperID:        helper.ID,
				FarmerUsername:  farmer.Username,
				HelperUsername:  helper.Username,
				FarmerBagCSKB:   entry.Item.BagCSKB,
				FarmerBagMaydo:  entry.Item.BagMaydo,
				FarmerBagFree:   entry.BagFree,
				NeedRefillMaydo: entry.NeedRefillMaydo,
				HelperBagCSKB:   helperBagCSKB,
				HelperBoxCSKB:   helperBoxCSKB,
				HelperBagMaydo:  helperBagMaydo,
				HelperBoxMaydo:  helperBoxMaydo,
				HelperBagFree:   helperBagFree,
				FailedZones:     make(map[int]bool),
				StartedAtTime:   now,
				DeadlineTime:    now.Add(time.Duration(timeoutSec) * time.Second),
			}

			h.sessions[sid] = sess
			h.farmerBusy[farmer.ID] = sid
			h.helperBusy[helper.ID] = sid

			if hs != nil && hs.Connected && hs.Synced {
				effects = append(effects, h.dispatchTradeAssignLocked(sess, accounts, settings)...)
			} else {
				effects = append(effects,
					Effect{
						Kind:      EffectWakeHelper,
						AccountID: helper.ID,
						Server:    sv,
						SessionID: sid,
						Reason:    fmt.Sprintf("Đánh thức %s phục vụ %s (%s)", helper.Username, farmer.Username, kindLabel(entry.Item.Kind)),
					},
					Effect{
						Kind:      EffectLog,
						LogLevel:  "TRADE",
						AccountID: helper.ID,
						Server:    sv,
						Reason:    fmt.Sprintf("Đánh thức %s cho phiên %s (%s)", helper.Username, sid, kindLabel(entry.Item.Kind)),
					},
				)
			}
		}
		if len(q) == 0 {
			delete(h.queues, sv)
		} else {
			h.queues[sv] = q
		}
	}
	return effects
}

func (h *Hub) pickHelperLocked(server, kind string, accounts []model.Account, maxStack int) (*model.Account, bool, []Effect) {
	wantRole := model.RoleStorage
	if kind == model.TradeKindRefillMayDo {
		wantRole = model.RoleSupplier
	}

	var effects []Effect
	var firstIdle *model.Account
	var awakeIdle *model.Account
	hasAnyEligible := false

	for idx := range accounts {
		acc := accounts[idx]
		if !strings.EqualFold(acc.Server, server) || acc.Role != wantRole || !acc.Enabled {
			continue
		}

		bagCSKB, boxCSKB := acc.BagCSKB, acc.BoxCSKB
		bagMaydo, boxMaydo := acc.BagMaydo, acc.BoxMaydo
		bagFree := acc.BagFree
		synced := acc.LastInventorySync > 0
		if hs, ok := h.awakeHelpers[acc.ID]; ok && hs.Synced {
			bagCSKB, boxCSKB = hs.BagCSKB, hs.BoxCSKB
			bagMaydo, boxMaydo = hs.BagMaydo, hs.BoxMaydo
			bagFree = hs.BagFree
			synced = true
		}

		if wantRole == model.RoleStorage {
			if acc.StorageFull {
				continue
			}
			if synced && (IsStorageFull(boxCSKB, bagCSKB, maxStack) || EffectiveCskbCapacityAfterPrep(bagCSKB, boxCSKB, bagFree, maxStack) <= 0) {
				effects = append(effects, Effect{
					Kind:      EffectMarkStorageFull,
					AccountID: acc.ID,
					Server:    server,
					Flag:      true,
					Reason:    fmt.Sprintf("Acc Chứa %s đã đầy %d/%d + %d/%d", acc.Username, boxCSKB, maxStack, bagCSKB, maxStack),
				})
				continue
			}
		} else {
			if acc.SupplierEmpty {
				continue
			}
			if synced && bagMaydo+boxMaydo <= 0 {
				effects = append(effects, Effect{
					Kind:      EffectMarkSupplierEmpty,
					AccountID: acc.ID,
					Server:    server,
					Flag:      true,
					Reason:    fmt.Sprintf("Acc Bơm %s đã hết Máy Dò (0)", acc.Username),
				})
				continue
			}
		}

		hasAnyEligible = true
		if h.helperBusy[acc.ID] != "" {
			continue
		}
		accCopy := acc
		if hs, ok := h.awakeHelpers[acc.ID]; ok && hs.Connected && hs.Synced && awakeIdle == nil {
			awakeIdle = &accCopy
		}
		if firstIdle == nil {
			firstIdle = &accCopy
		}
	}

	if awakeIdle != nil {
		return awakeIdle, hasAnyEligible, effects
	}
	return firstIdle, hasAnyEligible, effects
}

func (h *Hub) dispatchTradeAssignLocked(sess *activeSession, accounts []model.Account, settings model.Settings) []Effect {
	maxStack := positiveOr(settings.MaxStack, DefaultMaxStack)
	timeoutSec := positiveOr(settings.TradeTimeoutSec, 100)
	farmer := findAccount(accounts, sess.FarmerID)

	if sess.Session.Kind == model.TradeKindDepositCSKB {
		plan := CalcCskbTradeQty(sess.FarmerBagCSKB, sess.HelperBagCSKB, sess.HelperBoxCSKB, sess.HelperBagFree, maxStack)
		if plan.StorageFull {
			return h.rotateBusyHelperLocked(sess, accounts, settings, "Acc Chứa đã đầy 2×max_stack — xoay sang acc kế tiếp")
		}
		if plan.NeedPrepHome {
			sess.PreAction = "store_cskb"
			effCap := EffectiveCskbCapacityAfterPrep(sess.HelperBagCSKB, sess.HelperBoxCSKB, sess.HelperBagFree, maxStack)
			planned := sess.FarmerBagCSKB
			if planned > effCap {
				planned = effCap
			}
			sess.Session.PlannedQty = planned
		} else {
			sess.PreAction = "none"
			sess.Session.PlannedQty = plan.TradeQty
		}
	} else {
		quota := EffectiveMayDoQuota(farmer.MaydoQuota, settings.MaydoDefaultQuota, maxStack)
		supplierAvail := sess.HelperBagMaydo + sess.HelperBoxMaydo
		planned := CalcMayDoTradeQty(quota, supplierAvail, sess.FarmerBagMaydo, maxStack)
		sess.Session.PlannedQty = planned
		if sess.HelperBagMaydo < planned && sess.HelperBoxMaydo > 0 {
			sess.PreAction = "withdraw_maydo"
		} else {
			sess.PreAction = "none"
		}
	}

	if sess.Session.PlannedQty <= 0 {
		return h.cancelSessionLocked(sess, "cancelled", "Số lượng giao dịch tính ra = 0", accounts, settings)
	}

	now := h.now()
	sess.DeadlineTime = now.Add(time.Duration(timeoutSec) * time.Second)
	sess.Session.DeadlineAt = sess.DeadlineTime.UnixMilli()
	if sess.Session.MeetZoneID >= 0 {
		sess.Session.Stage = "zone_locked"
		sess.ZonePickerID = ""
	} else {
		sess.Session.Stage = "navigating"
		sess.ZonePickerID = sess.FarmerID
	}

	effects := h.buildAssignEffectsLocked(sess, settings)
	effects = append(effects, Effect{
		Kind:      EffectLog,
		LogLevel:  "TRADE",
		AccountID: sess.FarmerID,
		Server:    sess.Session.Server,
		Reason: fmt.Sprintf("Ghép phiên %s: %s → %s (%d %s, Map %d, K%d, pre=%s)",
			sess.Session.SessionID, sess.Session.GiverName, sess.Session.ReceiverName,
			sess.Session.PlannedQty, itemLabel(sess.Session.ItemID),
			sess.Session.MeetMapID, sess.Session.MeetZoneID, sess.PreAction),
	})
	return effects
}

func (h *Hub) buildAssignEffectsLocked(sess *activeSession, settings model.Settings) []Effect {
	maxStack := positiveOr(settings.MaxStack, DefaultMaxStack)
	timeoutSec := positiveOr(settings.TradeTimeoutSec, 100)

	giverPre, recvPre := "none", "none"
	if sess.Session.Kind == model.TradeKindDepositCSKB {
		recvPre = sess.PreAction
	} else {
		giverPre = sess.PreAction
	}

	giverAssign := &TradeAssignData{
		SessionID:        sess.Session.SessionID,
		Kind:             sess.Session.Kind,
		ItemID:           sess.Session.ItemID,
		Side:             "giver",
		PartnerAccountID: sess.Session.ReceiverID,
		PartnerCharID:    sess.Session.ReceiverCharID,
		PartnerCharName:  sess.Session.ReceiverName,
		Qty:              sess.Session.PlannedQty,
		MaxStack:         maxStack,
		MeetMapID:        sess.Session.MeetMapID,
		MeetZoneID:       sess.Session.MeetZoneID,
		IsZonePicker:     sess.Session.MeetZoneID < 0 && sess.ZonePickerID == sess.Session.GiverID,
		TimeoutSec:       timeoutSec,
		PreAction:        giverPre,
	}
	recvAssign := &TradeAssignData{
		SessionID:        sess.Session.SessionID,
		Kind:             sess.Session.Kind,
		ItemID:           sess.Session.ItemID,
		Side:             "receiver",
		PartnerAccountID: sess.Session.GiverID,
		PartnerCharID:    sess.Session.GiverCharID,
		PartnerCharName:  sess.Session.GiverName,
		Qty:              sess.Session.PlannedQty,
		MaxStack:         maxStack,
		MeetMapID:        sess.Session.MeetMapID,
		MeetZoneID:       sess.Session.MeetZoneID,
		IsZonePicker:     sess.Session.MeetZoneID < 0 && sess.ZonePickerID == sess.Session.ReceiverID,
		TimeoutSec:       timeoutSec,
		PreAction:        recvPre,
	}

	return []Effect{
		{Kind: EffectSendTradeAssign, AccountID: sess.Session.GiverID, SessionID: sess.Session.SessionID, Assign: giverAssign},
		{Kind: EffectSendTradeAssign, AccountID: sess.Session.ReceiverID, SessionID: sess.Session.SessionID, Assign: recvAssign},
	}
}

func patchAccountInSlice(list []model.Account, id string, fn func(*model.Account)) []model.Account {
	out := make([]model.Account, len(list))
	copy(out, list)
	for i := range out {
		if out[i].ID == id {
			fn(&out[i])
			break
		}
	}
	return out
}

func findAccount(list []model.Account, id string) model.Account {
	for _, a := range list {
		if a.ID == id {
			return a
		}
	}
	return model.Account{}
}

func positiveOr(v, def int) int {
	if v <= 0 {
		return def
	}
	return v
}

func bestName(primary, fallback string) string {
	if strings.TrimSpace(primary) != "" {
		return strings.TrimSpace(primary)
	}
	return fallback
}

func kindLabel(kind string) string {
	if kind == model.TradeKindRefillMayDo {
		return "Bơm Máy Dò"
	}
	return "Giao CSKB"
}

func itemLabel(itemID int) string {
	if itemID == model.ItemIDMayDo {
		return "Máy Dò"
	}
	return "CSKB"
}
