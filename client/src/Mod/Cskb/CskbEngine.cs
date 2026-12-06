using System;
using System.Collections.Generic;
using System.Text.Json;
using Mod.Core;
using ModKit;

namespace Mod.Cskb
{
    public enum HelperPostMode { IdleAwake, WaitNextTrade, PostStore, SleepOff }

    /// <summary>
    /// Bộ điều phối 3 vai trò Auto Up CSKB (farmer | storage | supplier) + Farm Tương Lai + Mua TĐLT Santa.
    /// </summary>
    public sealed class CskbEngine
    {
        private readonly CskbBridge _bridge;
        public readonly CskbTradeEngine Trade;
        public CskbRuntimeConfig Config = new CskbRuntimeConfig();

        public string FsmState = "INIT_SYNC";
        public string StatusText = "Khởi động Auto Up CSKB";

        private bool _syncedAfterLogin;
        private bool _hadTradeLastTick;
        private HelperPostMode _helperMode = HelperPostMode.IdleAwake;
        private long _helperModeAt, _farmerWaitAt, _deadAt, _beanAt, _maydoAt, _tdltAt, _pickAt, _atkAt, _moveAt, _tradeReqAt, _chestAt, _zoneSwAt, _nudgeAt, _santaAt;
        private bool _farmerWaitingNext, _sleepSynced, _waitingQuietZone;
        private int _nudgeDir = 1;
        private readonly MyVector _emptyVec = new MyVector();
        private readonly MyVector _targetVec = new MyVector();

        public CskbEngine(CskbBridge bridge)
        {
            _bridge = bridge;
            Trade = new CskbTradeEngine(bridge);
        }

        public void HandleCommand(string cmd, JsonElement data)
        {
            long now = Environment.TickCount64;
            switch (cmd)
            {
                case "config_sync":
                case "profile_update":
                    Config.ApplyJson(data);
                    ModConfig.GameSpeed = Config.GameSpeed;
                    ModConfig.TargetFps = Config.FpsLimit;
                    if (Config.BlackScreen) EcoRender.Apply(EcoMode.Blackout);
                    _bridge.MaybeSendTelemetry(this, now, true);
                    break;
                case "trade_assign":
                    _helperMode = HelperPostMode.IdleAwake;
                    _sleepSynced = false;
                    _farmerWaitingNext = false;
                    var a = TradeAssignment.FromJson(data, Config);
                    if (a != null) { Trade.Assign(a); _bridge.MaybeSendTelemetry(this, now, true); }
                    break;
                case "trade_zone_update":
                    Trade.OnZoneUpdate(data);
                    break;
                case "trade_cancel":
                    Trade.OnCancelCommand(CskbRuntimeConfig.Str(data, "session_id", ""), CskbRuntimeConfig.Str(data, "reason", ""));
                    _farmerWaitingNext = false;
                    break;
                case "post_trade_action":
                    HandlePostTradeAction(data, now);
                    break;
                case "session_sync":
                    break;
                case "cmd":
                    HandleHotCmd(data, now);
                    break;
                case "sync_inventory":
                    _bridge.SendInventorySynced(false, "manual_sync", Config);
                    break;
                case "pause":
                    ModHost.SetPaused(true);
                    break;
                case "resume":
                    ModHost.SetPaused(false);
                    break;
                case "switch_zone":
                case "switch_farm_zone":
                    HandleSwitchFarmZone(data);
                    break;
                case "captcha_answer":
                    ModHost.SubmitCaptchaAnswer(CskbRuntimeConfig.Str(data, "answer", ""));
                    break;
                case "exit":
                    Environment.Exit(0);
                    break;
            }
        }

        private void HandleHotCmd(JsonElement data, long now)
        {
            string action = CskbRuntimeConfig.Str(data, "action", "").Trim().ToLowerInvariant();
            switch (action)
            {
                case "pause": ModHost.SetPaused(true); break;
                case "resume": ModHost.SetPaused(false); break;
                case "sync_inventory": _bridge.SendInventorySynced(false, "manual_sync", Config); break;
                case "toggle_black_screen":
                    Config.BlackScreen = !Config.BlackScreen;
                    EcoRender.Apply(Config.BlackScreen ? EcoMode.Blackout : EcoMode.Full);
                    _bridge.MaybeSendTelemetry(this, now, true);
                    break;
                case "set_privacy":
                    EcoRender.MaskCredentials = CskbRuntimeConfig.Bool(data, "enabled", EcoRender.MaskCredentials);
                    break;
                case "switch_zone":
                case "switch_farm_zone":
                    HandleSwitchFarmZone(data);
                    break;
            }
        }

        private void HandleSwitchFarmZone(JsonElement data)
        {
            if (data.ValueKind == JsonValueKind.Object && data.TryGetProperty("avoid_zones", out var az) && az.ValueKind == JsonValueKind.Array)
            {
                Config.AvoidFarmZones.Clear();
                foreach (var it in az.EnumerateArray())
                    if (it.TryGetInt32(out int av) && av >= 0) Config.AvoidFarmZones.Add(av);
            }
            int z = CskbRuntimeConfig.Int(data, "zone_id", -1);
            if (z >= 0) Service.gI().requestChangeZone(z, -1);
            else { _waitingQuietZone = true; Service.gI().openUIZone(); }
        }

        private void HandlePostTradeAction(JsonElement data, long now)
        {
            string act = CskbRuntimeConfig.Str(data, "action", "").Trim().ToLowerInvariant();
            if (act == "store_and_sleep")
            {
                _helperMode = HelperPostMode.PostStore;
                _helperModeAt = now;
                _sleepSynced = false;
                SetState("POST_STORE", "Về nhà cất CSKB rồi ngủ đông");
            }
            else if (act == "sleep" || act == "sleep_now")
            {
                _helperMode = HelperPostMode.SleepOff;
                _helperModeAt = now;
                _sleepSynced = false;
                SetState("SLEEP_OFF", "Chuẩn bị ngủ đông");
            }
            else if (act == "stay_for_next" || act == "wait_next_trade")
            {
                _helperMode = HelperPostMode.WaitNextTrade;
                _helperModeAt = now;
                _farmerWaitingNext = true;
                _farmerWaitAt = now;
                SetState("TRADE_WAIT", "Chờ phiên giao dịch kế tiếp");
            }
            else if (act == "return_farm")
            {
                _farmerWaitingNext = false;
                _helperMode = HelperPostMode.IdleAwake;
                SetState("FARM_NAV", "Quay về Tương Lai farm tiếp");
            }
        }

        public void OnZoneListReceived()
        {
            if (Trade.IsActive) { Trade.OnZoneListReceived(); return; }
            if (!_waitingQuietZone) return;
            _waitingQuietZone = false;
            var scr = GameScr.gI();
            if (scr?.zones == null || scr.numPlayer == null) return;
            int len = System.Math.Min(scr.zones.Length, scr.numPlayer.Length);
            int best = -1, minPl = int.MaxValue;
            for (int i = 2; i < len; i++)
            {
                if (i == TileMap.zoneID || Config.AvoidFarmZones.Contains(i)) continue;
                int np = scr.numPlayer[i];
                int mp = (scr.maxPlayer != null && i < scr.maxPlayer.Length) ? scr.maxPlayer[i] : 15;
                if (mp > 0 && np >= mp) continue;
                if (np == 0) { best = i; break; }
                if (np < minPl) { minPl = np; best = i; }
            }
            if (best >= 0) Service.gI().requestChangeZone(best, -1);
        }

        public void Tick(long now)
        {
            if (!GameOps.InGame) { SetState("INIT_SYNC", "Đang vào game..."); return; }
            if (!_syncedAfterLogin && _bridge.IsConnected)
            {
                _syncedAfterLogin = true;
                _bridge.SendInventorySynced(false, "login_init", Config);
                _bridge.MaybeSendTelemetry(this, now, true);
            }
            if (ModConfig.Paused) { SetState("PAUSED", "Đã tạm dừng"); return; }

            if (Trade.IsActive)
            {
                _hadTradeLastTick = true;
                Trade.Tick(now, Config);
                string fsm = Trade.SubState == TradeSubState.PrepHome ? "PREP_HOME"
                    : (Trade.SubState == TradeSubState.NavMeetMap || Trade.SubState == TradeSubState.FindOrJoinZone) ? "MEET_NAV" : "TRADE_EXEC";
                SetState(fsm, Trade.StatusText);
                return;
            }
            if (_hadTradeLastTick)
            {
                _hadTradeLastTick = false;
                if (Config.Role == "farmer") { _farmerWaitingNext = true; _farmerWaitAt = now; }
                _bridge.MaybeSendTelemetry(this, now, true);
            }

            if (Config.Role == "storage") TickStorage(now);
            else if (Config.Role == "supplier") TickSupplier(now);
            else TickFarmer(now);
        }

        private void TickStorage(long now)
        {
            if (_helperMode == HelperPostMode.PostStore)
            {
                int home = 21 + System.Math.Clamp(GameOps.Me?.cgender ?? 0, 0, 2);
                if (now - _helperModeAt > 50000L) { EnterSleep(now, "post_store_timeout"); return; }
                if (TileMap.mapID != home)
                {
                    if (!MapRouter.Instance.IsBusy) MapRouter.Instance.GoTo(home);
                    SetState("POST_STORE", "Về nhà cất CSKB");
                    return;
                }
                if (now - _chestAt >= 650L)
                {
                    _chestAt = now;
                    int slot = FindFirstSlot(GameOps.Me?.arrItemBag, CskbRuntimeConfig.ItemCskb);
                    int boxCskb = CountItem(GameOps.Me?.arrItemBox, CskbRuntimeConfig.ItemCskb);
                    if (slot >= 0 && boxCskb < Config.MaxStack) { Service.gI().getItem(1, (sbyte)slot); SetState("POST_STORE", "Cất CSKB vào rương..."); return; }
                    EnterSleep(now, "post_store_done");
                }
                return;
            }
            if (_helperMode == HelperPostMode.SleepOff) { TickSleepOff(now); return; }
            if (_helperMode == HelperPostMode.WaitNextTrade) { SetState("TRADE_WAIT", "Chờ đơn gom hàng kế tiếp..."); return; }
            SetState("INIT_SYNC", "Acc Chứa sẵn sàng — chờ lệnh QLTK");
        }

        private void TickSupplier(long now)
        {
            if (_helperMode == HelperPostMode.SleepOff || _helperMode == HelperPostMode.PostStore) { TickSleepOff(now); return; }
            if (_helperMode == HelperPostMode.WaitNextTrade) { SetState("TRADE_WAIT", "Chờ đơn bơm Máy Dò kế tiếp..."); return; }
            SetState("INIT_SYNC", "Acc Bơm sẵn sàng — chờ lệnh QLTK");
        }

        private void EnterSleep(long now, string reason)
        {
            _helperMode = HelperPostMode.SleepOff;
            _helperModeAt = now;
            _sleepSynced = true;
            _bridge.SendInventorySynced(true, reason, Config);
            SetState("SLEEP_OFF", "Đã đồng bộ kho — chuẩn bị ngủ đông");
        }

        private void TickSleepOff(long now)
        {
            if (!_sleepSynced) { _sleepSynced = true; _bridge.SendInventorySynced(true, "sleep_ready", Config); }
            SetState("SLEEP_OFF", "Ngủ đông chờ gọi");
            if (now - _helperModeAt >= 3500L) Environment.Exit(0);
        }

        private void TickFarmer(long now)
        {
            Char me = GameOps.Me;
            if (_farmerWaitingNext)
            {
                if (now - _farmerWaitAt < 4500L) { SetState("TRADE_WAIT", "Chờ chỉ đạo sau GD..."); return; }
                _farmerWaitingNext = false;
            }
            if (GameOps.IsDead)
            {
                SetState("DEAD", "Chết — về nhà hồi phục");
                if (now - _deadAt >= 1500L) { _deadAt = now; Service.gI().returnTownFromDead(); }
                return;
            }
            if ((GameOps.HpPercent <= Config.EatBeanHpPct || GameOps.MpPercent <= Config.EatBeanMpPct) && now - _beanAt >= 1500L && GameOps.CanUseBeanNow())
            {
                _beanAt = now;
                GameOps.UseBean();
            }

            int bagCskb = CountItem(me.arrItemBag, CskbRuntimeConfig.ItemCskb);
            int bagMd = CountItem(me.arrItemBag, CskbRuntimeConfig.ItemMayDo);
            bool needDeposit = Config.CskbDepositTrigger > 0 && bagCskb >= Config.CskbDepositTrigger;
            bool needRefill = bagMd <= Config.MaydoRefillTrigger;
            if ((needDeposit || needRefill) && now - _tradeReqAt >= 15000L)
            {
                _tradeReqAt = now;
                _bridge.SendTradeRequest(needDeposit ? "deposit_cskb" : "refill_maydo", needDeposit, needRefill, me.charID, me.cName, bagCskb, bagMd, CountFreeSlots(me.arrItemBag));
            }
            if (bagCskb >= Config.MaxStack)
            {
                SetState("TRADE_WAIT", $"Đầy {bagCskb}/{Config.MaxStack} CSKB — chờ Acc Chứa");
                return;
            }

            if (Config.AutoBuyTdlt && !HasBuffIcon(CskbRuntimeConfig.IconTdltBuff) && !HasTdltInBag(me) && me.luong >= 10)
            {
                TickSantaBuyTdlt(me, now);
                return;
            }

            int targetMap = Config.EffectiveFarmMapId();
            if (TileMap.mapID != targetMap)
            {
                if (!MapRouter.Instance.IsBusy) MapRouter.Instance.GoTo(targetMap);
                SetState("FARM_NAV", "Bay tới Tương Lai M" + targetMap);
                return;
            }
            int wantZone = Config.EffectiveFarmZoneId();
            if (wantZone >= 0 && TileMap.zoneID != wantZone && now - _zoneSwAt >= 3500L)
            {
                _zoneSwAt = now;
                Service.gI().requestChangeZone(wantZone, -1);
                SetState("FARM_NAV", "Vào khu K" + wantZone);
                return;
            }
            if (CskbRuntimeConfig.IsFutureMap(TileMap.mapID))
            {
                bool hasBuff = HasBuffIcon(CskbRuntimeConfig.IconMayDoBuff);
                if (!hasBuff && bagMd > 0 && now - _maydoAt >= 3200L)
                {
                    _maydoAt = now;
                    int slot = FindFirstSlot(me.arrItemBag, CskbRuntimeConfig.ItemMayDo);
                    if (slot >= 0) Service.gI().useItem(0, 1, (sbyte)slot, -1);
                }
                if (Config.PauseWhenNoMaydo && bagMd <= 0 && !hasBuff)
                {
                    SetState("TRADE_WAIT", "Hết Máy Dò & hết buff — chờ Acc Bơm");
                    return;
                }
            }
            if ((Config.UseTdltIfHave || Config.AutoBuyTdlt) && !HasBuffIcon(CskbRuntimeConfig.IconTdltBuff) && HasTdltInBag(me) && now - _tdltAt >= 5000L)
            {
                _tdltAt = now;
                int slot = FindTdltSlot(me.arrItemBag);
                if (slot >= 0) Service.gI().useItem(0, 1, (sbyte)slot, -1);
            }

            if (TryPickCskb(me, now)) { SetState("FARM_GRIND", "Nhặt CSKB (380) · K" + TileMap.zoneID); return; }

            Mob target = FindMob(me, Config.SkipSuperMob);
            if (target != null)
            {
                AttackMob(me, target, now);
                SetState("FARM_GRIND", $"Farm Tương Lai M{TileMap.mapID} K{TileMap.zoneID} · CSKB {bagCskb}");
            }
            else
            {
                if (Config.AntiAfkMode == "nudge" && now - _nudgeAt >= 10000L)
                {
                    _nudgeAt = now;
                    _nudgeDir = -_nudgeDir;
                    GameOps.MoveTo(me.cx + _nudgeDir * 24, me.cy, true);
                }
                SetState("FARM_GRIND", "Chờ quái M" + TileMap.mapID + " K" + TileMap.zoneID);
            }
        }

        private void TickSantaBuyTdlt(Char me, long now)
        {
            if (TileMap.mapID != CskbRuntimeConfig.MapDaoKame)
            {
                if (!MapRouter.Instance.IsBusy) MapRouter.Instance.GoTo(CskbRuntimeConfig.MapDaoKame);
                SetState("BUY_TDLT", "Qua Đảo Kame mua TĐLT");
                return;
            }
            Npc santa = GameOps.FindNpc(CskbRuntimeConfig.NpcSanta);
            if (santa != null && (System.Math.Abs(me.cx - santa.cx) > 40 || System.Math.Abs(me.cy - santa.cy) > 55))
            {
                if (now - _moveAt >= 600L) { _moveAt = now; GameOps.MoveTo(santa.cx, santa.cy, true); }
                SetState("BUY_TDLT", "Lại gần Santa");
                return;
            }
            if (now - _santaAt >= 1400L)
            {
                _santaAt = now;
                if (GameCanvas.panel?.isShow == true) Service.gI().buyItem(3, Config.TdltItemId, 0);
                else if (GameCanvas.menu?.showMenu == true) Service.gI().confirmMenu(CskbRuntimeConfig.NpcSanta, 0);
                else Service.gI().openMenu(CskbRuntimeConfig.NpcSanta);
            }
            SetState("BUY_TDLT", "Mua TĐLT tại Santa");
        }

        private bool TryPickCskb(Char me, long now)
        {
            if (GameScr.vItemMap == null) return false;
            ItemMap best = null;
            int bestD = int.MaxValue;
            for (int i = 0; i < GameScr.vItemMap.size(); i++)
            {
                if (GameScr.vItemMap.elementAt(i) is ItemMap it && it.template?.id == CskbRuntimeConfig.ItemCskb && (it.playerId == -1 || it.playerId == me.charID))
                {
                    int d = System.Math.Abs(me.cx - it.xEnd) + System.Math.Abs(me.cy - it.yEnd);
                    if (d < bestD) { bestD = d; best = it; }
                }
            }
            if (best == null) return false;
            if (System.Math.Abs(me.cx - best.xEnd) > 55 || System.Math.Abs(me.cy - best.yEnd) > 55)
            {
                if (now - _moveAt >= 350L) { _moveAt = now; GameOps.MoveTo(best.xEnd, best.yEnd, true); }
                return true;
            }
            if (now - _pickAt >= 280L) { _pickAt = now; Service.gI().pickItem(best.itemMapID); }
            return true;
        }

        private void AttackMob(Char me, Mob m, long now)
        {
            if (System.Math.Abs(me.cx - m.x) > 75 || System.Math.Abs(me.cy - m.y) > 75)
            {
                if (now - _moveAt >= 400L) { _moveAt = now; GameOps.MoveTo(m.x, m.y, true); }
                return;
            }
            if (now - _atkAt < 350L) return;
            _atkAt = now;
            me.cdir = m.x >= me.cx ? 1 : -1;
            me.mobFocus = m;
            _targetVec.removeAllElements();
            _targetVec.addElement(m);
            _emptyVec.removeAllElements();
            Service.gI().sendPlayerAttack(_targetVec, _emptyVec, 1);
        }

        private static Mob FindMob(Char me, bool skipSuper)
        {
            if (GameScr.vMob == null) return null;
            Mob best = null;
            int bestD = int.MaxValue;
            for (int i = 0; i < GameScr.vMob.size(); i++)
            {
                if (GameScr.vMob.elementAt(i) is Mob m && m.hp > 0 && m.status != 0 && m.status != 1 && !m.isMobMe)
                {
                    if (skipSuper && m.levelBoss > 0) continue;
                    int d = System.Math.Abs(me.cx - m.x) + System.Math.Abs(me.cy - m.y);
                    if (d < bestD) { bestD = d; best = m; }
                }
            }
            return best;
        }

        public static int CountItem(Item[] arr, int tplId)
        {
            if (arr == null) return 0;
            int sum = 0;
            for (int i = 0; i < arr.Length; i++)
                if (arr[i]?.template != null && arr[i].template.id == tplId) sum += System.Math.Max(1, arr[i].quantity);
            return sum;
        }

        public static int CountFreeSlots(Item[] arr)
        {
            if (arr == null) return 0;
            int f = 0;
            for (int i = 0; i < arr.Length; i++) if (arr[i] == null) f++;
            return f;
        }

        public static int FindFirstSlot(Item[] arr, int tplId)
        {
            if (arr == null) return -1;
            for (int i = 0; i < arr.Length; i++)
                if (arr[i]?.template != null && arr[i].template.id == tplId) return i;
            return -1;
        }

        public static void FindItemSlots(Item[] arr, int tplId, List<int> outSlots)
        {
            outSlots.Clear();
            if (arr == null) return;
            for (int i = 0; i < arr.Length; i++)
                if (arr[i]?.template != null && arr[i].template.id == tplId) outSlots.Add(i);
        }

        public static bool HasBuffIcon(short iconId)
        {
            MyVector v = Char.vItemTime;
            if (v == null) return false;
            for (int i = 0; i < v.size(); i++)
                if (v.elementAt(i) is ItemTime it && it.idIcon == iconId && it.second > 0) return true;
            return false;
        }

        private static bool HasTdltInBag(Char me) => FindTdltSlot(me?.arrItemBag) >= 0;

        private static int FindTdltSlot(Item[] bag)
        {
            if (bag == null) return -1;
            for (int i = 0; i < bag.Length; i++)
            {
                int id = bag[i]?.template?.id ?? -1;
                if (id == CskbRuntimeConfig.ItemTdlt || id == CskbRuntimeConfig.ItemTdltAlt1 || id == CskbRuntimeConfig.ItemTdltAlt2) return i;
            }
            return -1;
        }

        private void SetState(string fsm, string status)
        {
            FsmState = fsm;
            StatusText = status;
            ModHost.HudStatus = status;
        }
    }
}
