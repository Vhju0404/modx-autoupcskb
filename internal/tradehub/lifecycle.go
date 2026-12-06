package tradehub

import (
	"fmt"
	"time"

	"auto-up-cskb/internal/model"
	"auto-up-cskb/internal/socket"
)

func (h *Hub) completeSessionLocked(sess *activeSession, senderID string, p socket.TradeProgressPayload, accounts []model.Account, settings model.Settings) []Effect {
	maxStack := positiveOr(settings.MaxStack, DefaultMaxStack)
	qty := p.ActualQty
	if qty <= 0 {
		qty = sess.Session.PlannedQty
	}

	giverAfterBag, recvAfterBag, recvAfterBox, invEffects := h.computePostTradeInventoryLocked(sess, senderID, p, qty, maxStack)
	effects := append([]Effect{}, invEffects...)

	rec := &model.TradeHistoryRecord{
		ID:               h.nextID("hist"),
		Timestamp:        h.now().UnixMilli(),
		Server:           sess.Session.Server,
		Kind:             sess.Session.Kind,
		ItemID:           sess.Session.ItemID,
		GiverID:          sess.Session.GiverID,
		GiverName:        sess.Session.GiverName,
		ReceiverID:       sess.Session.ReceiverID,
		ReceiverName:     sess.Session.ReceiverName,
		Qty:              qty,
		MeetMapID:        sess.Session.MeetMapID,
		MeetZoneID:       sess.Session.MeetZoneID,
		GiverAfterBag:    giverAfterBag,
		ReceiverAfterBag: recvAfterBag,
		ReceiverAfterBox: recvAfterBox,
		Status:           "success",
	}
	effects = append(effects, Effect{
		Kind:      EffectRecordHistory,
		Server:    sess.Session.Server,
		SessionID: sess.Session.SessionID,
		History:   rec,
	})

	h.releaseSessionLocked(sess)

	updatedAccounts := patchAccountInSlice(accounts, sess.HelperID, func(a *model.Account) {
		if hs, ok := h.awakeHelpers[sess.HelperID]; ok {
			a.BagCSKB = hs.BagCSKB
			a.BoxCSKB = hs.BoxCSKB
			a.BagMaydo = hs.BagMaydo
			a.BoxMaydo = hs.BoxMaydo
			a.LastInventorySync = h.now().UnixMilli()
		}
	})
	updatedAccounts = patchAccountInSlice(updatedAccounts, sess.FarmerID, func(a *model.Account) {
		if sess.Session.Kind == model.TradeKindDepositCSKB {
			a.BagCSKB = giverAfterBag
		} else {
			a.BagMaydo = recvAfterBag
		}
	})

	effects = append(effects, h.decideFarmerPostTradeLocked(sess, giverAfterBag, updatedAccounts, settings, maxStack)...)
	helperEffects, updatedAccounts := h.decideHelperPostTradeLocked(sess, recvAfterBag, recvAfterBox, updatedAccounts, settings, maxStack)
	effects = append(effects, helperEffects...)

	effects = append(effects, h.tryScheduleLocked(updatedAccounts, settings)...)
	return effects
}

func (h *Hub) computePostTradeInventoryLocked(sess *activeSession, senderID string, p socket.TradeProgressPayload, qty, maxStack int) (int, int, int, []Effect) {
	isFromGiver := senderID == sess.Session.GiverID
	isFromReceiver := senderID == sess.Session.ReceiverID

	if sess.Session.Kind == model.TradeKindDepositCSKB {
		var giverAfterBag int
		if isFromGiver && (p.GiverAfterBag > 0 || p.ActualQty > 0 || sess.FarmerBagCSKB <= qty) {
			giverAfterBag = p.GiverAfterBag
		} else {
			giverAfterBag = sess.FarmerBagCSKB - qty
		}
		if giverAfterBag < 0 {
			giverAfterBag = 0
		}

		var recvAfterBag, recvAfterBox int
		if isFromReceiver && (p.ReceiverAfterBag > 0 || p.ReceiverAfterBox > 0) {
			recvAfterBag = p.ReceiverAfterBag
			recvAfterBox = p.ReceiverAfterBox
		} else {
			baseBag, baseBox := sess.HelperBagCSKB, sess.HelperBoxCSKB
			if sess.PreAction == "store_cskb" && baseBox < maxStack {
				mv := maxStack - baseBox
				if mv > baseBag {
					mv = baseBag
				}
				baseBox += mv
				baseBag -= mv
			}
			recvAfterBag = baseBag + qty
			recvAfterBox = baseBox
		}
		if recvAfterBag < 0 {
			recvAfterBag = 0
		}
		if recvAfterBox < 0 {
			recvAfterBox = 0
		}

		if hs, ok := h.awakeHelpers[sess.HelperID]; ok {
			hs.BagCSKB = recvAfterBag
			hs.BoxCSKB = recvAfterBox
		}
		return giverAfterBag, recvAfterBag, recvAfterBox, []Effect{
			{Kind: EffectUpdateInventory, AccountID: sess.FarmerID, InvDelta: &InventoryDelta{AccountID: sess.FarmerID, BagCSKB: giverAfterBag, BoxCSKB: -1, BagMaydo: -1, BoxMaydo: -1}},
			{Kind: EffectUpdateInventory, AccountID: sess.HelperID, InvDelta: &InventoryDelta{AccountID: sess.HelperID, BagCSKB: recvAfterBag, BoxCSKB: recvAfterBox, BagMaydo: -1, BoxMaydo: -1}},
		}
	}

	// Chiều bơm Máy Dò (refill_maydo): Giver = Supplier, Receiver = Farmer.
	var recvAfterBag int
	if isFromReceiver && p.ReceiverAfterBag > 0 {
		recvAfterBag = p.ReceiverAfterBag
	} else {
		recvAfterBag = sess.FarmerBagMaydo + qty
	}
	recvAfterBox := 0
	if isFromReceiver && p.ReceiverAfterBox > 0 {
		recvAfterBox = p.ReceiverAfterBox
	}

	suppTotalAfter := sess.HelperBagMaydo + sess.HelperBoxMaydo - qty
	if suppTotalAfter < 0 {
		suppTotalAfter = 0
	}
	suppBoxAfter := sess.HelperBoxMaydo
	var giverAfterBag int
	if isFromGiver && (p.GiverAfterBag > 0 || p.ActualQty > 0 || suppTotalAfter == 0) {
		giverAfterBag = p.GiverAfterBag
		if giverAfterBag < 0 {
			giverAfterBag = 0
		}
		if suppBoxAfter > suppTotalAfter-giverAfterBag {
			suppBoxAfter = suppTotalAfter - giverAfterBag
			if suppBoxAfter < 0 {
				suppBoxAfter = 0
			}
		}
	} else {
		if sess.PreAction == "withdraw_maydo" {
			needDraw := qty - sess.HelperBagMaydo
			if needDraw > suppBoxAfter {
				needDraw = suppBoxAfter
			}
			if needDraw > 0 {
				suppBoxAfter -= needDraw
			}
		}
		giverAfterBag = suppTotalAfter - suppBoxAfter
		if giverAfterBag < 0 {
			giverAfterBag = 0
		}
	}

	if hs, ok := h.awakeHelpers[sess.HelperID]; ok {
		hs.BagMaydo = giverAfterBag
		hs.BoxMaydo = suppBoxAfter
	}
	return giverAfterBag, recvAfterBag, recvAfterBox, []Effect{
		{Kind: EffectUpdateInventory, AccountID: sess.FarmerID, InvDelta: &InventoryDelta{AccountID: sess.FarmerID, BagCSKB: -1, BoxCSKB: -1, BagMaydo: recvAfterBag, BoxMaydo: -1}},
		{Kind: EffectUpdateInventory, AccountID: sess.HelperID, InvDelta: &InventoryDelta{AccountID: sess.HelperID, BagCSKB: -1, BoxCSKB: -1, BagMaydo: giverAfterBag, BoxMaydo: suppBoxAfter}},
	}
}

func (h *Hub) decideFarmerPostTradeLocked(sess *activeSession, giverAfterBag int, accounts []model.Account, settings model.Settings, maxStack int) []Effect {
	farmerContinues := false
	if sess.Session.Kind == model.TradeKindDepositCSKB {
		if settings.DepositCleanRemainder && giverAfterBag > 0 && h.hasEligibleHelperLocked(sess.Session.Server, model.TradeKindDepositCSKB, accounts, maxStack) {
			farmerAcc := findAccount(accounts, sess.FarmerID)
			h.enqueueLocked(queueEntry{
				Item: model.TradeQueueItem{
					ID:         h.nextID("q"),
					Server:     sess.Session.Server,
					Kind:       model.TradeKindDepositCSKB,
					AccountID:  sess.FarmerID,
					Username:   sess.FarmerUsername,
					CharID:     sess.Session.GiverCharID,
					CharName:   sess.Session.GiverName,
					BagCSKB:    giverAfterBag,
					BagMaydo:   sess.FarmerBagMaydo,
					DesiredQty: giverAfterBag,
					EnqueuedAt: h.now().UnixMilli(),
				},
				NeedDepositCSKB: true,
				NeedRefillMaydo: sess.NeedRefillMaydo,
				BagFree:         farmerAcc.BagFree,
			}, true)
			farmerContinues = true
		} else if settings.CombineCskbAndMaydoTrip && (sess.NeedRefillMaydo || sess.FarmerBagMaydo <= settings.MaydoRefillTrigger) && h.hasEligibleHelperLocked(sess.Session.Server, model.TradeKindRefillMayDo, accounts, maxStack) {
			farmerAcc := findAccount(accounts, sess.FarmerID)
			quota := EffectiveMayDoQuota(farmerAcc.MaydoQuota, settings.MaydoDefaultQuota, maxStack)
			desired := CalcMayDoTradeQty(quota, maxStack, sess.FarmerBagMaydo, maxStack)
			if desired > 0 {
				h.enqueueLocked(queueEntry{
					Item: model.TradeQueueItem{
						ID:         h.nextID("q"),
						Server:     sess.Session.Server,
						Kind:       model.TradeKindRefillMayDo,
						AccountID:  sess.FarmerID,
						Username:   sess.FarmerUsername,
						CharID:     sess.Session.GiverCharID,
						CharName:   sess.Session.GiverName,
						BagCSKB:    giverAfterBag,
						BagMaydo:   sess.FarmerBagMaydo,
						DesiredQty: desired,
						EnqueuedAt: h.now().UnixMilli(),
					},
					NeedRefillMaydo: true,
					BagFree:         sess.FarmerBagFree,
				}, true)
				farmerContinues = true
			}
		}
	}

	action := "return_farm"
	reason := "Hoàn tất giao dịch — quay về Tương Lai farm tiếp"
	if farmerContinues {
		action = "stay_for_next"
		reason = "Gộp chuyến giao dịch kế tiếp tại cùng điểm hẹn"
	}
	return []Effect{{
		Kind:            EffectSendPostTradeAction,
		AccountID:       sess.FarmerID,
		SessionID:       sess.Session.SessionID,
		PostTradeAction: &PostTradeActionData{SessionID: sess.Session.SessionID, Action: action, Reason: reason},
	}}
}

func (h *Hub) decideHelperPostTradeLocked(sess *activeSession, recvAfterBag, recvAfterBox int, accounts []model.Account, settings model.Settings, maxStack int) ([]Effect, []model.Account) {
	var effects []Effect
	if sess.Session.Kind == model.TradeKindDepositCSKB {
		if IsStorageFull(recvAfterBox, recvAfterBag, maxStack) {
			accounts = patchAccountInSlice(accounts, sess.HelperID, func(a *model.Account) { a.StorageFull = true })
			effects = append(effects,
				Effect{Kind: EffectMarkStorageFull, AccountID: sess.HelperID, Server: sess.Session.Server, Flag: true, Reason: fmt.Sprintf("Acc Chứa %s đạt trần %d/%d", sess.HelperUsername, recvAfterBox+recvAfterBag, 2*maxStack)},
				Effect{Kind: EffectSendPostTradeAction, AccountID: sess.HelperID, SessionID: sess.Session.SessionID, PostTradeAction: &PostTradeActionData{SessionID: sess.Session.SessionID, Action: "sleep", Reason: "Kho đã đầy 2×max_stack — ngủ đông"}},
			)
			h.markPendingSleepLocked(sess.HelperID, sess.Session.Server, model.RoleStorage, 12*time.Second, "Kho đầy — ngủ đông")
		} else if settings.BatchTradeQueue && h.hasQueuedForLocked(sess.Session.Server, model.TradeKindDepositCSKB) {
			effects = append(effects, Effect{
				Kind:            EffectSendPostTradeAction,
				AccountID:       sess.HelperID,
				SessionID:       sess.Session.SessionID,
				PostTradeAction: &PostTradeActionData{SessionID: sess.Session.SessionID, Action: "stay_for_next", Reason: "Còn Acc Up xếp hàng — gom đơn tiếp không tắt tab"},
			})
		} else if recvAfterBox < maxStack && recvAfterBag > 0 {
			effects = append(effects, Effect{
				Kind:            EffectSendPostTradeAction,
				AccountID:       sess.HelperID,
				SessionID:       sess.Session.SessionID,
				PostTradeAction: &PostTradeActionData{SessionID: sess.Session.SessionID, Action: "store_and_sleep", Reason: "Về nhà cất CSKB vào rương rồi ngủ đông"},
			})
			h.markPendingSleepLocked(sess.HelperID, sess.Session.Server, model.RoleStorage, 45*time.Second, "Cất rương xong — ngủ đông")
		} else {
			effects = append(effects, Effect{
				Kind:            EffectSendPostTradeAction,
				AccountID:       sess.HelperID,
				SessionID:       sess.Session.SessionID,
				PostTradeAction: &PostTradeActionData{SessionID: sess.Session.SessionID, Action: "sleep", Reason: "Hoàn tất — ngủ đông chờ đợt sau"},
			})
			h.markPendingSleepLocked(sess.HelperID, sess.Session.Server, model.RoleStorage, 12*time.Second, "Ngủ đông chờ gọi")
		}
		return effects, accounts
	}

	suppRemain := 0
	if hs := h.awakeHelpers[sess.HelperID]; hs != nil {
		suppRemain = hs.BagMaydo + hs.BoxMaydo
	}
	if suppRemain <= 0 {
		accounts = patchAccountInSlice(accounts, sess.HelperID, func(a *model.Account) { a.SupplierEmpty = true })
		effects = append(effects,
			Effect{Kind: EffectMarkSupplierEmpty, AccountID: sess.HelperID, Server: sess.Session.Server, Flag: true, Reason: fmt.Sprintf("Acc Bơm %s đã hết sạch Máy Dò", sess.HelperUsername)},
			Effect{Kind: EffectSendPostTradeAction, AccountID: sess.HelperID, SessionID: sess.Session.SessionID, PostTradeAction: &PostTradeActionData{SessionID: sess.Session.SessionID, Action: "sleep", Reason: "Cạn Máy Dò — ngủ đông"}},
		)
		h.markPendingSleepLocked(sess.HelperID, sess.Session.Server, model.RoleSupplier, 12*time.Second, "Hết Máy Dò — ngủ đông")
	} else if settings.BatchTradeQueue && h.hasQueuedForLocked(sess.Session.Server, model.TradeKindRefillMayDo) {
		effects = append(effects, Effect{
			Kind:            EffectSendPostTradeAction,
			AccountID:       sess.HelperID,
			SessionID:       sess.Session.SessionID,
			PostTradeAction: &PostTradeActionData{SessionID: sess.Session.SessionID, Action: "stay_for_next", Reason: "Còn Acc Up chờ bơm Máy Dò — bơm tiếp không tắt tab"},
		})
	} else {
		effects = append(effects, Effect{
			Kind:            EffectSendPostTradeAction,
			AccountID:       sess.HelperID,
			SessionID:       sess.Session.SessionID,
			PostTradeAction: &PostTradeActionData{SessionID: sess.Session.SessionID, Action: "sleep", Reason: "Hoàn tất bơm Máy Dò — ngủ đông"},
		})
		h.markPendingSleepLocked(sess.HelperID, sess.Session.Server, model.RoleSupplier, 12*time.Second, "Ngủ đông chờ gọi")
	}
	return effects, accounts
}

func (h *Hub) rotateBusyHelperLocked(sess *activeSession, accounts []model.Account, settings model.Settings, reason string) []Effect {
	oldHelper := sess.HelperID
	oldRole := model.RoleStorage
	farmerCharID, farmerCharName := sess.Session.GiverCharID, sess.Session.GiverName
	if sess.Session.Kind == model.TradeKindRefillMayDo {
		oldRole = model.RoleSupplier
		farmerCharID, farmerCharName = sess.Session.ReceiverCharID, sess.Session.ReceiverName
	}

	h.releaseSessionLocked(sess)
	h.enqueueLocked(queueEntry{
		Item: model.TradeQueueItem{
			ID:         h.nextID("q"),
			Server:     sess.Session.Server,
			Kind:       sess.Session.Kind,
			AccountID:  sess.FarmerID,
			Username:   sess.FarmerUsername,
			CharID:     farmerCharID,
			CharName:   farmerCharName,
			BagCSKB:    sess.FarmerBagCSKB,
			BagMaydo:   sess.FarmerBagMaydo,
			DesiredQty: sess.Session.PlannedQty,
			EnqueuedAt: h.now().UnixMilli(),
		},
		NeedDepositCSKB: sess.Session.Kind == model.TradeKindDepositCSKB,
		NeedRefillMaydo: sess.NeedRefillMaydo,
		BagFree:         sess.FarmerBagFree,
	}, true)

	h.markPendingSleepLocked(oldHelper, sess.Session.Server, oldRole, 12*time.Second, reason)
	effects := []Effect{
		{
			Kind:            EffectSendPostTradeAction,
			AccountID:       oldHelper,
			SessionID:       sess.Session.SessionID,
			PostTradeAction: &PostTradeActionData{SessionID: sess.Session.SessionID, Action: "sleep", Reason: reason},
		},
		{Kind: EffectLog, LogLevel: "TRADE", AccountID: oldHelper, Server: sess.Session.Server, Reason: reason},
	}
	effects = append(effects, h.tryScheduleLocked(accounts, settings)...)
	return effects
}

func (h *Hub) cancelSessionLocked(sess *activeSession, status, reason string, accounts []model.Account, settings model.Settings) []Effect {
	h.releaseSessionLocked(sess)
	helperRole := model.RoleStorage
	if sess.Session.Kind == model.TradeKindRefillMayDo {
		helperRole = model.RoleSupplier
	}

	effects := []Effect{
		{Kind: EffectSendTradeCancel, AccountID: sess.Session.GiverID, SessionID: sess.Session.SessionID, Cancel: &TradeCancelData{SessionID: sess.Session.SessionID, Reason: reason}},
		{Kind: EffectSendTradeCancel, AccountID: sess.Session.ReceiverID, SessionID: sess.Session.SessionID, Cancel: &TradeCancelData{SessionID: sess.Session.SessionID, Reason: reason}},
		{Kind: EffectSendPostTradeAction, AccountID: sess.FarmerID, SessionID: sess.Session.SessionID, PostTradeAction: &PostTradeActionData{SessionID: sess.Session.SessionID, Action: "return_farm", Reason: reason}},
		{
			Kind: EffectRecordHistory, Server: sess.Session.Server, SessionID: sess.Session.SessionID,
			History: &model.TradeHistoryRecord{
				ID: h.nextID("hist"), Timestamp: h.now().UnixMilli(), Server: sess.Session.Server,
				Kind: sess.Session.Kind, ItemID: sess.Session.ItemID,
				GiverID: sess.Session.GiverID, GiverName: sess.Session.GiverName,
				ReceiverID: sess.Session.ReceiverID, ReceiverName: sess.Session.ReceiverName,
				Qty: 0, MeetMapID: sess.Session.MeetMapID, MeetZoneID: sess.Session.MeetZoneID,
				Status: status, Note: reason,
			},
		},
		{Kind: EffectLog, LogLevel: "WARN", AccountID: sess.FarmerID, Server: sess.Session.Server, Reason: fmt.Sprintf("Hủy phiên %s (%s): %s", sess.Session.SessionID, status, reason)},
	}

	if hs, ok := h.awakeHelpers[sess.HelperID]; ok && hs.Connected {
		if settings.BatchTradeQueue && h.hasQueuedForLocked(sess.Session.Server, sess.Session.Kind) {
			effects = append(effects, h.tryScheduleLocked(accounts, settings)...)
		} else {
			effects = append(effects, Effect{
				Kind:            EffectSendPostTradeAction,
				AccountID:       sess.HelperID,
				SessionID:       sess.Session.SessionID,
				PostTradeAction: &PostTradeActionData{SessionID: sess.Session.SessionID, Action: "sleep", Reason: "Phiên bị hủy — ngủ đông"},
			})
			h.markPendingSleepLocked(sess.HelperID, sess.Session.Server, helperRole, 12*time.Second, reason)
		}
	} else {
		effects = append(effects, Effect{
			Kind: EffectSleepHelper, AccountID: sess.HelperID, Server: sess.Session.Server,
			Reason: "Đóng tab helper sau khi hủy phiên: " + reason,
		})
	}
	return effects
}

func (h *Hub) releaseSessionLocked(sess *activeSession) {
	delete(h.sessions, sess.Session.SessionID)
	if h.farmerBusy[sess.FarmerID] == sess.Session.SessionID {
		delete(h.farmerBusy, sess.FarmerID)
	}
	if h.helperBusy[sess.HelperID] == sess.Session.SessionID {
		delete(h.helperBusy, sess.HelperID)
	}
}

func (h *Hub) markPendingSleepLocked(accountID, server, role string, wait time.Duration, reason string) {
	h.pendingSleep[accountID] = &sleepWait{
		AccountID: accountID,
		Server:    server,
		Role:      role,
		Deadline:  h.now().Add(wait),
		Reason:    reason,
	}
}

func (h *Hub) hasEligibleHelperLocked(server, kind string, accounts []model.Account, maxStack int) bool {
	_, hasAny, _ := h.pickHelperLocked(server, kind, accounts, maxStack)
	return hasAny
}
