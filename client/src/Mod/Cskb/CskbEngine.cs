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
        private readonly CskbShopController _shop = new CskbShopController();
        private readonly CskbBossRadar _bossRadar = new CskbBossRadar();
        private readonly CskbComboRunner _combo = new CskbComboRunner();
        public CskbRuntimeConfig Config = new CskbRuntimeConfig();

        public string FsmState = "INIT_SYNC";
        public string StatusText = "Khởi động Auto Up CSKB";

        private bool _syncedAfterLogin;
        private bool _hadTradeLastTick;
        private HelperPostMode _helperMode = HelperPostMode.IdleAwake;
        private long _helperModeAt, _farmerWaitAt, _deadAt, _beanAt, _grapeAt, _maydoAt, _tdltAt, _atkAt, _lastSkillSwitchAt, _moveAt, _tradeReqAt, _chestAt, _zoneSwAt, _nudgeAt, _transportRetryAt, _noMobSince, _bossEvacAt;
        private bool _farmerWaitingNext, _sleepSynced, _waitingQuietZone, _wasDeadLastTick, _captchaRetryRequested;
        private int _nudgeDir = 1;
        private int _lockedMobId = -1;
        private int _lastMovedMobId = -1;
        private int _mobTrackId = -1;
        private long _mobTrackHp;
        private int _mobStaleHits;
        private int _lastSelectedSkillId = -1;
        private int _lastMapForReset = -1;
        private int _lastAliveFarmMap = -1;
        private int _lastAliveFarmZone = -1;
        private readonly Dictionary<int, long> _mobIgnoreUntil = new Dictionary<int, long>(8);
        private readonly Dictionary<int, long> _itemPickAt = new Dictionary<int, long>(16);
        private readonly Dictionary<int, int> _itemPickTries = new Dictionary<int, int>(16);
        private readonly List<(int x, int y)> _clusterScratch = new List<(int, int)>(16);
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
                    {
                        bool prevCharm = Config.AutoBuyCharm;
                        bool prevTdlt = Config.AutoBuyTdlt;
                        int prevW = Config.WindowWidth, prevH = Config.WindowHeight;
                        string prevEco = Config.EcoModeName;
                        bool prevBlack = Config.BlackScreen;
                        Config.ApplyJson(data);
                        ModConfig.GameSpeed = Config.GameSpeed;
                        ModConfig.TargetFps = Config.FpsLimit;
                        if (Config.BlackScreen) EcoRender.Apply(EcoMode.Blackout);
                        else if (prevBlack || !string.Equals(prevEco, Config.EcoModeName, StringComparison.OrdinalIgnoreCase))
                            EcoRender.Apply(EcoRender.Parse(Config.EcoModeName, EcoMode.MapOnly));
                        if (Config.WindowWidth != prevW || Config.WindowHeight != prevH)
                            ModHost.Host?.ResizeWindow(Config.WindowWidth, Config.WindowHeight);
                        if (!prevCharm && Config.AutoBuyCharm) _shop.TriggerCharmCheckNow();
                        if (!prevTdlt && Config.AutoBuyTdlt) _shop.TriggerTdltCheckNow();
                        if (GameScr.instance?.mobCapcha != null) _captchaRetryRequested = true;
                        _bridge.MaybeSendTelemetry(this, now, true);
                    }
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
                case "boss_alert":
                    HandleBossAlert(data, now);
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
                    EcoRender.Apply(Config.BlackScreen ? EcoMode.Blackout : EcoRender.Parse(Config.EcoModeName, EcoMode.MapOnly));
                    _bridge.MaybeSendTelemetry(this, now, true);
                    break;
                case "set_privacy":
                    EcoRender.MaskCredentials = CskbRuntimeConfig.Bool(data, "enabled", EcoRender.MaskCredentials);
                    break;
                case "eco_mode":
                    EcoRender.Apply(EcoRender.Parse(CskbRuntimeConfig.Str(data, "mode", "maponly"), EcoRender.Mode));
                    _bridge.MaybeSendTelemetry(this, now, true);
                    break;
                case "save_shot":
                    {
                        string sp = CskbRuntimeConfig.Str(data, "path", "");
                        if (!string.IsNullOrWhiteSpace(sp)) ModHost.Host?.SaveShot(sp);
                    }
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

        private void HandleBossAlert(JsonElement data, long now)
        {
            int mid = CskbRuntimeConfig.Int(data, "map_id", -1);
            int zid = CskbRuntimeConfig.Int(data, "zone_id", -1);
            int ttlSec = System.Math.Max(30, CskbRuntimeConfig.Int(data, "ttl_sec", 600));
            string bName = CskbRuntimeConfig.Str(data, "boss_name", "Boss/PK");
            if (mid < 0 || zid < 0) return;
            _bossRadar.MarkZoneBlocked(mid, zid, ttlSec * 1000L, now);
            if (Config.DodgeBossPk && !Trade.IsActive && GameOps.InGame && TileMap.mapID == mid && TileMap.zoneID == zid)
                TriggerBossEvacuation(mid, zid, bName, now, reportToHub: false);
        }

        private void TriggerBossEvacuation(int mapId, int zoneId, string threatName, long now, bool reportToHub)
        {
            _bossRadar.MarkZoneBlocked(mapId, zoneId, CskbBossRadar.DefaultBlacklistMs, now);
            if (reportToHub && _bossRadar.ShouldReportToHub(mapId, zoneId, now))
                _bridge.SendEvent("boss_spotted", $"{mapId}|{zoneId}|{threatName}");
            if (_bossEvacAt > 0 && now - _bossEvacAt >= 1500L && now - _zoneSwAt >= 1000L)
            {
                _zoneSwAt = now;
                _bossEvacAt = now;
                _waitingQuietZone = false;
                int safeZ = _bossRadar.PickFallbackSafeZone(mapId, zoneId, Config.AvoidFarmZones, now);
                Service.gI().requestChangeZone(safeZ, -1);
                SetState("FARM_NAV", $"Né {threatName} -> K{safeZ}");
                return;
            }
            if (now - _zoneSwAt >= 1000L)
            {
                _zoneSwAt = now;
                if (_bossEvacAt == 0) _bossEvacAt = now;
                _waitingQuietZone = true;
                Service.gI().openUIZone();
            }
            SetState("FARM_NAV", $"Boss {threatName} -> đổi khu vắng");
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
            long now = Environment.TickCount64;
            var scr = GameScr.gI();
            if (scr?.zones == null || scr.numPlayer == null) return;
            int len = System.Math.Min(scr.zones.Length, scr.numPlayer.Length);
            int curPl = (TileMap.zoneID >= 0 && TileMap.zoneID < len) ? scr.numPlayer[TileMap.zoneID] : 99;
            bool curBlocked = _bossRadar.IsZoneBlocked(TileMap.mapID, TileMap.zoneID, now);
            int best = -1, minPl = int.MaxValue;
            for (int i = 2; i < len; i++)
            {
                if (i == TileMap.zoneID || Config.AvoidFarmZones.Contains(i) || _bossRadar.IsZoneBlocked(TileMap.mapID, i, now)) continue;
                int np = scr.numPlayer[i];
                int mp = (scr.maxPlayer != null && i < scr.maxPlayer.Length) ? scr.maxPlayer[i] : 15;
                if (mp > 0 && np >= mp) continue;
                if (np == 0) { best = i; minPl = 0; break; }
                if (np < minPl) { minPl = np; best = i; }
            }
            if (best >= 0 && (curBlocked || TileMap.zoneID < 2 || minPl < curPl || _noMobSince > 0))
            {
                _bossEvacAt = 0;
                _noMobSince = 0;
                Service.gI().requestChangeZone(best, -1);
            }
            try { if (GameCanvas.panel?.isShow == true) GameCanvas.panel.hide(); } catch { }
        }

        public void Tick(long now)
        {
            if (GameCanvas.currentScreen is TransportScr ts && Session_ME.gI().isConnected())
            {
                // Để TransportScr tự bay hết maxTime + 6s (không gửi transportNow sớm làm server bỏ qua);
                // chỉ retry sau +7s và tự relog sạch nếu kẹt màn tàu quá +25s.
                if (ts.time >= ts.maxTime + 25)
                {
                    SetState("FARM_NAV", "Tàu vũ trụ kẹt quá hạn -> kết nối lại");
                    try { Session_ME.gI().close(); } catch { }
                    return;
                }
                if (ts.time >= ts.maxTime + 7 && now - _transportRetryAt >= 3500L)
                {
                    _transportRetryAt = now;
                    try { Service.gI().transportNow(); } catch { }
                }
                int rem = System.Math.Max(0, ts.maxTime - ts.time);
                SetState("FARM_NAV", $"Đang bay tàu vũ trụ ({rem}s)...");
                return;
            }
            if (!GameOps.InGame)
            {
                string hs = ModHost.HudStatus;
                FsmState = "INIT_SYNC";
                StatusText = string.IsNullOrWhiteSpace(hs) ? "Đang vào game..." : "Đang vào game: " + hs;
                return;
            }
            CskbCombatHelper.DismissServerAlertPopup();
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
                if (!_wasDeadLastTick)
                {
                    _wasDeadLastTick = true;
                    if (Config.DodgeBossPk && CskbRuntimeConfig.IsFutureMap(_lastAliveFarmMap) && _lastAliveFarmZone >= 0
                        && _bossRadar.RecordDeathAt(_lastAliveFarmMap, _lastAliveFarmZone, now)
                        && _bossRadar.ShouldReportToHub(_lastAliveFarmMap, _lastAliveFarmZone, now))
                    {
                        _bridge.SendEvent("boss_spotted", $"{_lastAliveFarmMap}|{_lastAliveFarmZone}|Chết lặp tại khu");
                    }
                }
                SetState("DEAD", "Chết — về nhà hồi phục");
                if (now - _deadAt >= 1500L) { _deadAt = now; Service.gI().returnTownFromDead(); }
                return;
            }
            _wasDeadLastTick = false;
            if ((TileMap.mapID >= 21 && TileMap.mapID <= 23) && GameScr.gI()?.magicTree?.currPeas > 0 && now - _beanAt >= 2000L && !GameOps.HasBeanInBag())
            {
                _beanAt = now;
                Service.gI().magicTree(1);
            }
            if ((GameOps.HpPercent <= Config.EatBeanHpPct || GameOps.MpPercent <= Config.EatBeanMpPct) && now - _beanAt >= 1500L && GameOps.CanUseBeanNow())
            {
                _beanAt = now;
                GameOps.UseBean();
            }
            if (Config.AutoEatGrape && me.cMaxStamina > 0 && now - _grapeAt >= 3000L)
            {
                int stamPct = (int)System.Math.Clamp((long)me.cStamina * 100L / me.cMaxStamina, 0L, 100L);
                if (stamPct <= Config.EatGrapeStaminaPct)
                {
                    int gSlot = CskbCombatHelper.PickGrapeSlot(me.arrItemBag, stamPct, Config.GrapePreference);
                    if (gSlot >= 0)
                    {
                        _grapeAt = now;
                        Service.gI().useItem(0, 1, (sbyte)gSlot, -1);
                    }
                }
            }
            if (me.cspeed != Config.CharSpeed && Config.CharSpeed >= 4 && Config.CharSpeed <= 15)
                me.cspeed = Config.CharSpeed;
            if (TileMap.mapID != _lastMapForReset)
            {
                _lastMapForReset = TileMap.mapID;
                _lockedMobId = -1;
                _lastMovedMobId = -1;
                _mobTrackId = -1;
                _mobStaleHits = 0;
                _bossEvacAt = 0;
                _mobIgnoreUntil.Clear();
                _itemPickAt.Clear();
                _itemPickTries.Clear();
                _lastSelectedSkillId = -1;
                _lastSkillSwitchAt = 0;
                _combo.ResetOnMapChange();
            }
            // Ngăn autoPlay mặc định của game đánh đè/xung đột với CskbEngine
            GameScr.isAutoPlay = false;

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

            if (_shop.ShouldCheckCharms(me, Config, now))
            {
                _shop.TickBaHatMitCharms(me, Config, now, SetState);
                return;
            }

            if (_shop.ShouldBuyTdlt(me, Config, now))
            {
                _shop.TickSantaBuyTdlt(me, Config, now, SetState);
                return;
            }
            _shop.ResetTdltTrip();

            int targetMap = Config.EffectiveFarmMapId();
            if (TileMap.mapID != targetMap)
            {
                if (!MapRouter.Instance.IsBusy) MapRouter.Instance.GoTo(targetMap);
                SetState("FARM_NAV", "Bay tới Tương Lai M" + targetMap);
                return;
            }
            _lastAliveFarmMap = TileMap.mapID;
            _lastAliveFarmZone = TileMap.zoneID;
            if (Config.DodgeBossPk)
            {
                if (_bossRadar.DetectHostileInZone(me, out string threat))
                {
                    TriggerBossEvacuation(TileMap.mapID, TileMap.zoneID, threat, now, reportToHub: true);
                    return;
                }
                if (_bossRadar.IsZoneBlocked(TileMap.mapID, TileMap.zoneID, now))
                {
                    TriggerBossEvacuation(TileMap.mapID, TileMap.zoneID, "Khu cảnh báo Boss", now, reportToHub: false);
                    return;
                }
                _bossEvacAt = 0;
            }
            int wantZone = Config.EffectiveFarmZoneId();
            if (wantZone >= 0 && TileMap.zoneID != wantZone && !_bossRadar.IsZoneBlocked(targetMap, wantZone, now) && now - _zoneSwAt >= 3500L)
            {
                _zoneSwAt = now;
                Service.gI().requestChangeZone(wantZone, -1);
                SetState("FARM_NAV", "Vào khu K" + wantZone);
                return;
            }
            if (wantZone < 0 && !Config.LockZone && now - ModHost.LastMapLoadedAt >= 2000L && now - _zoneSwAt >= 12000L
                && (TileMap.zoneID < 2 || CskbCombatHelper.CountOtherPlayers(me) >= 3))
            {
                _zoneSwAt = now;
                _waitingQuietZone = true;
                Service.gI().openUIZone();
                SetState("FARM_NAV", "Khu đông -> tìm khu vắng");
                return;
            }
            if (CskbRuntimeConfig.IsFutureMap(TileMap.mapID))
            {
                bool hasBuff = HasBuffIcon(CskbRuntimeConfig.IconMayDoBuff);
                if (!hasBuff && bagMd > 0 && now - _maydoAt >= 9000L)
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

            // Pass 1: Hút tức thì mọi CSKB & Vàng trong bán kính 70px KHÔNG chặn nhịp đánh quái!
            if (CskbCombatHelper.TryPickLootNonBlocking(me, now, _itemPickAt, _itemPickTries, StepCombatMove))
            {
                SetState("FARM_GRIND", "Hút CSKB (380) · K" + TileMap.zoneID);
                return;
            }

            long gameNow = mSystem.currentTimeMillis();
            if (_combo.TryTickSupportCombo(me, Config, HasMobWithin(me, 250, Config.SkipSuperMob, now), now, gameNow, ref _lastSelectedSkillId))
            {
                _atkAt = now;
                _lastSkillSwitchAt = now;
                SetState("FARM_GRIND", $"Combo buff M{TileMap.mapID} K{TileMap.zoneID} · CSKB {bagCskb}");
                return;
            }
            bool allowSwitch = now - _lastSkillSwitchAt >= 750L;
            Skill readySkill = CskbCombatHelper.ChooseAttackSkill(me, Config, gameNow, _mobStaleHits, out Skill rangeSkill, _lastSelectedSkillId, allowSwitch);
            (int rx, int ry) = CskbCombatHelper.GetSkillRange(rangeSkill ?? readySkill ?? me.myskill);
            Mob target = ResolveLockedMob(me, Config.SkipSuperMob, rx, ry, now);
            if (target != null)
            {
                _noMobSince = 0;
                AttackMobFast(me, target, readySkill, rx, ry, now, gameNow);
                SetState("FARM_GRIND", $"Farm M{TileMap.mapID} K{TileMap.zoneID} · CSKB {bagCskb}");
            }
            else
            {
                if (_noMobSince == 0) _noMobSince = now;
                if (wantZone < 0 && !Config.LockZone && now - _noMobSince >= 15000L && now - _zoneSwAt >= 15000L)
                {
                    _zoneSwAt = now;
                    _waitingQuietZone = true;
                    Service.gI().openUIZone();
                    SetState("FARM_NAV", "Hết quái/Siêu Quái -> đổi khu");
                    return;
                }
                if (Config.AntiAfkMode == "nudge" && now - _nudgeAt >= 10000L)
                {
                    _nudgeAt = now;
                    _nudgeDir = -_nudgeDir;
                    GameOps.TeleportTo(me.cx + _nudgeDir * 24, me.cy, snapFloor: true, maxHopPx: 96);
                }
                if (now - _noMobSince >= 2500L)
                    SetState("FARM_GRIND", "Chờ quái M" + TileMap.mapID + " K" + TileMap.zoneID);
            }
        }

        private bool HasTdltActive() => GameScr.canAutoPlay || HasBuffIcon(CskbRuntimeConfig.IconTdltBuff);

        private bool StepCombatMove(int dstX, int dstY, bool snapFloor, long now, bool isNewTarget = false)
        {
            if (GameOps.IsResetPointSettling(now)) return false;
            if (HasTdltActive() && !GameOps.IsTdltBlinkPaused(now))
            {
                long gap = isNewTarget ? 95L : 220L;
                if (now - _moveAt < gap) return false;
                _moveAt = now;
                return GameOps.InstantBlinkTo(dstX, dstY, snapFloor);
            }
            long walkGap = isNewTarget ? 115L : 145L;
            if (now - _moveAt < walkGap) return false;
            _moveAt = now;
            return GameOps.TeleportTo(dstX, dstY, snapFloor, maxHopPx: 108);
        }

        public static bool ShouldSnapFloor(int targetY, int floorY)
            => floorY > 0 && System.Math.Abs(floorY - targetY) <= 36;

        private void AttackMobFast(Char me, Mob m, Skill s, int rx, int ry, long now, long gameNow)
        {
            if (me.isFreez || me.blindEff || me.sleepEff || me.stone || me.holdEffID > 0 || me.statusMe == 16) return;
            me.skillPaint = null;
            me.currentMovePoint = null;
            me.endMovePointCommand = null;
            GameOps.SuspendPhysicsFor(300L, now);

            if (System.Math.Abs(me.cx - m.x) > rx || System.Math.Abs(me.cy - m.y) > ry)
            {
                bool tdltBlink = HasTdltActive() && !GameOps.IsTdltBlinkPaused(now);
                // TĐLT blink 1 gói tức thì: KHÔNG tele rượt theo quái khi chiêu đang hồi -> đứng im tại cụm, hết hồi chiêu mới nháy 1 phát + đập cùng tick!
                if (tdltBlink && (s == null || now - _atkAt < 300L))
                    return;
                int standX = ComputeClusterStandXForMob(m, rx, ry, now);
                int floorY = GameOps.FindFloorY(standX, m.y);
                bool snap = ShouldSnapFloor(m.y, floorY);
                int standY = snap ? floorY : m.y;
                bool moved = StepCombatMove(standX, standY, snapFloor: false, now, isNewTarget: m.mobId != _lastMovedMobId);
                if (moved) _lastMovedMobId = m.mobId;
                if (System.Math.Abs(me.cx - m.x) > rx || System.Math.Abs(me.cy - m.y) > ry)
                    return;
            }
            if (s == null) return;
            bool willSwitch = me.myskill != s || _lastSelectedSkillId != s.template.id;
            // Nhịp GCD hợp lệ chuẩn server TeaMobi v250 (chống văng [4] / Cooldown khi xoay nhiều chiêu)
            long minAtkGap = willSwitch ? 360L : 320L;
            if (now - _atkAt < minAtkGap) return;

            if (_mobTrackId == m.mobId)
            {
                if (m.hp < _mobTrackHp) { _mobTrackHp = m.hp; _mobStaleHits = 0; }
                else if (++_mobStaleHits == 4)
                {
                    _lastSelectedSkillId = -1;
                    Service.gI().selectSkill(s.template.id);
                    if (me.cx == me.cxSend && me.cy == me.cySend)
                        me.cxSend = me.cx > 2 ? me.cx - 1 : me.cx + 1;
                    Service.gI().charMove();
                }
                else if (_mobStaleHits >= 9)
                {
                    _mobIgnoreUntil[m.mobId] = now + 8000L;
                    _lockedMobId = -1;
                    _mobTrackId = -1;
                    _mobStaleHits = 0;
                    return;
                }
            }
            else
            {
                _mobTrackId = m.mobId;
                _mobTrackHp = m.hp;
                _mobStaleHits = 0;
            }

            if (me.cx != me.cxSend || me.cy != me.cySend) Service.gI().charMove();
            _atkAt = now;
            me.cdir = m.x >= me.cx ? 1 : -1;
            me.mobFocus = m;
            if (willSwitch)
            {
                me.myskill = s;
                _lastSelectedSkillId = s.template.id;
                _lastSkillSwitchAt = now;
                Service.gI().selectSkill(s.template.id);
            }
            s.lastTimeUseThisSkill = gameNow;
            _targetVec.removeAllElements();
            _targetVec.addElement(m);
            int maxFight = System.Math.Max(1, s.maxFight);
            if (maxFight > 1 && GameScr.vMob != null)
            {
                for (int i = 0; i < GameScr.vMob.size() && _targetVec.size() < maxFight; i++)
                {
                    if (GameScr.vMob.elementAt(i) is Mob om && om != m && IsMobEligible(om, Config.SkipSuperMob, now)
                        && System.Math.Abs(me.cx - om.x) <= rx && System.Math.Abs(me.cy - om.y) <= ry)
                        _targetVec.addElement(om);
                }
            }
            _emptyVec.removeAllElements();
            if (s.template.type == 4)
            {
                Service.gI().new_skill_not_focus((sbyte)s.template.id, (sbyte)me.cdir, (short)m.x, (short)m.y);
            }
            else
            {
                if (s.template.id == 10 || s.template.id == 11) Service.gI().skill_not_focus(4);
                Service.gI().sendPlayerAttack(_targetVec, _emptyVec, 1);
            }
        }

        private bool HasMobWithin(Char me, int maxDist, bool skipSuper, long now)
        {
            if (GameScr.vMob == null) return false;
            for (int i = 0; i < GameScr.vMob.size(); i++)
                if (GameScr.vMob.elementAt(i) is Mob m && IsMobEligible(m, skipSuper, now)
                    && System.Math.Abs(me.cx - m.x) <= maxDist && System.Math.Abs(me.cy - m.y) <= maxDist)
                    return true;
            return false;
        }

        private int ComputeClusterStandXForMob(Mob target, int rx, int ry, long now)
        {
            _clusterScratch.Clear();
            if (GameScr.vMob != null)
            {
                for (int i = 0; i < GameScr.vMob.size(); i++)
                    if (GameScr.vMob.elementAt(i) is Mob om && om != target && IsMobEligible(om, Config.SkipSuperMob, now))
                        _clusterScratch.Add((om.x, om.y));
            }
            return CskbCombatHelper.ComputeClusterStandX(target.x, target.y, rx, ry, _clusterScratch);
        }

        private bool IsMobEligible(Mob m, bool skipSuper, long now)
        {
            if (m == null || m.isDie || m.hp <= 0 || m.status == 0 || m.status == 1 || m.isMobMe) return false;
            if (skipSuper && m.levelBoss > 0) return false;
            if (_mobIgnoreUntil.TryGetValue(m.mobId, out long until) && until > now) return false;
            return true;
        }

        private Mob ResolveLockedMob(Char me, bool skipSuper, int rx, int ry, long now)
        {
            if (GameScr.vMob == null) { _lockedMobId = -1; return null; }
            if (_lockedMobId >= 0)
            {
                for (int i = 0; i < GameScr.vMob.size(); i++)
                {
                    if (GameScr.vMob.elementAt(i) is Mob lm && lm.mobId == _lockedMobId && IsMobEligible(lm, skipSuper, now))
                        return lm;
                }
                _lockedMobId = -1;
            }
            Mob bestInRange = null;
            int bestInRangeD = int.MaxValue;
            Mob bestAny = null;
            int bestAnyD = int.MaxValue;
            for (int i = 0; i < GameScr.vMob.size(); i++)
            {
                if (GameScr.vMob.elementAt(i) is not Mob m || !IsMobEligible(m, skipSuper, now)) continue;
                int dx = System.Math.Abs(me.cx - m.x);
                int dy = System.Math.Abs(me.cy - m.y);
                int d = dx + dy;
                if (dx <= rx && dy <= ry && d < bestInRangeD) { bestInRangeD = d; bestInRange = m; }
                if (d < bestAnyD) { bestAnyD = d; bestAny = m; }
            }
            Mob chosen = bestInRange ?? bestAny;
            _lockedMobId = chosen != null ? chosen.mobId : -1;
            return chosen;
        }

        public static int CountItem(Item[] arr, int tplId) => CskbCombatHelper.CountItem(arr, tplId);
        public static int CountFreeSlots(Item[] arr) => CskbCombatHelper.CountFreeSlots(arr);
        public static int FindFirstSlot(Item[] arr, int tplId) => CskbCombatHelper.FindFirstSlot(arr, tplId);
        public static void FindItemSlots(Item[] arr, int tplId, List<int> outSlots) => CskbCombatHelper.FindItemSlots(arr, tplId, outSlots);
        public static bool HasBuffIcon(short iconId) => CskbCombatHelper.HasBuffIcon(iconId);
        private static bool HasTdltInBag(Char me) => CskbCombatHelper.FindTdltSlot(me?.arrItemBag) >= 0;
        private static int FindTdltSlot(Item[] bag) => CskbCombatHelper.FindTdltSlot(bag);

        public bool ConsumeCaptchaRetryRequested()
        {
            if (!_captchaRetryRequested) return false;
            _captchaRetryRequested = false;
            return true;
        }

        private void SetState(string fsm, string status)
        {
            FsmState = fsm;
            StatusText = status;
            ModHost.HudStatus = status;
        }
    }
}
