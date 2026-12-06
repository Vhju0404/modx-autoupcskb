use std::sync::Arc;

use crate::bot::fsm::{count_bag_item, count_box_item, find_bag_slots, find_first_bag_slot, find_first_box_slot, OutboundMsg};
use crate::bot::profile::{FarmProfile, TradeAssignment, ITEM_CSKB, ITEM_MAY_DO, MAP_DAO_KAME, MAP_SIEU_THI};
use crate::proto::codec::Packet;
use crate::proto::tx;
use crate::state::SessionState;
use crate::world::graph::MapGraph;
use crate::world::xmap::Navigator;
use crate::world::shared::SharedWorld;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum TradeSub {
    Idle,
    PrepHome,
    NavMeetMap,
    FindOrJoinZone,
    ApproachPartner,
    PutItems,
    WaitLockAndVerify,
    WaitComplete,
    VerifyingResult,
}

pub struct TradeEngine {
    pub active: Option<TradeAssignment>,
    pub sub: TradeSub,
    pub status: String,
    assigned_at: i64,
    sub_entered_at: i64,
    panel_opened_at: i64,
    trade_closed_at: i64,
    arrived_meet_at: i64,
    last_invite_at: i64,
    last_move_at: i64,
    last_put_at: i64,
    lock_sent_at: i64,
    chest_at: i64,
    zone_ask_at: i64,
    zone_sw_at: i64,
    zones_seen_ms: i64,
    sent_arrived: bool,
    sent_invited: bool,
    sent_lock: bool,
    sent_confirm: bool,
    zone_locked_sent: bool,
    bag_before: i32,
    planned_put_qty: i32,
    put_so_far: i32,
    put_cursor: usize,
    put_slots: Vec<i8>,
    zone_tries: i32,
}

impl Default for TradeEngine {
    fn default() -> Self {
        Self {
            active: None,
            sub: TradeSub::Idle,
            status: String::new(),
            assigned_at: 0,
            sub_entered_at: 0,
            panel_opened_at: 0,
            trade_closed_at: 0,
            arrived_meet_at: 0,
            last_invite_at: 0,
            last_move_at: 0,
            last_put_at: 0,
            lock_sent_at: 0,
            chest_at: 0,
            zone_ask_at: 0,
            zone_sw_at: 0,
            zones_seen_ms: 0,
            sent_arrived: false,
            sent_invited: false,
            sent_lock: false,
            sent_confirm: false,
            zone_locked_sent: false,
            bag_before: 0,
            planned_put_qty: 0,
            put_so_far: 0,
            put_cursor: 0,
            put_slots: Vec::new(),
            zone_tries: 0,
        }
    }
}

pub fn verify_partner_offer(
    expected_item: i16,
    bag_before: i32,
    max_stack: i32,
    items: &[(i16, i32)],
) -> Result<i32, String> {
    if items.is_empty() {
        return Err("Đối tác khóa rỗng".into());
    }
    let mut total = 0i32;
    for &(tid, qty) in items {
        if tid != expected_item {
            return Err(format!("Sai vật phẩm ({} != {})", tid, expected_item));
        }
        total += qty.max(1);
    }
    if total <= 0 {
        return Err("Số lượng = 0".into());
    }
    if bag_before + total > max_stack {
        return Err(format!("Vượt max_stack ({}+{}>{})", bag_before, total, max_stack));
    }
    Ok(total)
}

impl TradeEngine {
    pub fn is_active(&self) -> bool {
        self.active.is_some() && self.sub != TradeSub::Idle
    }

    pub fn fsm_tag(&self) -> &'static str {
        match self.sub {
            TradeSub::PrepHome => "PREP_HOME",
            TradeSub::NavMeetMap | TradeSub::FindOrJoinZone => "MEET_NAV",
            _ => "TRADE_EXEC",
        }
    }

    pub fn should_accept_invite(&mut self, inviter_id: i32, st: &SessionState) -> bool {
        let Some(a) = self.active.as_mut() else { return false; };
        if inviter_id <= 0 {
            return false;
        }
        if a.partner_char_id > 0 {
            return inviter_id == a.partner_char_id;
        }
        if !a.partner_char_name.is_empty() {
            if let Some(c) = st.others.iter().find(|o| o.char_id == inviter_id) {
                if c.name == a.partner_char_name {
                    a.partner_char_id = inviter_id;
                    return true;
                }
            }
        }
        false
    }

    pub fn assign(&mut self, a: TradeAssignment, now_ms: i64) {
        if let Some(cur) = self.active.as_mut() {
            if cur.session_id == a.session_id && self.sub != TradeSub::Idle {
                cur.meet_map_id = a.meet_map_id;
                cur.meet_zone_id = a.meet_zone_id;
                cur.is_zone_picker = a.is_zone_picker;
                if a.partner_char_id > 0 { cur.partner_char_id = a.partner_char_id; }
                if !a.partner_char_name.is_empty() { cur.partner_char_name = a.partner_char_name; }
                return;
            }
        }
        self.clear();
        let need_prep = a.pre_action == "store_cskb" || a.pre_action == "withdraw_maydo";
        let mmap = a.meet_map_id;
        self.active = Some(a);
        self.assigned_at = now_ms;
        if need_prep {
            self.set_sub(TradeSub::PrepHome, "Về nhà chuẩn bị rương".into(), now_ms);
        } else {
            self.set_sub(TradeSub::NavMeetMap, format!("Ra điểm hẹn M{}", mmap), now_ms);
        }
    }

    pub fn on_zone_update(&mut self, sid: &str, map_id: u16, zone_id: i8, cur_zone: i8, now_ms: i64) {
        let Some(a) = self.active.as_mut() else { return; };
        if !sid.is_empty() && sid != a.session_id { return; }
        if map_id == MAP_DAO_KAME || map_id == MAP_SIEU_THI {
            a.meet_map_id = map_id;
        }
        a.meet_zone_id = zone_id;
        self.zone_tries = 0;
        if self.sub == TradeSub::ApproachPartner && zone_id >= 0 && cur_zone != zone_id {
            self.set_sub(TradeSub::FindOrJoinZone, format!("Sang khu hẹn K{}", zone_id), now_ms);
        }
    }

    pub fn on_cancel(&mut self, sid: &str, reason: &str, st: &mut SessionState, pkts: &mut Vec<Packet>) {
        if let Some(a) = self.active.as_ref() {
            if !sid.is_empty() && sid != a.session_id { return; }
        } else {
            return;
        }
        if st.trade.open {
            pkts.push(tx::giaodich(3, -1, -1, -1));
            st.trade.open = false;
        }
        self.status = if reason.is_empty() { "Hủy theo lệnh QLTK".into() } else { reason.into() };
        self.clear();
    }

    pub fn tick(
        &mut self,
        st: &mut SessionState,
        profile: &FarmProfile,
        nav: &mut Navigator,
        graph: &Arc<MapGraph>,
        world: &Arc<SharedWorld>,
        now_ms: i64,
        pkts: &mut Vec<Packet>,
        out: &mut Vec<OutboundMsg>,
    ) {
        // Strict incoming trade invite gate
        if let Some(inv_id) = st.trade.pending_invite.take() {
            if self.should_accept_invite(inv_id, st) {
                pkts.push(tx::giaodich(1, inv_id, -1, -1));
            }
        }
        let Some(a) = self.active.clone() else { return; };

        if self.assigned_at > 0 && now_ms - self.assigned_at > (a.timeout_sec.max(30) as i64) * 1000 {
            self.abort(&format!("Quá hạn phiên GD ({}s)", a.timeout_sec), true, st, pkts, out);
            return;
        }

        // Detect trade panel open (RX action=1)
        if st.trade.open && self.panel_opened_at == 0 {
            if !self.should_accept_invite(st.trade.partner_id, st) {
                pkts.push(tx::giaodich(3, -1, -1, -1));
                st.trade.open = false;
                return;
            }
            self.panel_opened_at = now_ms;
            self.sent_lock = false;
            self.sent_confirm = false;
            self.put_so_far = 0;
            self.put_cursor = 0;
            self.bag_before = count_bag_item(st, a.item_id);
            out.push(OutboundMsg::trade_progress(&a.session_id, "accepted", 0, 0, 0, 0, ""));
            if a.is_giver() {
                self.planned_put_qty = a.qty.min(self.bag_before);
                if self.planned_put_qty <= 0 {
                    self.abort("Không đủ vật phẩm trong túi", true, st, pkts, out);
                    return;
                }
                self.put_slots = find_bag_slots(st, a.item_id);
                self.set_sub(TradeSub::PutItems, format!("Bỏ {} món ID {}", self.planned_put_qty, a.item_id), now_ms);
            } else {
                self.set_sub(TradeSub::WaitLockAndVerify, "Chờ đối tác khóa GD".into(), now_ms);
            }
        }

        // Detect trade close (RX action=7)
        if st.trade.closed_event && self.sub != TradeSub::VerifyingResult {
            st.trade.closed_event = false;
            self.trade_closed_at = now_ms;
            self.set_sub(TradeSub::VerifyingResult, "Xác minh số lượng sau GD".into(), now_ms);
        }

        if self.panel_opened_at > 0
            && matches!(self.sub, TradeSub::PutItems | TradeSub::WaitLockAndVerify | TradeSub::WaitComplete)
            && now_ms - self.panel_opened_at > 35_000
        {
            self.abort("Treo bảng GD quá 35s", true, st, pkts, out);
            return;
        }

        match self.sub {
            TradeSub::Idle => {}
            TradeSub::PrepHome => self.tick_prep_home(&a, st, profile, nav, graph, world, now_ms, pkts, out),
            TradeSub::NavMeetMap => {
                if st.map_id == a.meet_map_id {
                    nav.cancel();
                    self.arrived_meet_at = now_ms;
                    self.zone_locked_sent = false;
                    self.zone_tries = 0;
                    self.set_sub(TradeSub::FindOrJoinZone, format!("Vào khu hẹn M{}", a.meet_map_id), now_ms);
                } else {
                    if !nav.is_busy() || nav.target_map != Some(a.meet_map_id) {
                        nav.goto(a.meet_map_id, st.map_id);
                    }
                    pkts.extend(nav.tick(st, graph, world, now_ms));
                    self.status = format!("Bay tới điểm hẹn M{}", a.meet_map_id);
                }
            }
            TradeSub::FindOrJoinZone => self.tick_zone(&a, st, now_ms, pkts, out),
            TradeSub::ApproachPartner => self.tick_approach(&a, st, now_ms, pkts, out),
            TradeSub::PutItems => self.tick_put(&a, st, now_ms, pkts, out),
            TradeSub::WaitLockAndVerify => self.tick_lock_verify(&a, st, now_ms, pkts, out),
            TradeSub::WaitComplete => {
                if now_ms - self.sub_entered_at > 12_000 {
                    self.abort("Quá 12s chưa đóng GD", true, st, pkts, out);
                }
            }
            TradeSub::VerifyingResult => self.tick_verify(&a, st, profile, now_ms, out),
        }
    }

    fn tick_prep_home(
        &mut self,
        a: &TradeAssignment,
        st: &mut SessionState,
        profile: &FarmProfile,
        nav: &mut Navigator,
        graph: &Arc<MapGraph>,
        world: &Arc<SharedWorld>,
        now_ms: i64,
        pkts: &mut Vec<Packet>,
        out: &mut Vec<OutboundMsg>,
    ) {
        let home = 21 + st.gender.clamp(0, 2) as u16;
        if st.map_id != home {
            if !nav.is_busy() || nav.target_map != Some(home) {
                nav.goto(home, st.map_id);
            }
            pkts.extend(nav.tick(st, graph, world, now_ms));
            self.status = "Về nhà chuẩn bị rương".into();
            return;
        }
        if now_ms - self.chest_at < 650 { return; }
        self.chest_at = now_ms;
        if a.pre_action == "store_cskb" {
            let box_c = count_box_item(st, ITEM_CSKB);
            if let Some(slot) = find_first_bag_slot(st, ITEM_CSKB) {
                if box_c < a.max_stack {
                    pkts.push(tx::get_item(1, slot));
                    self.status = "Cất CSKB vào rương...".into();
                    return;
                }
            }
        } else if a.pre_action == "withdraw_maydo" {
            let bag_m = count_bag_item(st, ITEM_MAY_DO);
            if bag_m < a.qty {
                if let Some(slot) = find_first_box_slot(st, ITEM_MAY_DO) {
                    pkts.push(tx::get_item(0, slot));
                    self.status = "Rút Máy Dò từ rương...".into();
                    return;
                }
            }
        }
        out.push(OutboundMsg::inventory_synced(st, profile, false, &format!("prep_{}", a.pre_action)));
        self.set_sub(TradeSub::NavMeetMap, format!("Ra điểm hẹn M{}", a.meet_map_id), now_ms);
    }

    fn tick_zone(&mut self, a: &TradeAssignment, st: &SessionState, now_ms: i64, pkts: &mut Vec<Packet>, out: &mut Vec<OutboundMsg>) {
        if st.map_id != a.meet_map_id {
            self.set_sub(TradeSub::NavMeetMap, "Quay lại điểm hẹn".into(), now_ms);
            return;
        }
        if a.meet_zone_id >= 0 {
            if st.zone_id == a.meet_zone_id {
                self.set_sub(TradeSub::ApproachPartner, format!("Đợi đối tác ở K{}", st.zone_id), now_ms);
                return;
            }
            if self.zone_tries >= 4 {
                out.push(OutboundMsg::MeetZoneFailed {
                    session_id: a.session_id.clone(),
                    meet_map_id: a.meet_map_id,
                    meet_zone_id: a.meet_zone_id,
                    reason: format!("Không vào được K{}", a.meet_zone_id),
                });
                if let Some(act) = self.active.as_mut() { act.meet_zone_id = -1; }
                self.zone_tries = 0;
                return;
            }
            if now_ms - self.zone_sw_at >= 3000 {
                self.zone_sw_at = now_ms;
                self.zone_tries += 1;
                pkts.push(tx::request_change_zone(a.meet_zone_id));
            }
            self.status = format!("Vào khu hẹn K{}", a.meet_zone_id);
            return;
        }
        if !a.is_zone_picker && now_ms - self.arrived_meet_at < 4500 {
            self.status = "Chờ đối tác chốt khu...".into();
            return;
        }
        if st.zone_id >= 2 && st.count_other_players() <= 2 {
            self.lock_meet_zone(st, now_ms, out);
            return;
        }
        if st.zones_updated_ms > self.zones_seen_ms && !st.zones.is_empty() {
            self.zones_seen_ms = st.zones_updated_ms;
            let best = st.zones.iter()
                .filter(|z| z.zone_id >= 2 && (z.max_players <= 0 || z.num_players < z.max_players - 1))
                .min_by_key(|z| z.num_players)
                .map(|z| z.zone_id);
            if let Some(bz) = best {
                if bz != st.zone_id {
                    pkts.push(tx::request_change_zone(bz));
                    return;
                }
                self.lock_meet_zone(st, now_ms, out);
                return;
            }
        }
        if now_ms - self.zone_ask_at >= 4000 {
            self.zone_ask_at = now_ms;
            pkts.push(tx::open_ui_zone());
        }
        self.status = "Tìm khu vắng điểm hẹn...".into();
    }

    fn lock_meet_zone(&mut self, st: &SessionState, now_ms: i64, out: &mut Vec<OutboundMsg>) {
        if let Some(act) = self.active.as_mut() {
            act.meet_zone_id = st.zone_id;
            if !self.zone_locked_sent {
                self.zone_locked_sent = true;
                out.push(OutboundMsg::MeetZoneLocked {
                    session_id: act.session_id.clone(),
                    meet_map_id: st.map_id,
                    meet_zone_id: st.zone_id,
                    zone_players: st.others.len() + 1,
                    zone_max: 15,
                });
            }
        }
        self.set_sub(TradeSub::ApproachPartner, format!("Chốt khu K{}", st.zone_id), now_ms);
    }

    fn tick_approach(&mut self, a: &TradeAssignment, st: &mut SessionState, now_ms: i64, pkts: &mut Vec<Packet>, out: &mut Vec<OutboundMsg>) {
        if st.map_id != a.meet_map_id {
            self.set_sub(TradeSub::NavMeetMap, "Quay lại điểm hẹn".into(), now_ms);
            return;
        }
        if a.meet_zone_id >= 0 && st.zone_id != a.meet_zone_id {
            self.set_sub(TradeSub::FindOrJoinZone, format!("Vào K{}", a.meet_zone_id), now_ms);
            return;
        }
        let partner = st.others.iter().find(|c| {
            (a.partner_char_id > 0 && c.char_id == a.partner_char_id)
                || (!a.partner_char_name.is_empty() && c.name == a.partner_char_name)
        }).cloned();
        let Some(p) = partner else {
            self.status = format!("Đợi {} K{}", if a.partner_char_name.is_empty() { "đối tác" } else { &a.partner_char_name }, st.zone_id);
            return;
        };
        if let Some(act) = self.active.as_mut() {
            if act.partner_char_id <= 0 { act.partner_char_id = p.char_id; }
        }
        if !self.sent_arrived {
            self.sent_arrived = true;
            out.push(OutboundMsg::trade_progress(&a.session_id, "arrived", 0, 0, 0, 0, ""));
        }
        if (st.cx - p.x).abs() > 35 || (st.cy - p.y).abs() > 35 {
            if now_ms - self.last_move_at >= 700 {
                self.last_move_at = now_ms;
                st.cx = p.x;
                st.cy = p.y;
                pkts.push(tx::char_move(false, p.x, Some(p.y)));
            }
            self.status = format!("Áp sát {}", p.name);
            return;
        }
        if a.is_giver() {
            if now_ms - self.last_invite_at >= 2500 {
                self.last_invite_at = now_ms;
                pkts.push(tx::giaodich(0, p.char_id, -1, -1));
                if !self.sent_invited {
                    self.sent_invited = true;
                    out.push(OutboundMsg::trade_progress(&a.session_id, "invited", 0, 0, 0, 0, ""));
                }
            }
            self.status = format!("Mời GD {}", p.name);
        } else {
            self.status = format!("Chờ {} mời GD", p.name);
        }
    }

    fn tick_put(&mut self, a: &TradeAssignment, st: &mut SessionState, now_ms: i64, pkts: &mut Vec<Packet>, out: &mut Vec<OutboundMsg>) {
        if !st.trade.open {
            if now_ms - self.panel_opened_at > 3000 { self.abort("Bảng GD đóng bất ngờ", true, st, pkts, out); }
            return;
        }
        let remain = self.planned_put_qty - self.put_so_far;
        if remain <= 0 || self.put_cursor >= self.put_slots.len() {
            out.push(OutboundMsg::trade_progress(&a.session_id, "items_put", self.put_so_far, 0, 0, 0, ""));
            self.set_sub(TradeSub::WaitLockAndVerify, format!("Đã bỏ {} món -> Khóa GD", self.put_so_far), now_ms);
            return;
        }
        if now_ms - self.last_put_at < 350 { return; }
        let idx = self.put_slots[self.put_cursor] as usize;
        self.put_cursor += 1;
        if let Some(Some(it)) = st.bag.get(idx) {
            if it.template_id == a.item_id && it.quantity > 0 {
                let qty = it.quantity.min(remain);
                self.last_put_at = now_ms;
                self.put_so_far += qty;
                pkts.push(tx::giaodich(2, -1, it.index_ui, qty));
                self.status = format!("Bỏ {}/{}", self.put_so_far, self.planned_put_qty);
            }
        }
    }

    fn tick_lock_verify(&mut self, a: &TradeAssignment, st: &mut SessionState, now_ms: i64, pkts: &mut Vec<Packet>, out: &mut Vec<OutboundMsg>) {
        if !st.trade.open {
            if now_ms - self.panel_opened_at > 3000 { self.abort("Bảng GD đóng trước khóa", true, st, pkts, out); }
            return;
        }
        if !self.sent_lock {
            if now_ms - self.sub_entered_at < 350 { return; }
            self.sent_lock = true;
            self.lock_sent_at = now_ms;
            pkts.push(tx::giaodich(5, -1, -1, -1));
            out.push(OutboundMsg::trade_progress(&a.session_id, "locked", self.put_so_far, 0, 0, 0, ""));
            self.status = "Đã khóa GD — chờ đối tác".into();
            return;
        }
        if !st.trade.friend_locked { return; }
        if !self.sent_confirm && now_ms - self.lock_sent_at >= 300 {
            if !a.is_giver() {
                if let Err(err) = verify_partner_offer(a.item_id, self.bag_before, a.max_stack, &st.trade.friend_items) {
                    self.abort(&err, true, st, pkts, out);
                    return;
                }
            }
            self.sent_confirm = true;
            pkts.push(tx::giaodich(7, -1, -1, -1));
            out.push(OutboundMsg::trade_progress(&a.session_id, "confirmed", self.put_so_far, 0, 0, 0, ""));
            self.set_sub(TradeSub::WaitComplete, "Đã xác nhận GD".into(), now_ms);
        }
    }

    fn tick_verify(&mut self, a: &TradeAssignment, st: &SessionState, profile: &FarmProfile, now_ms: i64, out: &mut Vec<OutboundMsg>) {
        let bag_after = count_bag_item(st, a.item_id);
        let box_after = count_box_item(st, a.item_id);
        let delta = (bag_after - self.bag_before).abs();
        let min_w = if a.is_giver() { 400 } else { 1100 };
        let max_w = if a.is_giver() { 1400 } else { 1800 };
        if now_ms - self.trade_closed_at < min_w { return; }
        if delta == 0 && now_ms - self.trade_closed_at < max_w { return; }
        if delta > 0 {
            out.push(OutboundMsg::trade_progress(
                &a.session_id,
                "completed",
                delta,
                if a.is_giver() { bag_after } else { 0 },
                if a.is_giver() { 0 } else { bag_after },
                if a.is_giver() { 0 } else { box_after },
                "Hoàn tất GD",
            ));
            out.push(OutboundMsg::inventory_synced(st, profile, false, "trade_completed"));
            self.status = format!("GD xong ({})", delta);
        } else {
            out.push(OutboundMsg::trade_progress(&a.session_id, "cancelled", 0, 0, 0, 0, "Không đổi tồn kho sau GD"));
        }
        self.clear();
    }

    fn abort(&mut self, reason: &str, notify: bool, st: &mut SessionState, pkts: &mut Vec<Packet>, out: &mut Vec<OutboundMsg>) {
        let sid = self.active.as_ref().map(|a| a.session_id.clone()).unwrap_or_default();
        if st.trade.open {
            pkts.push(tx::giaodich(3, -1, -1, -1));
            st.trade.open = false;
        }
        if notify && !sid.is_empty() {
            out.push(OutboundMsg::trade_progress(&sid, "cancelled", 0, 0, 0, 0, reason));
        }
        self.status = reason.into();
        self.clear();
    }

    fn set_sub(&mut self, next: TradeSub, status: String, now_ms: i64) {
        self.sub = next;
        self.sub_entered_at = now_ms;
        self.status = status;
    }

    fn clear(&mut self) {
        self.active = None;
        self.sub = TradeSub::Idle;
        self.assigned_at = 0;
        self.panel_opened_at = 0;
        self.trade_closed_at = 0;
        self.sent_arrived = false;
        self.sent_invited = false;
        self.sent_lock = false;
        self.sent_confirm = false;
        self.zone_locked_sent = false;
        self.put_slots.clear();
    }
}
