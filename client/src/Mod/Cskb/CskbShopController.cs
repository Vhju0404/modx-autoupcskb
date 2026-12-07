using System;
using System.Collections.Generic;
using Mod.Core;

namespace Mod.Cskb
{
    /// <summary>
    /// Bộ điều phối mua TĐLT (Santa Map 5) và mua Bùa tự chọn (Bà Hạt Mít Vách núi 42/43/44).
    /// Tách riêng để giữ CskbEngine gọn &lt; 700 dòng, có giới hạn timeout 45s chống kẹt.
    /// </summary>
    public sealed class CskbShopController
    {
        private long _santaAt, _charmAt, _moveAt, _tdltTripStartAt, _nextTdltCheckAt, _charmTripStartAt, _nextCharmCheckAt;
        private readonly Dictionary<int, int> _charmBuyTries = new Dictionary<int, int>(12);

        public void TriggerCharmCheckNow() => _nextCharmCheckAt = 0;
        public void TriggerTdltCheckNow() => _nextTdltCheckAt = 0;

        public bool ShouldCheckCharms(Char me, CskbRuntimeConfig cfg, long now)
            => cfg.AutoBuyCharm && cfg.CharmItemIds.Count > 0 && now >= _nextCharmCheckAt && (me.luong + me.luongKhoa) > 0;

        public bool ShouldBuyTdlt(Char me, CskbRuntimeConfig cfg, long now)
            => cfg.AutoBuyTdlt && now >= _nextTdltCheckAt
            && !CskbCombatHelper.HasBuffIcon(CskbRuntimeConfig.IconTdltBuff)
            && CskbCombatHelper.FindTdltSlot(me?.arrItemBag) < 0
            && (me.luong + me.luongKhoa) >= 1 && CskbCombatHelper.CountFreeSlots(me?.arrItemBag) > 0;

        public void ResetTdltTrip() => _tdltTripStartAt = 0;

        public void TickSantaBuyTdlt(Char me, CskbRuntimeConfig cfg, long now, Action<string, string> setState)
        {
            if (_tdltTripStartAt == 0) _tdltTripStartAt = now;
            if (now - _tdltTripStartAt > 45000L)
            {
                try { if (GameCanvas.panel?.isShow == true) GameCanvas.panel.hide(); } catch { }
                GameOps.CloseMenu();
                _tdltTripStartAt = 0;
                _nextTdltCheckAt = now + 300000L;
                setState("FARM_NAV", "Hết giờ mua TĐLT -> về farm");
                return;
            }
            if (TileMap.mapID != CskbRuntimeConfig.MapDaoKame)
            {
                if (!MapRouter.Instance.IsBusy) MapRouter.Instance.GoTo(CskbRuntimeConfig.MapDaoKame);
                setState("BUY_TDLT", "Qua Đảo Kame mua TĐLT");
                return;
            }
            Npc santa = GameOps.FindNpc(CskbRuntimeConfig.NpcSanta);
            if (santa != null && (System.Math.Abs(me.cx - santa.cx) > 40 || System.Math.Abs(me.cy - santa.cy) > 55))
            {
                if (now - _moveAt >= 120L) { _moveAt = now; GameOps.TeleportTo(santa.cx, santa.cy, snapFloor: true, maxHopPx: 108); }
                setState("BUY_TDLT", "Lại gần Santa");
                return;
            }
            if (now - _santaAt >= 1200L)
            {
                _santaAt = now;
                if (GameCanvas.panel?.isShow == true)
                {
                    Item it = CskbCombatHelper.FindItemInShop(me, cfg.TdltItemId);
                    if (it == null)
                    {
                        try { GameCanvas.panel.hide(); } catch { }
                        Service.gI().openMenu(CskbRuntimeConfig.NpcSanta);
                        setState("BUY_TDLT", "Mở lại cửa hàng Santa");
                        return;
                    }
                    if (!CskbCombatHelper.CanAffordShopItem(me, it))
                    {
                        try { GameCanvas.panel.hide(); } catch { }
                        _tdltTripStartAt = 0;
                        _nextTdltCheckAt = now + 900000L;
                        setState("FARM_NAV", "Không đủ ngọc mua TĐLT -> về farm");
                        return;
                    }
                    Service.gI().buyItem(CskbCombatHelper.GetShopBuyType(it), cfg.TdltItemId, 0);
                }
                else if (GameCanvas.menu?.showMenu == true)
                {
                    if (!GameOps.SelectMenuContains("cuahang", "shop"))
                        Service.gI().confirmMenu(CskbRuntimeConfig.NpcSanta, 0);
                }
                else Service.gI().openMenu(CskbRuntimeConfig.NpcSanta);
            }
            setState("BUY_TDLT", "Mua TĐLT tại Santa");
        }

        public void TickBaHatMitCharms(Char me, CskbRuntimeConfig cfg, long now, Action<string, string> setState)
        {
            if (_charmTripStartAt == 0) { _charmTripStartAt = now; _charmBuyTries.Clear(); }
            if (now - _charmTripStartAt > 45000L)
            {
                try { if (GameCanvas.panel?.isShow == true) GameCanvas.panel.hide(); } catch { }
                GameOps.CloseMenu();
                _charmTripStartAt = 0;
                _nextCharmCheckAt = now + 300000L;
                setState("FARM_NAV", "Hết giờ kiểm Bùa -> về farm");
                return;
            }

            int cliffMap = 42 + System.Math.Clamp(me.cgender, 0, 2);
            if (TileMap.mapID != cliffMap)
            {
                if (!MapRouter.Instance.IsBusy) MapRouter.Instance.GoTo(cliffMap);
                setState("BUY_CHARM", $"Qua Vách núi M{cliffMap} kiểm Bùa");
                return;
            }
            Npc bhm = GameOps.FindNpc(CskbRuntimeConfig.NpcBaHatMit);
            if (bhm != null && (System.Math.Abs(me.cx - bhm.cx) > 45 || System.Math.Abs(me.cy - bhm.cy) > 55))
            {
                if (now - _moveAt >= 120L) { _moveAt = now; GameOps.TeleportTo(bhm.cx, bhm.cy, snapFloor: true, maxHopPx: 108); }
                setState("BUY_CHARM", "Lại gần Bà Hạt Mít");
                return;
            }
            if (now - _charmAt < 1100L) { setState("BUY_CHARM", "Kiểm tra & mua Bùa"); return; }
            _charmAt = now;

            if (GameCanvas.panel?.isShow == true && CskbCombatHelper.ShopHasAnyCharm(me, cfg.CharmItemIds))
            {
                int minRemainMin = int.MaxValue;
                bool hadUnaffordable = false;
                for (int i = 0; i < cfg.CharmItemIds.Count; i++)
                {
                    int cid = cfg.CharmItemIds[i];
                    Item it = CskbCombatHelper.FindItemInShop(me, cid);
                    if (it == null) continue;
                    int remMin = CskbCombatHelper.GetItemRemainMinutes(it);
                    if (remMin > 5)
                    {
                        if (remMin < minRemainMin) minRemainMin = remMin;
                        continue;
                    }
                    if (!CskbCombatHelper.CanAffordShopItem(me, it)) { hadUnaffordable = true; continue; }
                    int tries = _charmBuyTries.TryGetValue(cid, out int prev) ? prev : 0;
                    if (tries >= 2) continue;
                    _charmBuyTries[cid] = tries + 1;
                    Service.gI().buyItem(CskbCombatHelper.GetShopBuyType(it), cid, 0);
                    setState("BUY_CHARM", $"Mua Bùa ID {cid}...");
                    return;
                }
                try { GameCanvas.panel.hide(); } catch { }
                long delayMs = hadUnaffordable ? 900000L
                    : (minRemainMin < int.MaxValue
                        ? System.Math.Clamp((long)(minRemainMin - 3) * 60000L, 300000L, 21600000L)
                        : (cfg.CharmDuration == "8h" ? 27000000L : (cfg.CharmDuration == "1m" ? 21600000L : 3300000L)));
                _charmTripStartAt = 0;
                _nextCharmCheckAt = now + delayMs;
                setState("FARM_NAV", "Đủ Bùa -> quay về Tương Lai");
                return;
            }

            if (GameCanvas.menu?.showMenu == true)
            {
                if (!CskbCombatHelper.SelectCharmDurationMenu(cfg.CharmDuration))
                {
                    if (!GameOps.SelectMenuContains("cuahangbua", "bua"))
                        GameOps.SelectMenuIndex(0);
                }
            }
            else Service.gI().openMenu(CskbRuntimeConfig.NpcBaHatMit);
            setState("BUY_CHARM", "Mở cửa hàng Bùa Bà Hạt Mít");
        }
    }
}
