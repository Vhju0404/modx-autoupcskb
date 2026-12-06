using System;
using System.Collections.Generic;
using System.Text.Json;
using Mod.Core;
using ModKit;

namespace Mod.Cskb
{
    public enum TradeSubState
    {
        Idle,
        PrepHome,
        NavMeetMap,
        FindOrJoinZone,
        ApproachPartner,
        PutItems,
        WaitLockAndVerify,
        WaitComplete,
        VerifyingResult
    }

    /// <summary>
    /// Máy trạng thái giao dịch 1-1 an toàn tuyệt đối (chỉ chấp nhận đúng PartnerCharID từ TradeHub).
    /// </summary>
    public sealed class CskbTradeEngine
    {
        private readonly CskbBridge _bridge;
        private TradeAssignment _active;
        private TradeSubState _sub = TradeSubState.Idle;
        private string _status = "";
        private long _subEnteredAt, _panelOpenedAt, _tradeClosedAt, _lastInviteAt, _lastTeleAt, _lastPutAt, _lockSentAt, _arrivedMeetAt, _chestAt, _zoneAskAt, _zoneSwAt;
        private bool _sentArrived, _sentInvited, _sentLock, _sentConfirm, _friendLocked, _zoneLockedSent, _waitingZoneList;
        private int _bagBefore, _plannedPutQty, _putSoFar, _putCursor, _zoneTries;
        private readonly List<int> _putSlots = new List<int>(8);

        public CskbTradeEngine(CskbBridge bridge) { _bridge = bridge; }
        public bool IsActive => _active != null && _sub != TradeSubState.Idle;
        public TradeSubState SubState => _sub;
        public string StatusText => _status;

        public bool ShouldAcceptIncomingTrade(int inviterCharId)
        {
            var a = _active;
            if (a == null || inviterCharId <= 0) return false;
            if (a.PartnerCharId > 0) return inviterCharId == a.PartnerCharId;
            if (!string.IsNullOrEmpty(a.PartnerCharName))
            {
                var ch = GameScr.findCharInMap(inviterCharId);
                if (ch != null && string.Equals(ch.cName, a.PartnerCharName, StringComparison.Ordinal))
                {
                    a.PartnerCharId = inviterCharId;
                    return true;
                }
            }
            return false;
        }

        public static bool VerifyOfferPure(int expectedItemId, int bagBefore, int maxStack, (int tplId, int qty)[] friendItems, out int totalQty, out string err)
        {
            totalQty = 0;
            err = "";
            if (friendItems == null || friendItems.Length == 0)
            {
                err = "Đối tác khóa rỗng";
                return false;
            }
            for (int i = 0; i < friendItems.Length; i++)
            {
                if (friendItems[i].tplId != expectedItemId)
                {
                    err = $"Sai vật phẩm ({friendItems[i].tplId} != {expectedItemId})";
                    return false;
                }
                totalQty += System.Math.Max(1, friendItems[i].qty);
            }
            if (totalQty <= 0) { err = "Số lượng = 0"; return false; }
            if (bagBefore + totalQty > maxStack) { err = $"Vượt max_stack ({bagBefore}+{totalQty}>{maxStack})"; return false; }
            return true;
        }

        public void Assign(TradeAssignment a)
        {
            if (a == null) return;
            if (_active != null && _active.SessionId == a.SessionId && _sub != TradeSubState.Idle)
            {
                _active.MeetMapId = a.MeetMapId;
                _active.MeetZoneId = a.MeetZoneId;
                _active.IsZonePicker = a.IsZonePicker;
                if (a.PartnerCharId > 0) _active.PartnerCharId = a.PartnerCharId;
                if (!string.IsNullOrEmpty(a.PartnerCharName)) _active.PartnerCharName = a.PartnerCharName;
                return;
            }
            Clear(true);
            _active = a;
            bool needPrep = a.PreAction == "store_cskb" || a.PreAction == "withdraw_maydo";
            SetSub(needPrep ? TradeSubState.PrepHome : TradeSubState.NavMeetMap, needPrep ? "Chuẩn bị rương nhà" : ("Ra điểm hẹn M" + a.MeetMapId));
        }

        public void OnZoneUpdate(JsonElement data)
        {
            if (_active == null || data.ValueKind != JsonValueKind.Object) return;
            string sid = CskbRuntimeConfig.Str(data, "session_id", "");
            if (!string.IsNullOrEmpty(sid) && sid != _active.SessionId) return;
            int nm = CskbRuntimeConfig.Int(data, "meet_map_id", _active.MeetMapId);
            if (nm == CskbRuntimeConfig.MapDaoKame || nm == CskbRuntimeConfig.MapSieuThi) _active.MeetMapId = nm;
            _active.MeetZoneId = CskbRuntimeConfig.Int(data, "meet_zone_id", -1);
            _zoneTries = 0;
            _waitingZoneList = false;
            if (_sub == TradeSubState.ApproachPartner && _active.MeetZoneId >= 0 && TileMap.zoneID != _active.MeetZoneId)
                SetSub(TradeSubState.FindOrJoinZone, "Sang khu hẹn K" + _active.MeetZoneId);
        }

        public void OnCancelCommand(string sid, string reason)
        {
            if (_active == null) return;
            if (!string.IsNullOrEmpty(sid) && sid != _active.SessionId) return;
            Abort(string.IsNullOrEmpty(reason) ? "Hủy theo lệnh QLTK" : reason, false);
        }

        public bool TryDecideAcceptInvite(int inviterCharId, out int acceptCharId)
        {
            acceptCharId = 0;
            if (!ShouldAcceptIncomingTrade(inviterCharId)) return false;
            acceptCharId = inviterCharId;
            return true;
        }

        public void OnTradeEvent(sbyte action, int playerId, int friendMoney)
        {
            if (action == 0)
            {
                if (TryDecideAcceptInvite(playerId, out int acceptId))
                {
                    try { GameCanvas.endDlg(); } catch { }
                    try { Service.gI().giaodich(1, acceptId, -1, -1); } catch { }
                }
                return;
            }
            if (action == 1)
            {
                if (_active == null || !ShouldAcceptIncomingTrade(playerId)) { ForceClosePanel(true); return; }
                long now = Environment.TickCount64;
                _panelOpenedAt = now;
                _sentLock = _sentConfirm = _friendLocked = false;
                _putSoFar = _putCursor = 0;
                _putSlots.Clear();
                _bagBefore = CskbEngine.CountItem(GameOps.Me?.arrItemBag, _active.ItemId);
                _bridge.SendTradeProgress(_active.SessionId, "accepted", 0, 0, 0, 0, "");
                if (_active.IsGiver)
                {
                    _plannedPutQty = System.Math.Min(_active.TargetQty, _bagBefore);
                    if (_plannedPutQty <= 0) { Abort("Không đủ vật phẩm trong túi", true); return; }
                    CskbEngine.FindItemSlots(GameOps.Me?.arrItemBag, _active.ItemId, _putSlots);
                    SetSub(TradeSubState.PutItems, "Bỏ " + _plannedPutQty + " món ID " + _active.ItemId);
                }
                else SetSub(TradeSubState.WaitLockAndVerify, "Chờ đối tác khóa GD");
            }
            else if (action == 6)
            {
                if (_active != null) _friendLocked = true;
            }
            else if (action == 7)
            {
                if (_active != null && _sub != TradeSubState.VerifyingResult)
                {
                    _tradeClosedAt = Environment.TickCount64;
                    SetSub(TradeSubState.VerifyingResult, "Xác minh số lượng sau GD");
                }
            }
        }

        public void OnZoneListReceived()
        {
            if (!_waitingZoneList || _active == null) return;
            _waitingZoneList = false;
            var scr = GameScr.gI();
            if (scr?.zones == null || scr.numPlayer == null) return;
            int len = System.Math.Min(scr.zones.Length, scr.numPlayer.Length);
            int best = -1, minPl = int.MaxValue;
            for (int i = 2; i < len; i++)
            {
                int np = scr.numPlayer[i];
                int mp = (scr.maxPlayer != null && i < scr.maxPlayer.Length) ? scr.maxPlayer[i] : 15;
                if (mp > 0 && np >= mp - 1) continue;
                if (np == 0) { best = i; break; }
                if (np < minPl) { minPl = np; best = i; }
            }
            if (best >= 0 && best != TileMap.zoneID)
                Service.gI().requestChangeZone(best, -1);
            else if (best == TileMap.zoneID || TileMap.zoneID >= 2)
                LockCurrentMeetZone();
        }

        public void Abort(string reason, bool notifyGo)
        {
            string sid = _active?.SessionId ?? "";
            ForceClosePanel(true);
            if (notifyGo && !string.IsNullOrEmpty(sid))
                _bridge.SendTradeProgress(sid, "cancelled", 0, 0, 0, 0, reason);
            Clear(false);
            _status = reason ?? "Đã hủy GD";
        }

        public void Tick(long now, CskbRuntimeConfig cfg)
        {
            if (_active == null || _sub == TradeSubState.Idle) return;
            if (_active.AssignedAtMs > 0 && now - _active.AssignedAtMs > (long)_active.TimeoutSec * 1000L)
            {
                Abort("Quá hạn phiên GD (" + _active.TimeoutSec + "s)", true);
                return;
            }
            if (_panelOpenedAt > 0 && _sub >= TradeSubState.PutItems && _sub <= TradeSubState.WaitComplete && now - _panelOpenedAt > 35000L)
            {
                Abort("Treo bảng GD quá 35s", true);
                return;
            }
            switch (_sub)
            {
                case TradeSubState.PrepHome: TickPrepHome(now, cfg); break;
                case TradeSubState.NavMeetMap: TickNavMeetMap(now); break;
                case TradeSubState.FindOrJoinZone: TickFindOrJoinZone(now); break;
                case TradeSubState.ApproachPartner: TickApproachPartner(now); break;
                case TradeSubState.PutItems: TickPutItems(now); break;
                case TradeSubState.WaitLockAndVerify: TickWaitLockAndVerify(now); break;
                case TradeSubState.WaitComplete:
                    if (now - _subEnteredAt > 12000L) Abort("Quá 12s chưa đóng GD", true);
                    break;
                case TradeSubState.VerifyingResult: TickVerifyResult(now, cfg); break;
            }
        }

        private void TickPrepHome(long now, CskbRuntimeConfig cfg)
        {
            int home = 21 + (GameOps.Me != null ? System.Math.Clamp(GameOps.Me.cgender, 0, 2) : 0);
            if (TileMap.mapID != home)
            {
                if (!MapRouter.Instance.IsBusy) MapRouter.Instance.GoTo(home);
                _status = "Về nhà chuẩn bị rương";
                return;
            }
            if (now - _chestAt < 650L) return;
            _chestAt = now;
            Char me = GameOps.Me;
            if (_active.PreAction == "store_cskb")
            {
                int slot = CskbEngine.FindFirstSlot(me?.arrItemBag, CskbRuntimeConfig.ItemCskb);
                int boxCskb = CskbEngine.CountItem(me?.arrItemBox, CskbRuntimeConfig.ItemCskb);
                if (slot >= 0 && boxCskb < _active.MaxStack)
                {
                    Service.gI().getItem(1, (sbyte)slot);
                    _status = "Cất CSKB vào rương...";
                    return;
                }
            }
            else if (_active.PreAction == "withdraw_maydo")
            {
                int bagMd = CskbEngine.CountItem(me?.arrItemBag, CskbRuntimeConfig.ItemMayDo);
                int slot = CskbEngine.FindFirstSlot(me?.arrItemBox, CskbRuntimeConfig.ItemMayDo);
                if (bagMd < _active.TargetQty && slot >= 0)
                {
                    Service.gI().getItem(0, (sbyte)slot);
                    _status = "Rút Máy Dò từ rương...";
                    return;
                }
            }
            _bridge.SendInventorySynced(false, "prep_" + _active.PreAction, cfg);
            SetSub(TradeSubState.NavMeetMap, "Ra điểm hẹn M" + _active.MeetMapId);
        }

        private void TickNavMeetMap(long now)
        {
            if (TileMap.mapID == _active.MeetMapId)
            {
                _arrivedMeetAt = now;
                _zoneLockedSent = false;
                _zoneTries = 0;
                SetSub(TradeSubState.FindOrJoinZone, "Vào khu hẹn M" + _active.MeetMapId);
                return;
            }
            if (!MapRouter.Instance.IsBusy) MapRouter.Instance.GoTo(_active.MeetMapId);
            _status = "Bay tới điểm hẹn M" + _active.MeetMapId;
        }

        private void TickFindOrJoinZone(long now)
        {
            if (TileMap.mapID != _active.MeetMapId) { SetSub(TradeSubState.NavMeetMap, "Quay lại điểm hẹn"); return; }
            if (_active.MeetZoneId >= 0)
            {
                if (TileMap.zoneID == _active.MeetZoneId) { SetSub(TradeSubState.ApproachPartner, "Đợi đối tác ở K" + TileMap.zoneID); return; }
                if (_zoneTries >= 4)
                {
                    _bridge.SendMeetZoneFailed(_active.SessionId, _active.MeetMapId, _active.MeetZoneId, "Không vào được K" + _active.MeetZoneId);
                    _active.MeetZoneId = -1;
                    _zoneTries = 0;
                    return;
                }
                if (now - _zoneSwAt >= 3000L) { _zoneSwAt = now; _zoneTries++; Service.gI().requestChangeZone(_active.MeetZoneId, -1); }
                _status = "Vào khu hẹn K" + _active.MeetZoneId;
                return;
            }
            if (!_active.IsZonePicker && now - _arrivedMeetAt < 4500L) { _status = "Chờ đối tác chốt khu..."; return; }
            if (TileMap.zoneID >= 2 && (GameScr.vCharInMap == null || GameScr.vCharInMap.size() <= 2))
            {
                LockCurrentMeetZone();
                return;
            }
            if (now - _zoneAskAt >= 4000L)
            {
                _zoneAskAt = now;
                _waitingZoneList = true;
                Service.gI().openUIZone();
            }
            _status = "Tìm khu vắng điểm hẹn...";
        }

        private void LockCurrentMeetZone()
        {
            _active.MeetZoneId = TileMap.zoneID;
            if (!_zoneLockedSent)
            {
                _zoneLockedSent = true;
                int pl = GameScr.vCharInMap != null ? GameScr.vCharInMap.size() + 1 : 1;
                _bridge.SendMeetZoneLocked(_active.SessionId, TileMap.mapID, TileMap.zoneID, pl, 15);
            }
            SetSub(TradeSubState.ApproachPartner, "Chốt khu K" + TileMap.zoneID);
        }

        private void TickApproachPartner(long now)
        {
            if (TileMap.mapID != _active.MeetMapId) { SetSub(TradeSubState.NavMeetMap, "Quay lại điểm hẹn"); return; }
            if (_active.MeetZoneId >= 0 && TileMap.zoneID != _active.MeetZoneId) { SetSub(TradeSubState.FindOrJoinZone, "Vào K" + _active.MeetZoneId); return; }

            Char partner = FindPartner();
            if (partner == null) { _status = "Đợi " + (_active.PartnerCharName ?? "đối tác") + " K" + TileMap.zoneID; return; }
            if (!_sentArrived) { _sentArrived = true; _bridge.SendTradeProgress(_active.SessionId, "arrived", 0, 0, 0, 0, ""); }

            Char me = GameOps.Me;
            if (me != null && (System.Math.Abs(me.cx - partner.cx) > 35 || System.Math.Abs(me.cy - partner.cy) > 35))
            {
                if (now - _lastTeleAt >= 180L) { _lastTeleAt = now; GameOps.TeleportTo(partner.cx, partner.cy, snapFloor: true, maxHopPx: 96); }
                _status = "Áp sát " + partner.cName;
                return;
            }
            if (_active.IsGiver)
            {
                if (now - _lastInviteAt >= 2500L)
                {
                    _lastInviteAt = now;
                    Service.gI().giaodich(0, partner.charID, -1, -1);
                    if (!_sentInvited) { _sentInvited = true; _bridge.SendTradeProgress(_active.SessionId, "invited", 0, 0, 0, 0, ""); }
                }
                _status = "Mời GD " + partner.cName;
            }
            else _status = "Chờ " + partner.cName + " mời GD";
        }

        private void TickPutItems(long now)
        {
            if (!IsTradePanelOpen()) { if (now - _panelOpenedAt > 3000L) Abort("Bảng GD đóng bất ngờ", true); return; }
            int remain = _plannedPutQty - _putSoFar;
            if (remain <= 0 || _putCursor >= _putSlots.Count)
            {
                _bridge.SendTradeProgress(_active.SessionId, "items_put", _putSoFar, 0, 0, 0, "");
                SetSub(TradeSubState.WaitLockAndVerify, "Đã bỏ " + _putSoFar + " món -> Khóa GD");
                return;
            }
            if (now - _lastPutAt < 350L) return;
            Item[] bag = GameOps.Me?.arrItemBag;
            if (bag == null) return;
            int idx = _putSlots[_putCursor++];
            if (idx < 0 || idx >= bag.Length || bag[idx]?.template == null || bag[idx].template.id != _active.ItemId) return;
            int qty = System.Math.Min(System.Math.Max(1, bag[idx].quantity), remain);
            sbyte slotUi = (sbyte)(bag[idx].indexUI >= 0 ? bag[idx].indexUI : idx);
            _lastPutAt = now;
            _putSoFar += qty;
            Service.gI().giaodich(2, -1, slotUi, qty);
            _status = "Bỏ " + _putSoFar + "/" + _plannedPutQty;
        }

        private void TickWaitLockAndVerify(long now)
        {
            if (!IsTradePanelOpen()) { if (now - _panelOpenedAt > 3000L) Abort("Bảng GD đóng trước khóa", true); return; }
            if (!_sentLock)
            {
                if (now - _subEnteredAt < 350L) return;
                _sentLock = true;
                _lockSentAt = now;
                if (GameCanvas.panel != null) GameCanvas.panel.isLock = true;
                Service.gI().giaodich(5, -1, -1, -1);
                _bridge.SendTradeProgress(_active.SessionId, "locked", _putSoFar, 0, 0, 0, "");
                _status = "Đã khóa GD — chờ đối tác";
                return;
            }
            bool partnerLocked = _friendLocked || (GameCanvas.panel?.isFriendLock == true) || (GameCanvas.panel2?.isFriendLock == true);
            if (!partnerLocked) return;
            if (!_sentConfirm && now - _lockSentAt >= 300L)
            {
                if (!_active.IsGiver)
                {
                    MyVector v = (GameCanvas.panel2?.vFriendGD != null && GameCanvas.panel2.vFriendGD.size() > 0) ? GameCanvas.panel2.vFriendGD : GameCanvas.panel?.vFriendGD;
                    var list = new List<(int, int)>();
                    if (v != null)
                        for (int i = 0; i < v.size(); i++)
                            if (v.elementAt(i) is Item it && it.template != null) list.Add((it.template.id, it.quantity));
                    if (!VerifyOfferPure(_active.ItemId, _bagBefore, _active.MaxStack, list.ToArray(), out _, out string err))
                    {
                        Abort(err, true);
                        return;
                    }
                }
                _sentConfirm = true;
                if (GameCanvas.panel != null) GameCanvas.panel.isAccept = true;
                Service.gI().giaodich(7, -1, -1, -1);
                _bridge.SendTradeProgress(_active.SessionId, "confirmed", _putSoFar, 0, 0, 0, "");
                SetSub(TradeSubState.WaitComplete, "Đã xác nhận GD");
            }
        }

        private void TickVerifyResult(long now, CskbRuntimeConfig cfg)
        {
            int bagAfter = CskbEngine.CountItem(GameOps.Me?.arrItemBag, _active.ItemId);
            int boxAfter = CskbEngine.CountItem(GameOps.Me?.arrItemBox, _active.ItemId);
            int delta = System.Math.Abs(bagAfter - _bagBefore);
            long minWait = _active.IsGiver ? 400L : 1100L;
            long maxWait = _active.IsGiver ? 1400L : 1800L;
            if (now - _tradeClosedAt < minWait) return;
            if (delta == 0 && now - _tradeClosedAt < maxWait) return;

            if (delta > 0)
            {
                _bridge.SendTradeProgress(_active.SessionId, "completed", delta, _active.IsGiver ? bagAfter : 0, _active.IsGiver ? 0 : bagAfter, _active.IsGiver ? 0 : boxAfter, "Hoàn tất GD");
                _bridge.SendInventorySynced(false, "trade_completed", cfg);
                _status = "GD xong (" + delta + ")";
            }
            else _bridge.SendTradeProgress(_active.SessionId, "cancelled", 0, 0, 0, 0, "Không đổi tồn kho sau GD");
            Clear(false);
        }

        private Char FindPartner()
        {
            if (_active == null) return null;
            if (_active.PartnerCharId > 0)
            {
                var c = GameScr.findCharInMap(_active.PartnerCharId);
                if (c != null) return c;
            }
            if (!string.IsNullOrEmpty(_active.PartnerCharName) && GameScr.vCharInMap != null)
            {
                for (int i = 0; i < GameScr.vCharInMap.size(); i++)
                    if (GameScr.vCharInMap.elementAt(i) is Char c && string.Equals(c.cName, _active.PartnerCharName, StringComparison.Ordinal))
                    { _active.PartnerCharId = c.charID; return c; }
            }
            return null;
        }

        private static bool IsTradePanelOpen() => GameCanvas.panel != null && GameCanvas.panel.isShow && GameCanvas.panel.type == Panel.TYPE_GIAODICH;

        private static void ForceClosePanel(bool sendCancel)
        {
            if (IsTradePanelOpen())
            {
                if (sendCancel) try { Service.gI().giaodich(3, -1, -1, -1); } catch { }
                try { GameCanvas.panel.hide(); } catch { }
            }
            try { GameCanvas.endDlg(); } catch { }
        }

        private void SetSub(TradeSubState next, string status) { _sub = next; _subEnteredAt = Environment.TickCount64; _status = status; }

        private void Clear(bool closePanel)
        {
            if (closePanel) ForceClosePanel(true);
            _active = null;
            _sub = TradeSubState.Idle;
            _panelOpenedAt = _tradeClosedAt = 0;
            _sentArrived = _sentInvited = _sentLock = _sentConfirm = _friendLocked = _zoneLockedSent = _waitingZoneList = false;
            _putSlots.Clear();
        }
    }
}
