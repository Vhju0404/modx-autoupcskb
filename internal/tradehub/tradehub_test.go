package tradehub

import (
	"testing"
	"time"

	"auto-up-cskb/internal/model"
	"auto-up-cskb/internal/socket"
)

func TestCalcCskbTradeQtyExactAndEdgeCases(t *testing.T) {
	// 1. Storage empty bag & box -> takes full 999, no PREP_HOME, needs POST_STORE.
	p1 := CalcCskbTradeQty(999, 0, 0, 15, 999)
	if p1.ReceiverCanTake != 999 || p1.TradeQty != 999 || p1.StorageFull || p1.NeedPrepHome || !p1.NeedPostStore {
		t.Fatalf("unexpected empty storage plan: %+v", p1)
	}

	// 2. Box full (999) + partial bag (320) -> receiverCanTake = 679, NEVER exceeds 999!
	p2 := CalcCskbTradeQty(999, 320, 999, 10, 999)
	if p2.ReceiverCanTake != 679 || p2.TradeQty != 679 || p2.StorageFull || p2.NeedPrepHome || p2.NeedPostStore {
		t.Fatalf("unexpected partial bag plan: %+v", p2)
	}

	// 3. Farmer has less than receiverCanTake (farmer=450, receiverCanTake=679) -> tradeQty=450.
	p3 := CalcCskbTradeQty(450, 320, 999, 10, 999)
	if p3.TradeQty != 450 {
		t.Fatalf("expected tradeQty=450, got %d", p3.TradeQty)
	}

	// 4. Storage bag=0 and bagFreeSlots=0 -> cannot open new slot, receiverCanTake=0.
	p4 := CalcCskbTradeQty(500, 0, 0, 0, 999)
	if p4.ReceiverCanTake != 0 || p4.TradeQty != 0 {
		t.Fatalf("expected 0 when no free slots, got %+v", p4)
	}

	// 5. Storage bag=999, box=0 -> NOT full, needs PREP_HOME to move 999 into box!
	p5 := CalcCskbTradeQty(999, 999, 0, 10, 999)
	if p5.StorageFull || !p5.NeedPrepHome || p5.PreAction != "store_cskb" || p5.ReceiverCanTake != 0 {
		t.Fatalf("expected PREP_HOME needed when bag=999 box=0, got %+v", p5)
	}
	if eff := EffectiveCskbCapacityAfterPrep(999, 0, 10, 999); eff != 999 {
		t.Fatalf("expected effective capacity 999 after PREP_HOME, got %d", eff)
	}

	// 6. Full 2 x 999 -> StorageFull = true!
	p6 := CalcCskbTradeQty(999, 999, 999, 10, 999)
	if !p6.StorageFull || p6.ReceiverCanTake != 0 || p6.TradeQty != 0 {
		t.Fatalf("expected StorageFull at 2x999, got %+v", p6)
	}
	if !IsStorageFull(999, 999, 999) || StorageRemainingCapacity(999, 999, 999) != 0 {
		t.Fatal("expected IsStorageFull true and remaining 0")
	}
}

func TestCalcMayDoAndDistributeEvenly(t *testing.T) {
	// CalcMayDoTradeQty clamps to min(quota, supplierAvail, maxStack - farmerBag).
	if q := CalcMayDoTradeQty(200, 500, 1, 999); q != 200 {
		t.Fatalf("expected 200, got %d", q)
	}
	if q := CalcMayDoTradeQty(200, 80, 1, 999); q != 80 {
		t.Fatalf("expected 80 (limited by supplier), got %d", q)
	}
	if q := CalcMayDoTradeQty(200, 500, 950, 999); q != 49 {
		t.Fatalf("expected 49 (clamped by maxStack-bag), got %d", q)
	}

	accounts := []model.Account{
		{ID: "f1", Role: model.RoleFarmer, Server: "sv1", Enabled: true},
		{ID: "f2", Role: model.RoleFarmer, Server: "sv1", Enabled: true},
		{ID: "f3", Role: model.RoleFarmer, Server: "sv1", Enabled: true},
		{ID: "f4", Role: model.RoleFarmer, Server: "sv2", Enabled: true},
		// Supplier #1 synced with 400 bag + 300 box = 700
		{ID: "s1", Role: model.RoleSupplier, Server: "sv1", Enabled: true, BagMaydo: 400, BoxMaydo: 300, LastInventorySync: 1000},
		// Supplier #2 unsynced with manual stock = 305
		{ID: "s2", Role: model.RoleSupplier, Server: "sv1", Enabled: true, ManualMaydoStock: 305},
		// Supplier on sv2 should not affect sv1
		{ID: "s3", Role: model.RoleSupplier, Server: "sv2", Enabled: true, ManualMaydoStock: 500},
	}

	// From synced + manual stock: 700 + 305 = 1005 / 3 = 335, rem 0.
	res := DistributeMayDoEvenly("sv1", 0, accounts, nil, 999)
	if res.TotalStock != 1005 || res.FarmerCount != 3 || res.PerFarmerQty != 335 || res.Remainder != 0 {
		t.Fatalf("unexpected auto distribute result: %+v", res)
	}
	if res.Quotas["f1"] != 335 || res.Quotas["f2"] != 335 || res.Quotas["f3"] != 335 {
		t.Fatalf("unexpected quotas map: %+v", res.Quotas)
	}

	// With manual override 5000 / 3 = 1666 -> clamped to maxStack=999!
	resCap := DistributeMayDoEvenly("sv1", 5000, accounts, nil, 999)
	if resCap.PerFarmerQty != 999 {
		t.Fatalf("expected clamped to 999, got %+v", resCap)
	}

	// Remainder test: 1000 / 3 = 333, remainder 1.
	resRem := DistributeMayDoEvenly("sv1", 1000, accounts, nil, 999)
	if resRem.PerFarmerQty != 333 || resRem.Remainder != 1 {
		t.Fatalf("expected 333 rem 1, got %+v", resRem)
	}

	// All servers mode.
	resAll := DistributeMayDoEvenly("all", 0, accounts, nil, 999)
	if len(resAll.PerServer) != 2 || resAll.Quotas["f4"] != 500 {
		t.Fatalf("unexpected all-server distribution: %+v", resAll)
	}
}

func TestStorageRotationAndZoneSyncAndPostStoreSleep(t *testing.T) {
	now := time.Unix(1700000000, 0)
	hub := NewHub(func() time.Time { return now })
	cfg := model.DefaultSettings()
	cfg.MeetMapID = 5
	cfg.MeetZoneID = -1
	cfg.BatchTradeQueue = true
	cfg.CombineCskbAndMaydoTrip = false

	accounts := []model.Account{
		{ID: "f1", Username: "up1", Role: model.RoleFarmer, Server: "sv1", Enabled: true, CharID: 101, CharName: "Up1", BagMaydo: 20},
		// Storage #1 appears non-full before wake, but when synced turns out to be 999/999 FULL!
		{ID: "st1", Username: "kho1", Role: model.RoleStorage, Server: "sv1", Enabled: true, CharID: 201, CharName: "Kho1"},
		// Storage #2 has room: box=999, bag=320 -> can take exact 679!
		{ID: "st2", Username: "kho2", Role: model.RoleStorage, Server: "sv1", Enabled: true, CharID: 202, CharName: "Kho2"},
	}

	// 1. Farmer requests deposit 999 CSKB -> wakes Storage #1.
	eff := hub.EnqueueRequest(accounts[0], socket.TradeRequestPayload{
		Kind: model.TradeKindDepositCSKB, CharID: 101, CharName: "Up1", BagCSKB: 999, BagMaydo: 20, BagFree: 10,
	}, accounts, cfg)
	if !hasEffect(eff, EffectWakeHelper, "st1") {
		t.Fatalf("expected WakeHelper for st1, got %+v", eff)
	}

	// 2. Storage #1 syncs and reveals 999+999 FULL -> Hub marks st1 full, sleeps st1, rotates immediately to st2!
	eff = hub.OnInventorySynced(accounts[1], socket.InventorySyncedPayload{
		CharID: 201, CharName: "Kho1", BagCSKB: 999, BoxCSKB: 999, BagFree: 5, BoxFree: 5,
	}, accounts, cfg)
	if !hasEffect(eff, EffectMarkStorageFull, "st1") {
		t.Fatalf("expected MarkStorageFull for st1, got %+v", eff)
	}
	if !hasEffect(eff, EffectWakeHelper, "st2") {
		t.Fatalf("expected automatic rotation WakeHelper for st2, got %+v", eff)
	}
	accounts[1].StorageFull = true

	// 3. Storage #2 syncs with box=999, bag=320 -> Hub dispatches exact qty=679, meet_zone_id=-1, farmer is_zone_picker=true!
	eff = hub.OnInventorySynced(accounts[2], socket.InventorySyncedPayload{
		CharID: 202, CharName: "Kho2", BagCSKB: 320, BoxCSKB: 999, BagFree: 8, BoxFree: 5,
	}, accounts, cfg)
	giverAssign := findAssign(eff, "f1")
	recvAssign := findAssign(eff, "st2")
	if giverAssign == nil || recvAssign == nil {
		t.Fatalf("expected both trade_assign effects, got %+v", eff)
	}
	if giverAssign.Qty != 679 || recvAssign.Qty != 679 {
		t.Fatalf("expected exact qty 679, got giver=%d recv=%d", giverAssign.Qty, recvAssign.Qty)
	}
	if !giverAssign.IsZonePicker || recvAssign.IsZonePicker {
		t.Fatalf("expected farmer as zone picker, got giver=%v recv=%v", giverAssign.IsZonePicker, recvAssign.IsZonePicker)
	}

	// 4. Farmer locks quiet zone K14 -> Hub broadcasts trade_zone_update K14 to Storage #2!
	eff = hub.OnMeetZoneLocked("f1", socket.MeetZoneLockedPayload{
		SessionID: giverAssign.SessionID, MeetMapID: 5, MeetZoneID: 14, ZonePlayers: 1, ZoneMax: 15,
	}, accounts, cfg)
	if z := findZoneUpdate(eff, "st2"); z == nil || z.MeetZoneID != 14 {
		t.Fatalf("expected zone_update K14 to st2, got %+v", eff)
	}

	// 5. Storage #2 reports K14 failed -> Hub clears zone to -1 and flips zone picker to st2!
	eff = hub.OnMeetZoneFailed("st2", socket.MeetZoneFailedPayload{
		SessionID: giverAssign.SessionID, MeetMapID: 5, MeetZoneID: 14, Reason: "zone_full",
	}, accounts, cfg)
	if z := findZoneUpdate(eff, "f1"); z == nil || z.MeetZoneID != -1 {
		t.Fatalf("expected zone reset -1 to f1, got %+v", eff)
	}
	if ra := findAssign(eff, "st2"); ra == nil || !ra.IsZonePicker {
		t.Fatalf("expected st2 to become zone picker after zone_failed, got %+v", eff)
	}

	// 6. Trade completes -> st2 is now 999 box + 999 bag (FULL!), so Hub marks st2 full & tells st2 to sleep, f1 returns to farm!
	eff = hub.OnTradeProgress("f1", socket.TradeProgressPayload{
		SessionID: giverAssign.SessionID, Stage: "completed", ActualQty: 679,
		GiverAfterBag: 320, ReceiverAfterBag: 999, ReceiverAfterBox: 999,
	}, accounts, cfg)
	if !hasEffect(eff, EffectMarkStorageFull, "st2") {
		t.Fatalf("expected st2 marked full after reaching 999+999, got %+v", eff)
	}
	if pta := findPostAction(eff, "st2"); pta == nil || pta.Action != "sleep" {
		t.Fatalf("expected st2 sleep after full, got %+v", eff)
	}
	if pta := findPostAction(eff, "f1"); pta == nil || pta.Action != "return_farm" {
		t.Fatalf("expected f1 return_farm, got %+v", eff)
	}

	// 7. Storage #2 reports ready_to_sleep -> Hub emits SleepHelper!
	eff = hub.OnInventorySynced(accounts[2], socket.InventorySyncedPayload{
		CharID: 202, CharName: "Kho2", BagCSKB: 999, BoxCSKB: 999, ReadyToSleep: true,
	}, accounts, cfg)
	if !hasEffect(eff, EffectSleepHelper, "st2") {
		t.Fatalf("expected SleepHelper for st2, got %+v", eff)
	}
}

func TestBatchingTwoFarmersAndCombinedCskbMaydoTripAndSupplierRotation(t *testing.T) {
	now := time.Unix(1700001000, 0)
	hub := NewHub(func() time.Time { return now })
	cfg := model.DefaultSettings()
	cfg.BatchTradeQueue = true
	cfg.CombineCskbAndMaydoTrip = true
	cfg.MaydoRefillTrigger = 1

	accounts := []model.Account{
		{ID: "f1", Username: "up1", Role: model.RoleFarmer, Server: "sv1", Enabled: true, MaydoQuota: 200},
		{ID: "f2", Username: "up2", Role: model.RoleFarmer, Server: "sv1", Enabled: true, MaydoQuota: 150},
		{ID: "st1", Username: "kho1", Role: model.RoleStorage, Server: "sv1", Enabled: true},
		{ID: "sp1", Username: "bom1", Role: model.RoleSupplier, Server: "sv1", Enabled: true},
		{ID: "sp2", Username: "bom2", Role: model.RoleSupplier, Server: "sv1", Enabled: true, ManualMaydoStock: 600},
	}

	// Both f1 (also low on MayDo!) and f2 queue deposit_cskb.
	hub.EnqueueRequest(accounts[0], socket.TradeRequestPayload{
		Kind: model.TradeKindDepositCSKB, NeedRefillMaydo: true, CharID: 11, CharName: "Up1", BagCSKB: 400, BagMaydo: 1, BagFree: 10,
	}, accounts, cfg)
	hub.EnqueueRequest(accounts[1], socket.TradeRequestPayload{
		Kind: model.TradeKindDepositCSKB, CharID: 12, CharName: "Up2", BagCSKB: 300, BagMaydo: 50, BagFree: 10,
	}, accounts, cfg)

	// Storage #1 wakes with box=999, bag=0 -> takes 400 from f1.
	eff := hub.OnInventorySynced(accounts[2], socket.InventorySyncedPayload{
		CharID: 21, CharName: "Kho1", BagCSKB: 0, BoxCSKB: 999, BagFree: 10,
	}, accounts, cfg)
	s1 := findAssign(eff, "f1")
	if s1 == nil || s1.Qty != 400 {
		t.Fatalf("expected f1 assign qty 400, got %+v", eff)
	}

	// f1 completes deposit_cskb (st1 now has bag=400, box=999 -> still has 599 room!).
	// Expected simultaneously:
	//  1. Batching: st1 gets stay_for_next AND immediately pairs with f2 for 300 CSKB (NO wake/restart)!
	//  2. Combined Trip: f1 gets stay_for_next AND immediately queues refill_maydo, waking sp1!
	eff = hub.OnTradeProgress("f1", socket.TradeProgressPayload{
		SessionID: s1.SessionID, Stage: "completed", ActualQty: 400,
		GiverAfterBag: 0, ReceiverAfterBag: 400, ReceiverAfterBox: 999,
	}, accounts, cfg)

	if pta := findPostAction(eff, "st1"); pta == nil || pta.Action != "stay_for_next" {
		t.Fatalf("expected st1 stay_for_next for batching f2, got %+v", eff)
	}
	if a2 := findAssign(eff, "f2"); a2 == nil || a2.Qty != 300 {
		t.Fatalf("expected immediate batched assign for f2 qty=300, got %+v", eff)
	}
	if pta := findPostAction(eff, "f1"); pta == nil || pta.Action != "stay_for_next" {
		t.Fatalf("expected f1 stay_for_next for combined MayDo trip, got %+v", eff)
	}
	if !hasEffect(eff, EffectWakeHelper, "sp1") {
		t.Fatalf("expected sp1 woken for f1 combined MayDo trip, got %+v", eff)
	}

	// sp1 syncs with 0 MayDo -> marks sp1 empty & rotates to sp2!
	eff = hub.OnInventorySynced(accounts[3], socket.InventorySyncedPayload{
		CharID: 31, CharName: "Bom1", BagMaydo: 0, BoxMaydo: 0, BagFree: 10,
	}, accounts, cfg)
	if !hasEffect(eff, EffectMarkSupplierEmpty, "sp1") || !hasEffect(eff, EffectWakeHelper, "sp2") {
		t.Fatalf("expected supplier rotation sp1 -> sp2, got %+v", eff)
	}
	accounts[3].SupplierEmpty = true

	// sp2 syncs with bag=50, box=550 -> needs pre_action="withdraw_maydo" to supply f1's quota=200!
	eff = hub.OnInventorySynced(accounts[4], socket.InventorySyncedPayload{
		CharID: 32, CharName: "Bom2", BagMaydo: 50, BoxMaydo: 550, BagFree: 10,
	}, accounts, cfg)
	sp2Assign := findAssign(eff, "sp2")
	if sp2Assign == nil || sp2Assign.Qty != 200 || sp2Assign.PreAction != "withdraw_maydo" {
		t.Fatalf("expected sp2 assign qty=200 pre_action=withdraw_maydo, got %+v", sp2Assign)
	}
}

func TestWatchdogTimeoutAndDisconnectRecovery(t *testing.T) {
	now := time.Unix(1700002000, 0)
	hub := NewHub(func() time.Time { return now })
	cfg := model.DefaultSettings()
	cfg.TradeTimeoutSec = 100

	accounts := []model.Account{
		{ID: "f1", Username: "up1", Role: model.RoleFarmer, Server: "sv1", Enabled: true},
		{ID: "st1", Username: "kho1", Role: model.RoleStorage, Server: "sv1", Enabled: true},
	}

	hub.EnqueueRequest(accounts[0], socket.TradeRequestPayload{
		Kind: model.TradeKindDepositCSKB, CharID: 1, CharName: "Up1", BagCSKB: 999, BagMaydo: 10, BagFree: 5,
	}, accounts, cfg)

	// Advance past 100s timeout -> Tick cancels stuck session, alerts Telegram, frees locks!
	now = now.Add(101 * time.Second)
	eff := hub.Tick(accounts, cfg)
	if !hasEffect(eff, EffectSendTradeCancel, "f1") || !hasEffect(eff, EffectAlertTelegram, "") {
		t.Fatalf("expected trade_cancel and telegram alert on timeout, got %+v", eff)
	}
	if snap := hub.Snapshot(); len(snap.ActiveSessions) != 0 {
		t.Fatalf("expected 0 active sessions after timeout, got %d", len(snap.ActiveSessions))
	}

	// Disconnect recovery mid-session.
	hub.EnqueueRequest(accounts[0], socket.TradeRequestPayload{
		Kind: model.TradeKindDepositCSKB, CharID: 1, CharName: "Up1", BagCSKB: 500, BagMaydo: 10, BagFree: 5,
	}, accounts, cfg)
	hub.OnInventorySynced(accounts[1], socket.InventorySyncedPayload{
		CharID: 2, CharName: "Kho1", BagCSKB: 0, BoxCSKB: 0, BagFree: 10,
	}, accounts, cfg)

	eff = hub.OnDisconnect("st1", accounts, cfg)
	if !hasEffect(eff, EffectSendTradeCancel, "f1") {
		t.Fatalf("expected trade_cancel sent to f1 when st1 disconnects, got %+v", eff)
	}
	if pta := findPostAction(eff, "f1"); pta == nil || pta.Action != "return_farm" {
		t.Fatalf("expected f1 return_farm after st1 disconnect, got %+v", eff)
	}
	if snap := hub.Snapshot(); len(snap.ActiveSessions) != 0 {
		t.Fatalf("expected lock released after disconnect, got %d sessions", len(snap.ActiveSessions))
	}
}

func TestReceiverFirstCompletedPreservesOppositeSideInventory(t *testing.T) {
	now := time.Unix(1700003000, 0)
	hub := NewHub(func() time.Time { return now })
	cfg := model.DefaultSettings()
	cfg.DepositCleanRemainder = true
	cfg.BatchTradeQueue = true
	cfg.CombineCskbAndMaydoTrip = false

	accounts := []model.Account{
		{ID: "f1", Username: "up1", Role: model.RoleFarmer, Server: "sv1", Enabled: true, MaydoQuota: 200},
		{ID: "f2", Username: "up2", Role: model.RoleFarmer, Server: "sv1", Enabled: true, MaydoQuota: 200},
		{ID: "st1", Username: "kho1", Role: model.RoleStorage, Server: "sv1", Enabled: true},
		{ID: "st2", Username: "kho2", Role: model.RoleStorage, Server: "sv1", Enabled: true},
		{ID: "sp1", Username: "bom1", Role: model.RoleSupplier, Server: "sv1", Enabled: true},
	}

	// 1. deposit_cskb: Receiver (st1) reports completed FIRST with giver_after_bag=0.
	// Farmer had 999, st1 took 679 (box=999, bag=320->999) -> Farmer still has 320 remainder!
	hub.EnqueueRequest(accounts[0], socket.TradeRequestPayload{
		Kind: model.TradeKindDepositCSKB, CharID: 10, CharName: "Up1", BagCSKB: 999, BagMaydo: 20, BagFree: 10,
	}, accounts, cfg)
	eff := hub.OnInventorySynced(accounts[2], socket.InventorySyncedPayload{
		CharID: 20, CharName: "Kho1", BagCSKB: 320, BoxCSKB: 999, BagFree: 10,
	}, accounts, cfg)
	assign := findAssign(eff, "st1")
	if assign == nil || assign.Qty != 679 {
		t.Fatalf("expected st1 assign qty=679, got %+v", assign)
	}

	eff = hub.OnTradeProgress("st1", socket.TradeProgressPayload{
		SessionID: assign.SessionID, Stage: "completed", ActualQty: 679,
		GiverAfterBag: 0, ReceiverAfterBag: 999, ReceiverAfterBox: 999,
	}, accounts, cfg)
	if !hasEffect(eff, EffectMarkStorageFull, "st1") {
		t.Fatalf("expected st1 marked full, got %+v", eff)
	}
	// DepositCleanRemainder must see computed farmer remainder 320 -> keep f1 at meet map and wake st2!
	if pta := findPostAction(eff, "f1"); pta == nil || pta.Action != "stay_for_next" {
		t.Fatalf("expected f1 stay_for_next for 320 remainder, got %+v", eff)
	}
	if !hasEffect(eff, EffectWakeHelper, "st2") {
		t.Fatalf("expected st2 woken for f1 320 CSKB remainder, got %+v", eff)
	}
	for _, e := range eff {
		if e.Kind == EffectUpdateInventory && e.AccountID == "f1" && e.InvDelta.BagCSKB != 320 {
			t.Fatalf("expected f1 computed BagCSKB=320, got %d", e.InvDelta.BagCSKB)
		}
	}

	// Cancel st2 session so f1 is free for refill_maydo test.
	hub.Cancel("", "f1", false, "reset", accounts, cfg)

	// 2. refill_maydo: Receiver (f1) reports completed FIRST with giver_after_bag=0.
	// Supplier (sp1) had bag=500, box=300 (800 total) and gave 200 -> still has 600, MUST NOT be marked empty!
	hub.EnqueueRequest(accounts[0], socket.TradeRequestPayload{
		Kind: model.TradeKindRefillMayDo, CharID: 10, CharName: "Up1", BagCSKB: 0, BagMaydo: 1, BagFree: 10,
	}, accounts, cfg)
	hub.EnqueueRequest(accounts[1], socket.TradeRequestPayload{
		Kind: model.TradeKindRefillMayDo, CharID: 11, CharName: "Up2", BagCSKB: 0, BagMaydo: 1, BagFree: 10,
	}, accounts, cfg)
	eff = hub.OnInventorySynced(accounts[4], socket.InventorySyncedPayload{
		CharID: 30, CharName: "Bom1", BagMaydo: 500, BoxMaydo: 300, BagFree: 10,
	}, accounts, cfg)
	f1Refill := findAssign(eff, "f1")
	if f1Refill == nil || f1Refill.Qty != 200 {
		t.Fatalf("expected f1 refill qty=200, got %+v", f1Refill)
	}

	eff = hub.OnTradeProgress("f1", socket.TradeProgressPayload{
		SessionID: f1Refill.SessionID, Stage: "completed", ActualQty: 200,
		GiverAfterBag: 0, ReceiverAfterBag: 201, ReceiverAfterBox: 0,
	}, accounts, cfg)
	if hasEffect(eff, EffectMarkSupplierEmpty, "sp1") {
		t.Fatalf("sp1 must NOT be marked empty when Receiver reported completed first: %+v", eff)
	}
	if pta := findPostAction(eff, "sp1"); pta == nil || pta.Action != "stay_for_next" {
		t.Fatalf("expected sp1 stay_for_next to batch f2, got %+v", eff)
	}
	if a2 := findAssign(eff, "f2"); a2 == nil || a2.Qty != 200 {
		t.Fatalf("expected immediate batched refill assign for f2 qty=200, got %+v", eff)
	}
	for _, e := range eff {
		if e.Kind == EffectUpdateInventory && e.AccountID == "sp1" {
			if e.InvDelta.BagMaydo != 300 || e.InvDelta.BoxMaydo != 300 {
				t.Fatalf("expected sp1 computed remaining bag=300 box=300, got %+v", e.InvDelta)
			}
		}
	}
}

func hasEffect(list []Effect, kind EffectKind, accountID string) bool {
	for _, e := range list {
		if e.Kind == kind && (accountID == "" || e.AccountID == accountID) {
			return true
		}
	}
	return false
}

func findAssign(list []Effect, accountID string) *TradeAssignData {
	for _, e := range list {
		if e.Kind == EffectSendTradeAssign && e.AccountID == accountID {
			return e.Assign
		}
	}
	return nil
}

func findZoneUpdate(list []Effect, accountID string) *TradeZoneUpdateData {
	for _, e := range list {
		if e.Kind == EffectSendZoneUpdate && e.AccountID == accountID {
			return e.ZoneUpdate
		}
	}
	return nil
}

func findPostAction(list []Effect, accountID string) *PostTradeActionData {
	for _, e := range list {
		if e.Kind == EffectSendPostTradeAction && e.AccountID == accountID {
			return e.PostTradeAction
		}
	}
	return nil
}
