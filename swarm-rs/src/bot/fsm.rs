use std::collections::HashMap;
use std::sync::Arc;

use crate::bot::profile::{
    is_future_map, is_tdlt_item, FarmProfile, TradeAssignment, ICON_MAY_DO_BUFF, ICON_TDLT_BUFF,
    ITEM_CSKB, ITEM_MAY_DO, MAP_DAO_KAME, NPC_SANTA,
};
use crate::bot::trade::TradeEngine;
use crate::proto::codec::Packet;
use crate::proto::tx;
use crate::state::SessionState;
use crate::text::fold_vi;
use crate::world::graph::MapGraph;
use crate::world::shared::{SharedWorld, SkillMeta};
use crate::world::xmap::{teleport_to, Navigator};

const BASIC_ATTACK_SKILLS: [i8; 8] = [0, 2, 4, 1, 3, 5, 9, 17];

#[derive(Clone, Debug)]
pub struct BotEvent {
    pub kind: String,
    pub message: String,
}

#[derive(Clone, Debug)]
pub enum OutboundMsg {
    Event(BotEvent),
    TradeRequest {
        kind: String,
        need_deposit_cskb: bool,
        need_refill_maydo: bool,
        char_id: i32,
        char_name: String,
        bag_cskb: i32,
        bag_maydo: i32,
        bag_free: usize,
    },
    MeetZoneLocked {
        session_id: String,
        meet_map_id: u16,
        meet_zone_id: i8,
        zone_players: usize,
        zone_max: i32,
    },
    MeetZoneFailed {
        session_id: String,
        meet_map_id: u16,
        meet_zone_id: i8,
        reason: String,
    },
    TradeProgress {
        session_id: String,
        stage: String,
        actual_qty: i32,
        giver_after_bag: i32,
        receiver_after_bag: i32,
        receiver_after_box: i32,
        reason: String,
    },
    InventorySynced {
        char_id: i32,
        char_name: String,
        bag_cskb: i32,
        box_cskb: i32,
        bag_maydo: i32,
        box_maydo: i32,
        bag_free: usize,
        box_free: usize,
        storage_full: bool,
        supplier_empty: bool,
        ready_to_sleep: bool,
        reason: String,
    },
}

impl OutboundMsg {
    pub fn trade_progress(sid: &str, stage: &str, qty: i32, gb: i32, rb: i32, rx: i32, reason: &str) -> Self {
        Self::TradeProgress {
            session_id: sid.into(),
            stage: stage.into(),
            actual_qty: qty,
            giver_after_bag: gb,
            receiver_after_bag: rb,
            receiver_after_box: rx,
            reason: reason.into(),
        }
    }

    pub fn inventory_synced(st: &SessionState, p: &FarmProfile, ready_to_sleep: bool, reason: &str) -> Self {
        let bag_c = count_bag_item(st, ITEM_CSKB);
        let box_c = count_box_item(st, ITEM_CSKB);
        let bag_m = count_bag_item(st, ITEM_MAY_DO);
        let box_m = count_box_item(st, ITEM_MAY_DO);
        let bag_f = st.free_bag_slots();
        let box_f = st.box_items.iter().filter(|s| s.is_none()).count();
        let ms = p.settings.max_stack.max(1);
        let storage_full = p.normalized_role() == "storage"
            && (bag_c + box_c >= ms * 2 || (box_c >= ms && bag_f == 0 && bag_c >= ms));
        let supplier_empty = p.normalized_role() == "supplier" && bag_m == 0 && box_m == 0;
        Self::InventorySynced {
            char_id: st.char_id,
            char_name: st.char_name.clone(),
            bag_cskb: bag_c,
            box_cskb: box_c,
            bag_maydo: bag_m,
            box_maydo: box_m,
            bag_free: bag_f,
            box_free: box_f,
            storage_full,
            supplier_empty,
            ready_to_sleep,
            reason: reason.into(),
        }
    }
}

#[derive(Clone, Copy, PartialEq, Eq)]
enum HelperPost {
    IdleAwake,
    WaitNextTrade,
    PostStore,
    SleepOff,
}

pub struct BotFsm {
    pub profile: FarmProfile,
    pub account_id: String,
    pub server_host: String,
    pub active_proxy_label: String,
    pub fsm_state: String,
    pub status_text: String,
    pub paused: bool,
    pub should_exit: bool,
    pub nav: Navigator,
    pub trade: TradeEngine,
    pub pending_outbound: Vec<OutboundMsg>,

    synced_after_login: bool,
    had_trade: bool,
    helper_post: HelperPost,
    helper_post_at: i64,
    sleep_synced: bool,
    farmer_wait_next: bool,
    farmer_wait_at: i64,
    pending_sync_inv: bool,
    pending_zone_switch: Option<Option<i8>>,
    waiting_quiet_zone: bool,
    zones_seen_ms: i64,
    mob_track_id: Option<u8>,
    mob_track_hp: i64,
    mob_stale_hits: u8,
    mob_ignore_until: HashMap<u8, i64>,
    captcha_queue: Vec<char>,
    captcha_char_at: i64,
    dead_at: i64,
    bean_at: i64,
    maydo_at: i64,
    tdlt_at: i64,
    pick_at: i64,
    atk_at: i64,
    move_at: i64,
    trade_req_at: i64,
    chest_at: i64,
    zone_sw_at: i64,
    nudge_at: i64,
    nudge_dir: i16,
    santa_at: i64,
}

impl BotFsm {
    pub fn new(profile: FarmProfile) -> Self {
        Self {
            profile,
            account_id: String::new(),
            server_host: String::new(),
            active_proxy_label: String::new(),
            fsm_state: "INIT_SYNC".into(),
            status_text: "Khởi động Auto Up CSKB".into(),
            paused: false,
            should_exit: false,
            nav: Navigator::default(),
            trade: TradeEngine::default(),
            pending_outbound: Vec::new(),
            synced_after_login: false,
            had_trade: false,
            helper_post: HelperPost::IdleAwake,
            helper_post_at: 0,
            sleep_synced: false,
            farmer_wait_next: false,
            farmer_wait_at: 0,
            pending_sync_inv: false,
            pending_zone_switch: None,
            waiting_quiet_zone: false,
            zones_seen_ms: 0,
            mob_track_id: None,
            mob_track_hp: 0,
            mob_stale_hits: 0,
            mob_ignore_until: HashMap::new(),
            captcha_queue: Vec::new(),
            captcha_char_at: 0,
            dead_at: 0,
            bean_at: 0,
            maydo_at: 0,
            tdlt_at: 0,
            pick_at: 0,
            atk_at: 0,
            move_at: 0,
            trade_req_at: 0,
            chest_at: 0,
            zone_sw_at: 0,
            nudge_at: 0,
            nudge_dir: 1,
            santa_at: 0,
        }
    }

    pub fn set_state(&mut self, fsm: &str, status: &str) {
        self.fsm_state = fsm.into();
        self.status_text = status.into();
    }

    pub fn apply_profile(&mut self, p: FarmProfile) {
        self.profile = p;
    }

    pub fn assign_trade(&mut self, a: TradeAssignment, now_ms: i64) {
        self.helper_post = HelperPost::IdleAwake;
        self.sleep_synced = false;
        self.farmer_wait_next = false;
        self.trade.assign(a, now_ms);
    }

    pub fn handle_post_trade(&mut self, action: &str, now_ms: i64) {
        match action.trim().to_ascii_lowercase().as_str() {
            "store_and_sleep" => {
                self.helper_post = HelperPost::PostStore;
                self.helper_post_at = now_ms;
                self.sleep_synced = false;
                self.set_state("POST_STORE", "Về nhà cất CSKB rồi ngủ đông");
            }
            "sleep" | "sleep_now" => {
                self.helper_post = HelperPost::SleepOff;
                self.helper_post_at = now_ms;
                self.sleep_synced = false;
                self.set_state("SLEEP_OFF", "Chuẩn bị ngủ đông");
            }
            "stay_for_next" | "wait_next_trade" => {
                self.helper_post = HelperPost::WaitNextTrade;
                self.helper_post_at = now_ms;
                self.farmer_wait_next = true;
                self.farmer_wait_at = now_ms;
                self.set_state("TRADE_WAIT", "Chờ phiên GD kế tiếp");
            }
            "return_farm" => {
                self.farmer_wait_next = false;
                self.helper_post = HelperPost::IdleAwake;
                self.set_state("FARM_NAV", "Quay về Tương Lai farm tiếp");
            }
            _ => {}
        }
    }

    pub fn request_sync_inventory(&mut self) { self.pending_sync_inv = true; }

    pub fn request_switch_zone(&mut self, zone: Option<i8>, avoid: Vec<i8>) {
        if !avoid.is_empty() { self.profile.avoid_farm_zones = avoid; }
        self.pending_zone_switch = Some(zone);
    }

    pub fn submit_captcha_answer(&mut self, ans: String) {
        self.captcha_queue = ans.trim().chars().collect();
    }

    pub fn tick(
        &mut self,
        st: &mut SessionState,
        world: &Arc<SharedWorld>,
        graph: &Arc<MapGraph>,
        now_ms: i64,
    ) -> Vec<Packet> {
        let mut pkts = Vec::new();
        if !st.in_world() {
            self.set_state("INIT_SYNC", "Đang vào game...");
            return pkts;
        }
        if st.transport_pending {
            let rem = ((st.transport_ready_at_ms - now_ms).max(0) + 999) / 1000;
            self.set_state("FARM_NAV", &format!("Đang bay tàu vũ trụ ({}s)...", rem));
            return pkts;
        }
        if st.is_loading_map {
            return pkts;
        }
        if !self.synced_after_login {
            self.synced_after_login = true;
            self.pending_outbound.push(OutboundMsg::inventory_synced(st, &self.profile, false, "login_init"));
        }
        if self.pending_sync_inv {
            self.pending_sync_inv = false;
            self.pending_outbound.push(OutboundMsg::inventory_synced(st, &self.profile, false, "manual_sync"));
        }
        if !self.captcha_queue.is_empty() && now_ms - self.captcha_char_at >= 160 {
            self.captcha_char_at = now_ms;
            let ch = self.captcha_queue.remove(0);
            pkts.push(tx::mob_captcha_char(ch));
        }
        if self.paused {
            self.set_state("PAUSED", "Đã tạm dừng");
            return pkts;
        }
        if let Some(req) = self.pending_zone_switch.take() {
            if let Some(z) = req {
                pkts.push(tx::request_change_zone(z));
            } else {
                pkts.push(tx::open_ui_zone());
                self.waiting_quiet_zone = true;
                self.zones_seen_ms = st.zones_updated_ms;
            }
        } else if !self.trade.is_active() && self.waiting_quiet_zone && st.zones_updated_ms > self.zones_seen_ms {
            self.waiting_quiet_zone = false;
            self.zones_seen_ms = st.zones_updated_ms;
            if let Some(best) = st.zones.iter()
                .filter(|z| z.zone_id >= 2 && z.zone_id != st.zone_id && !self.profile.avoid_farm_zones.contains(&z.zone_id) && (z.max_players <= 0 || z.num_players < z.max_players))
                .min_by_key(|z| z.num_players)
                .map(|z| z.zone_id)
            {
                pkts.push(tx::request_change_zone(best));
            }
        }

        if self.trade.is_active() {
            self.had_trade = true;
            self.trade.tick(st, &self.profile, &mut self.nav, graph, world, now_ms, &mut pkts, &mut self.pending_outbound);
            self.fsm_state = self.trade.fsm_tag().into();
            self.status_text = self.trade.status.clone();
            return pkts;
        }
        // Reject stray invites while idle (strict partner lock)
        st.trade.pending_invite = None;

        if self.had_trade {
            self.had_trade = false;
            if self.profile.normalized_role() == "farmer" {
                self.farmer_wait_next = true;
                self.farmer_wait_at = now_ms;
            }
        }

        match self.profile.normalized_role() {
            "storage" => self.tick_storage(st, world, graph, now_ms, &mut pkts),
            "supplier" => self.tick_supplier(st, now_ms),
            _ => self.tick_farmer(st, world, graph, now_ms, &mut pkts),
        }
        pkts
    }

    fn tick_storage(&mut self, st: &mut SessionState, world: &Arc<SharedWorld>, graph: &Arc<MapGraph>, now_ms: i64, pkts: &mut Vec<Packet>) {
        match self.helper_post {
            HelperPost::PostStore => {
                let home = 21 + st.gender.clamp(0, 2) as u16;
                if now_ms - self.helper_post_at > 50_000 {
                    self.enter_sleep(st, now_ms, "post_store_timeout");
                    return;
                }
                if st.map_id != home {
                    if !self.nav.is_busy() || self.nav.target_map != Some(home) {
                        self.nav.goto(home, st.map_id);
                    }
                    pkts.extend(self.nav.tick(st, graph, world, now_ms));
                    self.set_state("POST_STORE", "Về nhà cất CSKB");
                    return;
                }
                if now_ms - self.chest_at >= 650 {
                    self.chest_at = now_ms;
                    let box_c = count_box_item(st, ITEM_CSKB);
                    if let Some(slot) = find_first_bag_slot(st, ITEM_CSKB) {
                        if box_c < self.profile.settings.max_stack {
                            pkts.push(tx::get_item(1, slot));
                            self.set_state("POST_STORE", "Cất CSKB vào rương...");
                            return;
                        }
                    }
                    self.enter_sleep(st, now_ms, "post_store_done");
                }
            }
            HelperPost::SleepOff => self.tick_sleep_off(st, now_ms),
            HelperPost::WaitNextTrade => self.set_state("TRADE_WAIT", "Chờ đơn gom hàng kế tiếp..."),
            HelperPost::IdleAwake => self.set_state("INIT_SYNC", "Acc Chứa sẵn sàng — chờ lệnh QLTK"),
        }
    }

    fn tick_supplier(&mut self, st: &SessionState, now_ms: i64) {
        match self.helper_post {
            HelperPost::SleepOff | HelperPost::PostStore => self.tick_sleep_off(st, now_ms),
            HelperPost::WaitNextTrade => self.set_state("TRADE_WAIT", "Chờ đơn bơm Máy Dò kế tiếp..."),
            HelperPost::IdleAwake => self.set_state("INIT_SYNC", "Acc Bơm sẵn sàng — chờ lệnh QLTK"),
        }
    }

    fn enter_sleep(&mut self, st: &SessionState, now_ms: i64, reason: &str) {
        self.helper_post = HelperPost::SleepOff;
        self.helper_post_at = now_ms;
        self.sleep_synced = true;
        self.pending_outbound.push(OutboundMsg::inventory_synced(st, &self.profile, true, reason));
        self.set_state("SLEEP_OFF", "Đã đồng bộ kho — chuẩn bị ngủ đông");
    }

    fn tick_sleep_off(&mut self, st: &SessionState, now_ms: i64) {
        if !self.sleep_synced {
            self.sleep_synced = true;
            self.pending_outbound.push(OutboundMsg::inventory_synced(st, &self.profile, true, "sleep_ready"));
        }
        self.set_state("SLEEP_OFF", "Ngủ đông chờ gọi");
        if now_ms - self.helper_post_at >= 3500 {
            self.should_exit = true;
        }
    }

    fn tick_farmer(&mut self, st: &mut SessionState, world: &Arc<SharedWorld>, graph: &Arc<MapGraph>, now_ms: i64, pkts: &mut Vec<Packet>) {
        if self.farmer_wait_next {
            if now_ms - self.farmer_wait_at < 4500 {
                self.set_state("TRADE_WAIT", "Chờ chỉ đạo sau GD...");
                return;
            }
            self.farmer_wait_next = false;
        }
        if st.is_die || st.hp <= 0 {
            self.set_state("DEAD", "Chết — về nhà hồi phục");
            if now_ms - self.dead_at >= 1500 {
                self.dead_at = now_ms;
                pkts.push(tx::return_town_from_dead());
            }
            return;
        }
        if (st.hp_percent() <= self.profile.settings.eat_bean_hp_pct || st.mp_percent() <= self.profile.settings.eat_bean_mp_pct)
            && now_ms - self.bean_at >= 1500
        {
            if let Some(tid) = st.find_bean_template_id(world) {
                self.bean_at = now_ms;
                pkts.push(tx::use_item(0, 1, -1, tid));
            }
        }

        let bag_c = count_bag_item(st, ITEM_CSKB);
        let bag_m = count_bag_item(st, ITEM_MAY_DO);
        let need_dep = self.profile.settings.cskb_deposit_trigger > 0 && bag_c >= self.profile.settings.cskb_deposit_trigger;
        let need_ref = bag_m <= self.profile.settings.maydo_refill_trigger;
        if (need_dep || need_ref) && now_ms - self.trade_req_at >= 15_000 {
            self.trade_req_at = now_ms;
            self.pending_outbound.push(OutboundMsg::TradeRequest {
                kind: if need_dep { "deposit_cskb" } else { "refill_maydo" }.into(),
                need_deposit_cskb: need_dep,
                need_refill_maydo: need_ref,
                char_id: st.char_id,
                char_name: st.char_name.clone(),
                bag_cskb: bag_c,
                bag_maydo: bag_m,
                bag_free: st.free_bag_slots(),
            });
        }
        if bag_c >= self.profile.settings.max_stack {
            self.set_state("TRADE_WAIT", &format!("Đầy {}/{} CSKB — chờ Acc Chứa", bag_c, self.profile.settings.max_stack));
            return;
        }

        let has_tdlt_buff = st.has_item_time(ICON_TDLT_BUFF, now_ms);
        let tdlt_slot = find_tdlt_slot(st);
        if self.profile.settings.auto_buy_tdlt && !has_tdlt_buff && tdlt_slot.is_none() && st.luong >= 10 && st.free_bag_slots() > 0 {
            self.tick_santa_tdlt(st, world, graph, now_ms, pkts);
            return;
        }

        let target_map = self.profile.effective_farm_map();
        if st.map_id != target_map {
            if !self.nav.is_busy() || self.nav.target_map != Some(target_map) {
                self.nav.goto(target_map, st.map_id);
            }
            pkts.extend(self.nav.tick(st, graph, world, now_ms));
            self.set_state("FARM_NAV", &format!("Bay tới Tương Lai M{}", target_map));
            return;
        }
        let want_z = self.profile.effective_farm_zone();
        if want_z >= 0 && st.zone_id != want_z && now_ms - self.zone_sw_at >= 3500 {
            self.zone_sw_at = now_ms;
            pkts.push(tx::request_change_zone(want_z));
            self.set_state("FARM_NAV", &format!("Vào khu K{}", want_z));
            return;
        }
        if want_z < 0 && now_ms - self.zone_sw_at >= 5000
            && st.others.iter().any(|c| c.char_id < 0 && !c.is_die && c.hp > 0 && c.type_pk == 5)
        {
            self.zone_sw_at = now_ms;
            self.waiting_quiet_zone = true;
            self.zones_seen_ms = st.zones_updated_ms;
            pkts.push(tx::open_ui_zone());
            self.set_state("FARM_NAV", "Có Boss -> đổi khu vắng");
            return;
        }
        if is_future_map(st.map_id) {
            let has_md = st.has_item_time(ICON_MAY_DO_BUFF, now_ms);
            if !has_md && bag_m > 0 && now_ms - self.maydo_at >= 3200 {
                if let Some(slot) = find_first_bag_slot(st, ITEM_MAY_DO) {
                    self.maydo_at = now_ms;
                    pkts.push(tx::use_item(0, 1, slot, -1));
                }
            }
            if self.profile.settings.pause_when_no_maydo && bag_m <= 0 && !has_md {
                self.set_state("TRADE_WAIT", "Hết Máy Dò & hết buff — chờ Acc Bơm");
                return;
            }
        }
        if (self.profile.settings.use_tdlt_if_have || self.profile.settings.auto_buy_tdlt) && !has_tdlt_buff && now_ms - self.tdlt_at >= 5000 {
            if let Some(slot) = tdlt_slot {
                self.tdlt_at = now_ms;
                pkts.push(tx::use_item(0, 1, slot, -1));
            }
        }

        // Priority 1: Pick CSKB (380) via bounded BFS teleport
        if let Some(it) = st.items.iter()
            .filter(|i| i.template_id == ITEM_CSKB && (i.player_id == -1 || i.player_id == st.char_id))
            .min_by_key(|i| (st.cx - i.x).abs() + (st.cy - i.y).abs())
            .cloned()
        {
            if (st.cx - it.x).abs() > 55 || (st.cy - it.y).abs() > 55 {
                if now_ms - self.move_at >= 165 {
                    self.move_at = now_ms;
                    teleport_to(st, it.x, it.y, true, pkts);
                }
            } else if now_ms - self.pick_at >= 280 {
                self.pick_at = now_ms;
                pkts.push(tx::pick_item(it.item_map_id));
            }
            self.set_state("FARM_GRIND", &format!("Nhặt CSKB (380) · K{}", st.zone_id));
            return;
        }

        // Priority 2: Attack Future mob with skill selection, tight melee range, BFS move & stale watchdog
        let skip_super = self.profile.settings.skip_super_mob;
        if let Some(m) = st.mobs.iter()
            .filter(|m| !m.is_die && m.hp > 0 && m.status != 0 && m.status != 1
                && (!skip_super || m.level_boss <= 0)
                && self.mob_ignore_until.get(&m.mob_id).copied().unwrap_or(0) <= now_ms)
            .min_by_key(|m| (st.cx - m.x).abs() + (st.cy - m.y).abs())
            .cloned()
        {
            let sk_opt = pick_ready_skill(st, world, now_ms);
            let (rx, ry) = sk_opt
                .as_ref()
                .map(|s| ((s.dx - 8).clamp(32, 96), (s.dy - 8).clamp(32, 72)))
                .unwrap_or((48, 48));
            if (st.cx - m.x).abs() > rx || (st.cy - m.y).abs() > ry {
                if now_ms - self.move_at >= 165 {
                    self.move_at = now_ms;
                    let floor_y = st.map_grid.as_ref().map(|g| g.find_floor_y(&st.tile_types, m.x, m.y)).unwrap_or(m.y);
                    let snap = floor_y > 0 && (floor_y - m.y).abs() <= 24;
                    teleport_to(st, m.x, m.y, snap, pkts);
                }
            } else if let Some(sk) = sk_opt {
                if now_ms - self.atk_at >= 200 {
                    if self.mob_track_id == Some(m.mob_id) {
                        if m.hp < self.mob_track_hp {
                            self.mob_track_hp = m.hp;
                            self.mob_stale_hits = 0;
                        } else {
                            self.mob_stale_hits = self.mob_stale_hits.saturating_add(1);
                            if self.mob_stale_hits == 4 {
                                st.selected_skill_tpl = -1;
                                teleport_to(st, m.x, m.y, false, pkts);
                            } else if self.mob_stale_hits >= 10 {
                                self.mob_ignore_until.insert(m.mob_id, now_ms + 8000);
                                self.mob_track_id = None;
                                self.mob_stale_hits = 0;
                                return;
                            }
                        }
                    } else {
                        self.mob_track_id = Some(m.mob_id);
                        self.mob_track_hp = m.hp;
                        self.mob_stale_hits = 0;
                    }
                    let tpl = sk.template_id as i16;
                    if st.selected_skill_tpl != tpl {
                        st.selected_skill_tpl = tpl;
                        pkts.push(tx::select_skill(tpl));
                    }
                    st.skill_last_use_ms.insert(sk.skill_id, now_ms);
                    self.atk_at = now_ms;
                    let dir = if m.x >= st.cx { 1 } else { -1 };
                    pkts.push(tx::attack_mob(m.mob_id, dir));
                    st.total_hits += 1;
                }
            }
            self.set_state("FARM_GRIND", &format!("Farm Tương Lai M{} K{} · CSKB {}", st.map_id, st.zone_id, bag_c));
        } else {
            if self.profile.settings.anti_afk_mode == "nudge" && now_ms - self.nudge_at >= 10_000 {
                self.nudge_at = now_ms;
                self.nudge_dir = -self.nudge_dir;
                let nx = (st.cx + self.nudge_dir * 24).max(30);
                teleport_to(st, nx, st.cy, true, pkts);
            }
            self.set_state("FARM_GRIND", &format!("Chờ quái M{} K{}", st.map_id, st.zone_id));
        }
    }

    fn tick_santa_tdlt(&mut self, st: &mut SessionState, world: &Arc<SharedWorld>, graph: &Arc<MapGraph>, now_ms: i64, pkts: &mut Vec<Packet>) {
        if st.map_id != MAP_DAO_KAME {
            if !self.nav.is_busy() || self.nav.target_map != Some(MAP_DAO_KAME) {
                self.nav.goto(MAP_DAO_KAME, st.map_id);
            }
            pkts.extend(self.nav.tick(st, graph, world, now_ms));
            self.set_state("BUY_TDLT", "Qua Đảo Kame mua TĐLT");
            return;
        }
        if let Some(s) = st.npcs.iter().find(|n| n.template_id as i16 == NPC_SANTA).cloned() {
            if (st.cx - s.x).abs() > 40 || (st.cy - s.y).abs() > 55 {
                if now_ms - self.move_at >= 180 {
                    self.move_at = now_ms;
                    teleport_to(st, s.x, s.y, true, pkts);
                }
                self.set_state("BUY_TDLT", "Lại gần Santa");
                return;
            }
        }
        if now_ms - self.santa_at >= 1400 {
            self.santa_at = now_ms;
            if st.shop_open {
                pkts.push(tx::buy_item(3, self.profile.settings.tdlt_item_id, 0));
            } else if let Some(menu) = st.menu.take() {
                let sel = menu.options.iter().position(|o| {
                    let f = fold_vi(o);
                    f.contains("cuahang") || f.contains("shop")
                }).unwrap_or(0) as i8;
                pkts.push(if menu.use_cmd22 {
                    tx::menu(menu.npc_id as i8, sel, 0)
                } else {
                    tx::confirm_menu(NPC_SANTA, sel)
                });
            } else {
                st.last_opened_npc_id = NPC_SANTA;
                pkts.push(tx::open_menu(NPC_SANTA));
            }
        }
        self.set_state("BUY_TDLT", "Mua TĐLT tại Santa");
    }
}

fn pick_ready_skill(st: &SessionState, world: &Arc<SharedWorld>, now_ms: i64) -> Option<SkillMeta> {
    let meta = world.meta.read().ok()?;
    let is_ready = |s: &SkillMeta| -> bool {
        let last = st.skill_last_use_ms.get(&s.skill_id).copied().unwrap_or(0);
        if now_ms - last < (s.cooldown_ms as i64).max(150) {
            return false;
        }
        let need_mp = if s.mana_use_type == 1 {
            (st.mp_max * (s.mana_use as i64)) / 100
        } else {
            s.mana_use as i64
        };
        st.mp >= need_mp
    };
    for &want_tpl in &BASIC_ATTACK_SKILLS {
        for &sid in &st.skill_ids {
            if let Some(s) = meta.skills.get(&sid) {
                if s.template_id == want_tpl && is_ready(s) {
                    return Some(s.clone());
                }
            }
        }
    }
    for &sid in &st.skill_ids {
        if let Some(s) = meta.skills.get(&sid) {
            if s.skill_type == 1 && is_ready(s) {
                return Some(s.clone());
            }
        }
    }
    None
}

pub fn count_bag_item(st: &SessionState, tpl: i16) -> i32 {
    st.bag.iter().flatten().filter(|i| i.template_id == tpl).map(|i| i.quantity.max(1)).sum()
}

pub fn count_box_item(st: &SessionState, tpl: i16) -> i32 {
    st.box_items.iter().flatten().filter(|i| i.template_id == tpl).map(|i| i.quantity.max(1)).sum()
}

pub fn find_first_bag_slot(st: &SessionState, tpl: i16) -> Option<i8> {
    st.bag.iter().flatten().find(|i| i.template_id == tpl).map(|i| i.index_ui)
}

pub fn find_first_box_slot(st: &SessionState, tpl: i16) -> Option<i8> {
    st.box_items.iter().flatten().find(|i| i.template_id == tpl).map(|i| i.index_ui)
}

pub fn find_bag_slots(st: &SessionState, tpl: i16) -> Vec<i8> {
    st.bag.iter().enumerate().filter_map(|(idx, s)| {
        s.as_ref().filter(|it| it.template_id == tpl).map(|_| idx as i8)
    }).collect()
}

pub fn find_tdlt_slot(st: &SessionState) -> Option<i8> {
    st.bag.iter().flatten().find(|i| is_tdlt_item(i.template_id)).map(|i| i.index_ui)
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::bot::trade::verify_partner_offer;
    use crate::state::ItemSlot;

    #[test]
    fn strict_trade_partner_lock_and_offer_guards() {
        let mut eng = TradeEngine::default();
        let st = SessionState::default();
        assert!(!eng.should_accept_invite(777, &st));

        let a = TradeAssignment {
            session_id: "s1".into(),
            kind: "deposit_cskb".into(),
            item_id: ITEM_CSKB,
            side: "receiver".into(),
            partner_account_id: "p1".into(),
            partner_char_id: 1001,
            partner_char_name: "FarmerA".into(),
            qty: 500,
            max_stack: 999,
            meet_map_id: MAP_DAO_KAME,
            meet_zone_id: 5,
            is_zone_picker: false,
            timeout_sec: 100,
            pre_action: "none".into(),
        };
        eng.assign(a, 1000);
        assert!(eng.should_accept_invite(1001, &st));
        assert!(!eng.should_accept_invite(9999, &st));

        assert!(verify_partner_offer(ITEM_CSKB, 100, 999, &[]).is_err());
        assert!(verify_partner_offer(ITEM_CSKB, 100, 999, &[(ITEM_MAY_DO, 50)]).is_err());
        assert!(verify_partner_offer(ITEM_CSKB, 900, 999, &[(ITEM_CSKB, 200)]).is_err());
        assert_eq!(verify_partner_offer(ITEM_CSKB, 100, 999, &[(ITEM_CSKB, 500)]).unwrap(), 500);
    }

    #[test]
    fn giaodich_tx_wire_format_and_storage_sleep_flow() {
        let p0 = tx::giaodich(0, 12345, -1, -1);
        assert_eq!(p0.cmd, -86);
        assert_eq!(p0.data.len(), 5);
        let p2 = tx::giaodich(2, -1, 4, 250);
        assert_eq!(p2.data.len(), 6);
        let p5 = tx::giaodich(5, -1, -1, -1);
        assert_eq!(p5.data, vec![5]);

        let mut prof = FarmProfile::default();
        prof.role = "storage".into();
        let mut fsm = BotFsm::new(prof);
        let mut st = SessionState::default();
        st.phase = crate::state::ScreenPhase::InWorld;
        st.char_name = "Kho1".into();
        st.bag = vec![Some(ItemSlot { template_id: ITEM_CSKB, quantity: 999, index_ui: 0, options: vec![] })];
        st.box_items = vec![Some(ItemSlot { template_id: ITEM_CSKB, quantity: 999, index_ui: 0, options: vec![] })];
        fsm.handle_post_trade("sleep", 1000);
        let world = Arc::new(SharedWorld::load(std::path::Path::new("nonexistent")));
        let graph = Arc::new(MapGraph::nro_default());
        let _ = fsm.tick(&mut st, &world, &graph, 1200);
        assert!(!fsm.should_exit);
        let _ = fsm.tick(&mut st, &world, &graph, 5000);
        assert!(fsm.should_exit);
    }
}
