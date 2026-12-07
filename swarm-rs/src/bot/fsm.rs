use std::collections::HashMap;
use std::sync::Arc;

use crate::bot::boss_radar::{BossRadar, DEFAULT_BOSS_BLACKLIST_MS};
use crate::bot::combo::SupportComboRunner;
pub use crate::bot::combat::{
    count_bag_item, count_box_item, find_bag_slots, find_first_bag_slot, find_first_box_slot,
    find_tdlt_slot,
};
use crate::bot::combat::{
    choose_attack_skill, compute_cluster_stand_x, instant_blink_to, is_tdlt_blink_paused,
    pick_grape_bag_slot, skill_range, try_pick_loot_non_blocking, ShopController,
};
pub use crate::bot::messages::OutboundMsg;
use crate::bot::profile::{
    is_future_map, FarmProfile, TradeAssignment, ICON_MAY_DO_BUFF, ICON_TDLT_BUFF,
    ITEM_CSKB, ITEM_MAY_DO,
};
use crate::bot::trade::TradeEngine;
use crate::proto::codec::Packet;
use crate::proto::tx;
use crate::state::SessionState;
use crate::world::graph::MapGraph;
use crate::world::shared::SharedWorld;
use crate::world::xmap::{teleport_to, teleport_to_capped, Navigator};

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
    locked_mob_id: Option<u8>,
    last_moved_mob_id: Option<u8>,
    mob_track_hp: i64,
    mob_stale_hits: u8,
    mob_ignore_until: HashMap<u8, i64>,
    item_pick_at: HashMap<i16, i64>,
    item_pick_tries: HashMap<i16, u8>,
    last_map_for_reset: u16,
    shop: ShopController,
    boss_radar: BossRadar,
    combo: SupportComboRunner,
    boss_evac_at: i64,
    was_dead: bool,
    last_alive_farm_map: u16,
    last_alive_farm_zone: i8,
    captcha_queue: Vec<char>,
    captcha_char_at: i64,
    dead_at: i64,
    bean_at: i64,
    grape_at: i64,
    maydo_at: i64,
    tdlt_at: i64,
    atk_at: i64,
    last_skill_switch_at: i64,
    move_at: i64,
    trade_req_at: i64,
    chest_at: i64,
    zone_sw_at: i64,
    nudge_at: i64,
    nudge_dir: i16,
    no_mob_since: i64,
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
            locked_mob_id: None,
            last_moved_mob_id: None,
            mob_track_hp: 0,
            mob_stale_hits: 0,
            mob_ignore_until: HashMap::new(),
            item_pick_at: HashMap::new(),
            item_pick_tries: HashMap::new(),
            last_map_for_reset: u16::MAX,
            shop: ShopController::default(),
            boss_radar: BossRadar::default(),
            combo: SupportComboRunner::default(),
            boss_evac_at: 0,
            was_dead: false,
            last_alive_farm_map: 0,
            last_alive_farm_zone: -1,
            captcha_queue: Vec::new(),
            captcha_char_at: 0,
            dead_at: 0,
            bean_at: 0,
            grape_at: 0,
            maydo_at: 0,
            tdlt_at: 0,
            atk_at: 0,
            last_skill_switch_at: 0,
            move_at: 0,
            trade_req_at: 0,
            chest_at: 0,
            zone_sw_at: 0,
            nudge_at: 0,
            nudge_dir: 1,
            no_mob_since: 0,
        }
    }

    pub fn set_state(&mut self, fsm: &str, status: &str) {
        self.fsm_state = fsm.into();
        self.status_text = status.into();
    }

    pub fn apply_profile(&mut self, p: FarmProfile) {
        let turned_on_charm = !self.profile.settings.auto_buy_charm && p.settings.auto_buy_charm;
        let turned_on_tdlt = !self.profile.settings.auto_buy_tdlt && p.settings.auto_buy_tdlt;
        self.profile = p;
        if turned_on_charm {
            self.shop.trigger_charm_check_now();
        }
        if turned_on_tdlt {
            self.shop.trigger_tdlt_check_now();
        }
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

    pub fn handle_boss_alert(
        &mut self,
        map_id: u16,
        zone_id: i8,
        boss_name: &str,
        ttl_sec: i64,
        st: &SessionState,
        now_ms: i64,
        pkts: &mut Vec<Packet>,
    ) {
        self.boss_radar.mark_zone_blocked(map_id, zone_id, ttl_sec * 1000, now_ms);
        if self.profile.settings.dodge_boss_pk && !self.trade.is_active() && st.in_world() && st.map_id == map_id && st.zone_id == zone_id {
            self.trigger_boss_evacuation(st, boss_name, now_ms, false, pkts);
        }
    }

    fn trigger_boss_evacuation(&mut self, st: &SessionState, threat: &str, now_ms: i64, report_to_hub: bool, pkts: &mut Vec<Packet>) {
        self.boss_radar.mark_zone_blocked(st.map_id, st.zone_id, DEFAULT_BOSS_BLACKLIST_MS, now_ms);
        if report_to_hub && self.boss_radar.should_report_to_hub(st.map_id, st.zone_id, now_ms) {
            self.pending_outbound.push(OutboundMsg::event("boss_spotted", format!("{}|{}|{}", st.map_id, st.zone_id, threat)));
        }
        if self.boss_evac_at > 0 && now_ms - self.boss_evac_at >= 1500 && now_ms - self.zone_sw_at >= 1000 {
            self.zone_sw_at = now_ms;
            self.boss_evac_at = now_ms;
            self.waiting_quiet_zone = false;
            let safe_z = self.boss_radar.pick_fallback_safe_zone(st.map_id, st.zone_id, &self.profile.avoid_farm_zones, now_ms);
            pkts.push(tx::request_change_zone(safe_z));
            self.set_state("FARM_NAV", &format!("Né {} -> K{}", threat, safe_z));
            return;
        }
        if now_ms - self.zone_sw_at >= 1000 {
            self.zone_sw_at = now_ms;
            if self.boss_evac_at == 0 { self.boss_evac_at = now_ms; }
            self.waiting_quiet_zone = true;
            self.zones_seen_ms = st.zones_updated_ms;
            pkts.push(tx::open_ui_zone());
        }
        self.set_state("FARM_NAV", &format!("Boss {} -> đổi khu vắng", threat));
    }

    pub fn submit_captcha_answer(&mut self, ans: String) {
        self.captcha_queue = ans.trim().chars().collect();
    }

    pub fn has_pending_captcha_chars(&self) -> bool {
        !self.captcha_queue.is_empty()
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
            let cur_pl = st.zones.iter().find(|z| z.zone_id == st.zone_id).map(|z| z.num_players).unwrap_or(99);
            let cur_blocked = self.boss_radar.is_zone_blocked(st.map_id, st.zone_id, now_ms);
            let mut best: Option<(i8, i8)> = None;
            for z in &st.zones {
                if z.zone_id < 2 || z.zone_id == st.zone_id || self.profile.avoid_farm_zones.contains(&z.zone_id) { continue; }
                if z.max_players > 0 && z.num_players >= z.max_players { continue; }
                if self.boss_radar.is_zone_blocked(st.map_id, z.zone_id, now_ms) { continue; }
                if best.map(|(_, bp)| z.num_players < bp).unwrap_or(true) { best = Some((z.zone_id, z.num_players)); }
            }
            if let Some((bz, bp)) = best {
                if cur_blocked || st.zone_id < 2 || bp < cur_pl || self.no_mob_since > 0 {
                    self.boss_evac_at = 0;
                    pkts.push(tx::request_change_zone(bz));
                }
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
            if !self.was_dead {
                self.was_dead = true;
                if self.profile.settings.dodge_boss_pk && is_future_map(self.last_alive_farm_map) && self.last_alive_farm_zone >= 0
                    && self.boss_radar.record_death_at(self.last_alive_farm_map, self.last_alive_farm_zone, now_ms)
                    && self.boss_radar.should_report_to_hub(self.last_alive_farm_map, self.last_alive_farm_zone, now_ms)
                {
                    self.pending_outbound.push(OutboundMsg::event("boss_spotted", format!("{}|{}|Chết lặp tại khu", self.last_alive_farm_map, self.last_alive_farm_zone)));
                }
            }
            self.set_state("DEAD", "Chết — về nhà hồi phục");
            if now_ms - self.dead_at >= 1500 {
                self.dead_at = now_ms;
                pkts.push(tx::return_town_from_dead());
            }
            return;
        }
        self.was_dead = false;
        if matches!(st.map_id, 21..=23) && st.magic_tree.present && st.magic_tree.curr_peas > 0 && st.hp_potion < 5 && now_ms - self.bean_at >= 2000 {
            self.bean_at = now_ms;
            pkts.push(tx::magic_tree(1));
        }
        if (st.hp_percent() <= self.profile.settings.eat_bean_hp_pct || st.mp_percent() <= self.profile.settings.eat_bean_mp_pct)
            && now_ms - self.bean_at >= 1500
        {
            if let Some(tid) = st.find_bean_template_id(world) {
                self.bean_at = now_ms;
                pkts.push(tx::use_item(0, 1, -1, tid));
            }
        }
        if self.profile.settings.auto_eat_grape && st.max_stamina > 0 && now_ms - self.grape_at >= 3000 {
            let stam_pct = st.stamina_percent();
            if stam_pct <= self.profile.settings.eat_grape_stamina_pct {
                if let Some(slot) = pick_grape_bag_slot(st, stam_pct, &self.profile.settings.grape_preference) {
                    self.grape_at = now_ms;
                    pkts.push(tx::use_item(0, 1, slot, -1));
                }
            }
        }
        if st.map_id != self.last_map_for_reset {
            self.last_map_for_reset = st.map_id;
            self.locked_mob_id = None;
            self.last_moved_mob_id = None;
            self.mob_track_id = None;
            self.mob_stale_hits = 0;
            self.boss_evac_at = 0;
            self.mob_ignore_until.clear();
            self.item_pick_at.clear();
            self.item_pick_tries.clear();
            st.selected_skill_tpl = -1;
            self.last_skill_switch_at = 0;
            self.combo.reset_on_map_change();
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

        if self.shop.should_check_charms(st, &self.profile.settings, now_ms) {
            let (fsm_tag, status) = self.shop.tick_ba_hat_mit_charms(
                st, &self.profile.settings, &mut self.nav, world, graph, now_ms, pkts,
            );
            self.set_state(fsm_tag, &status);
            return;
        }

        let has_tdlt_buff = st.has_item_time(ICON_TDLT_BUFF, now_ms);
        let tdlt_slot = find_tdlt_slot(st);
        if self.shop.should_buy_tdlt(st, &self.profile.settings, has_tdlt_buff, tdlt_slot, now_ms) {
            let (fsm_tag, status) = self.shop.tick_santa_tdlt(
                st, &self.profile.settings, &mut self.nav, world, graph, now_ms, pkts,
            );
            self.set_state(fsm_tag, &status);
            return;
        }
        self.shop.reset_tdlt_trip();

        let target_map = self.profile.effective_farm_map();
        if st.map_id != target_map {
            if !self.nav.is_busy() || self.nav.target_map != Some(target_map) {
                self.nav.goto(target_map, st.map_id);
            }
            pkts.extend(self.nav.tick(st, graph, world, now_ms));
            self.set_state("FARM_NAV", &format!("Bay tới Tương Lai M{}", target_map));
            return;
        }
        self.last_alive_farm_map = st.map_id;
        self.last_alive_farm_zone = st.zone_id;
        if self.profile.settings.dodge_boss_pk {
            if let Some(threat) = self.boss_radar.detect_hostile_in_zone(st) {
                self.trigger_boss_evacuation(st, &threat, now_ms, true, pkts);
                return;
            }
            if self.boss_radar.is_zone_blocked(st.map_id, st.zone_id, now_ms) {
                self.trigger_boss_evacuation(st, "Khu cảnh báo Boss", now_ms, false, pkts);
                return;
            }
            self.boss_evac_at = 0;
        }
        let want_z = self.profile.effective_farm_zone();
        if want_z >= 0 && st.zone_id != want_z && !self.boss_radar.is_zone_blocked(target_map, want_z, now_ms) && now_ms - self.zone_sw_at >= 3500 {
            self.zone_sw_at = now_ms;
            pkts.push(tx::request_change_zone(want_z));
            self.set_state("FARM_NAV", &format!("Vào khu K{}", want_z));
            return;
        }
        if want_z < 0 && !self.profile.settings.lock_zone && now_ms - st.map_entered_ms >= 2000 && now_ms - self.zone_sw_at >= 12_000
            && (st.zone_id < 2 || st.others.iter().filter(|c| c.char_id > 0 && !c.is_die).count() >= 3)
        {
            self.zone_sw_at = now_ms;
            self.waiting_quiet_zone = true;
            self.zones_seen_ms = st.zones_updated_ms;
            pkts.push(tx::open_ui_zone());
            self.set_state("FARM_NAV", "Khu đông -> tìm khu vắng");
            return;
        }
        if is_future_map(st.map_id) {
            let has_md = st.has_item_time(ICON_MAY_DO_BUFF, now_ms);
            if !has_md && bag_m > 0 && now_ms - self.maydo_at >= 9000 {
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

        // Priority 1: Non-blocking instant vacuum for CSKB (380) & near Gold (<= 70px)
        if try_pick_loot_non_blocking(st, has_tdlt_buff, now_ms, &mut self.move_at, &mut self.item_pick_at, &mut self.item_pick_tries, pkts) {
            self.set_state("FARM_GRIND", &format!("Hút CSKB (380) · K{}", st.zone_id));
            return;
        }

        // Priority 2: Support/buff combo runner + sticky target lock + exact skill mode + zero-stutter combo
        let skip_super = self.profile.settings.skip_super_mob;
        let has_mob_250 = st.mobs.iter().any(|m| {
            !m.is_die && m.hp > 0 && m.status != 0 && m.status != 1
                && (!skip_super || m.level_boss <= 0)
                && self.mob_ignore_until.get(&m.mob_id).copied().unwrap_or(0) <= now_ms
                && (st.cx - m.x).abs() <= 250 && (st.cy - m.y).abs() <= 250
        });
        if self.combo.try_tick(st, world, &self.profile.settings, has_mob_250, now_ms, pkts) {
            self.atk_at = now_ms;
            self.last_skill_switch_at = now_ms;
            self.set_state("FARM_GRIND", &format!("Combo buff M{} K{} · CSKB {}", st.map_id, st.zone_id, bag_c));
            return;
        }
        let allow_switch = now_ms - self.last_skill_switch_at >= 750;
        let (sk_opt, range_sk) = choose_attack_skill(st, world, &self.profile.settings, now_ms, self.mob_stale_hits, allow_switch);
        let (rx, ry) = skill_range(range_sk.as_ref().or(sk_opt.as_ref()));
        let is_eligible = |m: &crate::state::MobState| -> bool {
            !m.is_die && m.hp > 0 && m.status != 0 && m.status != 1
                && (!skip_super || m.level_boss <= 0)
                && self.mob_ignore_until.get(&m.mob_id).copied().unwrap_or(0) <= now_ms
        };
        let mut locked = self.locked_mob_id.and_then(|id| st.mobs.iter().find(|m| m.mob_id == id && is_eligible(m)).cloned());
        if locked.is_none() {
            let in_range = st.mobs.iter()
                .filter(|m| is_eligible(m) && (st.cx - m.x).abs() <= rx && (st.cy - m.y).abs() <= ry)
                .min_by_key(|m| (st.cx - m.x).abs() + (st.cy - m.y).abs())
                .cloned();
            locked = in_range.or_else(|| {
                st.mobs.iter()
                    .filter(|m| is_eligible(m))
                    .min_by_key(|m| (st.cx - m.x).abs() + (st.cy - m.y).abs())
                    .cloned()
            });
            self.locked_mob_id = locked.as_ref().map(|m| m.mob_id);
        }

        if let Some(m) = locked {
            if (st.cx - m.x).abs() > rx || (st.cy - m.y).abs() > ry {
                let tdlt_blink = has_tdlt_buff && !is_tdlt_blink_paused(st, now_ms);
                let can_move = st.last_reset_point_ms == 0 || now_ms - st.last_reset_point_ms >= 350;
                // TĐLT zero-chase: không tele rượt quái khi chiêu đang hồi; hết hồi chiêu nháy tâm cụm + đánh cùng tick
                let wait_cd = tdlt_blink && (sk_opt.is_none() || now_ms - self.atk_at < 300);
                if can_move && !wait_cd {
                    let others: Vec<(i16, i16)> = st.mobs.iter()
                        .filter(|om| om.mob_id != m.mob_id && is_eligible(om))
                        .map(|om| (om.x, om.y))
                        .collect();
                    let stand_x = compute_cluster_stand_x(m.x, m.y, rx, ry, &others);
                    let floor_y = st.map_grid.as_ref().map(|g| g.find_floor_y(&st.tile_types, stand_x, m.y)).unwrap_or(m.y);
                    let stand_y = if floor_y > 0 && (floor_y - m.y).abs() <= 36 { floor_y } else { m.y };
                    let is_new = self.last_moved_mob_id != Some(m.mob_id);
                    if tdlt_blink && now_ms - self.move_at >= if is_new { 95 } else { 220 } {
                        self.move_at = now_ms;
                        self.last_moved_mob_id = Some(m.mob_id);
                        instant_blink_to(st, stand_x, stand_y, false, now_ms, pkts);
                    } else if !tdlt_blink && now_ms - self.move_at >= if is_new { 115 } else { 145 } {
                        self.move_at = now_ms;
                        self.last_moved_mob_id = Some(m.mob_id);
                        teleport_to_capped(st, stand_x, stand_y, false, 108, pkts);
                    }
                }
            }
            if (st.cx - m.x).abs() <= rx && (st.cy - m.y).abs() <= ry {
                if let Some(sk) = sk_opt {
                    let tpl = sk.template_id as i16;
                    let will_switch = st.selected_skill_tpl != tpl;
                    let min_atk_gap = if will_switch { 360 } else { 320 };
                    if now_ms - self.atk_at >= min_atk_gap {
                        if self.mob_track_id == Some(m.mob_id) {
                            if m.hp < self.mob_track_hp {
                                self.mob_track_hp = m.hp;
                                self.mob_stale_hits = 0;
                            } else {
                                self.mob_stale_hits = self.mob_stale_hits.saturating_add(1);
                                if self.mob_stale_hits == 4 {
                                    st.selected_skill_tpl = -1;
                                    let on_air = st.map_grid.as_ref().map(|g| g.tile_type_at_pixel(&st.tile_types, st.cx, st.cy) == 0).unwrap_or(false);
                                    pkts.push(tx::char_move(on_air, st.cx, Some(st.cy)));
                                } else if self.mob_stale_hits >= 9 {
                                    self.mob_ignore_until.insert(m.mob_id, now_ms + 8000);
                                    self.locked_mob_id = None;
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
                        if will_switch {
                            st.selected_skill_tpl = tpl;
                            self.last_skill_switch_at = now_ms;
                            pkts.push(tx::select_skill(tpl));
                        }
                        st.skill_last_use_ms.insert(sk.skill_id, now_ms);
                        self.atk_at = now_ms;
                        let dir = if m.x >= st.cx { 1 } else { -1 };
                        let mut mob_ids = vec![m.mob_id];
                        let max_f = (sk.max_fight as usize).max(1);
                        if max_f > 1 {
                            for om in &st.mobs {
                                if mob_ids.len() >= max_f { break; }
                                if om.mob_id != m.mob_id && is_eligible(om) && (st.cx - om.x).abs() <= rx && (st.cy - om.y).abs() <= ry {
                                    mob_ids.push(om.mob_id);
                                }
                            }
                        }
                        if sk.skill_type == 4 {
                            pkts.push(tx::new_skill_not_focus(sk.template_id, st.cx, st.cy, dir, m.x, m.y));
                        } else {
                            if matches!(sk.template_id, 10 | 11) {
                                pkts.push(tx::skill_not_focus(4));
                            }
                            pkts.push(tx::attack_mobs(&mob_ids, dir));
                        }
                        st.total_hits += 1;
                    }
                }
            }
            self.no_mob_since = 0;
            self.set_state("FARM_GRIND", &format!("Farm M{} K{} · CSKB {}", st.map_id, st.zone_id, bag_c));
        } else {
            if self.no_mob_since == 0 { self.no_mob_since = now_ms; }
            if want_z < 0 && !self.profile.settings.lock_zone && now_ms - self.no_mob_since >= 15_000 && now_ms - self.zone_sw_at >= 15_000 {
                self.zone_sw_at = now_ms;
                self.waiting_quiet_zone = true;
                self.zones_seen_ms = st.zones_updated_ms;
                pkts.push(tx::open_ui_zone());
                self.set_state("FARM_NAV", "Hết quái/Siêu Quái -> đổi khu");
                return;
            }
            if self.profile.settings.anti_afk_mode == "nudge" && now_ms - self.nudge_at >= 10_000 {
                self.nudge_at = now_ms;
                self.nudge_dir = -self.nudge_dir;
                let nx = (st.cx + self.nudge_dir * 24).max(30);
                teleport_to(st, nx, st.cy, true, pkts);
            }
            self.set_state("FARM_GRIND", &format!("Chờ quái M{} K{}", st.map_id, st.zone_id));
        }
    }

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
            meet_map_id: crate::bot::profile::MAP_DAO_KAME,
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
