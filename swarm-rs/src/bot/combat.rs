use std::collections::HashMap;
use std::sync::Arc;

use crate::bot::profile::{
    CskbSettings, ITEM_NHO_TIM, ITEM_NHO_XANH, MAP_DAO_KAME, NPC_BA_HAT_MIT, NPC_SANTA,
    OPT_REMAIN_DAY, OPT_REMAIN_HOUR, OPT_REMAIN_MIN,
};
use crate::proto::codec::Packet;
use crate::proto::tx;
use crate::state::{ItemOption, SessionState, ShopItemEntry};
use crate::text::fold_vi;
use crate::world::graph::MapGraph;
use crate::world::shared::{is_air_map, SharedWorld, SkillMeta};
use crate::world::xmap::{teleport_to_capped, Navigator};

/// True only during an 8-second cooldown after >= 2 RESET_POINT packets so TĐLT blink never stays permanently disabled.
pub fn is_tdlt_blink_paused(st: &SessionState, now_ms: i64) -> bool {
    st.reset_point_count >= 2 && st.last_reset_point_ms > 0 && now_ms - st.last_reset_point_ms < 8_000
}

/// Direct 1-packet blink mirroring `GameScr.autoPlay` when TĐLT buff (4387) is active.
/// Temporarily falls back to bounded 108px hops for 8s after >= 2 RESET_POINTs, then auto-restores.
pub fn instant_blink_to(
    st: &mut SessionState,
    dst_x: i16,
    dst_y: i16,
    snap_floor: bool,
    now_ms: i64,
    out: &mut Vec<Packet>,
) -> bool {
    if is_tdlt_blink_paused(st, now_ms) {
        return teleport_to_capped(st, dst_x, dst_y, snap_floor, 108, out);
    }
    let max_w = st.map_grid.as_ref().map(|g| (g.pxw() - 2).max(20)).unwrap_or(2000);
    let max_h = st.map_grid.as_ref().map(|g| (g.pxh() - 2).max(20)).unwrap_or(1000);
    let tx = dst_x.clamp(2, max_w);
    let air = is_air_map(st.map_id);
    let ty = if snap_floor && !air {
        st.map_grid
            .as_ref()
            .map(|g| g.find_floor_y(&st.tile_types, tx, dst_y))
            .unwrap_or(dst_y)
            .clamp(2, max_h)
    } else {
        dst_y.clamp(2, max_h)
    };
    st.cdir = if tx >= st.cx { 1 } else { -1 };
    st.cx = tx;
    st.cy = ty;
    st.cx_send = tx;
    st.cy_send = ty;
    let on_air = st
        .map_grid
        .as_ref()
        .map(|g| g.tile_type_at_pixel(&st.tile_types, tx, ty) == 0)
        .unwrap_or(false);
    out.push(tx::char_move(on_air, tx, Some(ty)));
    true
}

const PUNCH_SKILLS: [i8; 3] = [0, 2, 4];
const MELEE_SKILLS: [i8; 5] = [17, 0, 2, 4, 9];
const ALL_SKILLS: [i8; 8] = [17, 0, 2, 4, 1, 3, 5, 9];

pub fn parse_skill_slots(raw: &str) -> Vec<usize> {
    let mut out = Vec::new();
    for part in raw.split(|c: char| matches!(c, ',' | ';' | '|' | ' ' | '\t')) {
        if let Ok(v) = part.trim().parse::<usize>() {
            if (1..=10).contains(&v) && !out.contains(&v) {
                out.push(v);
            }
        }
    }
    if out.is_empty() {
        out.push(1);
    }
    out
}

pub fn skill_range(s: Option<&SkillMeta>) -> (i16, i16) {
    let Some(sk) = s else { return (54, 50) };
    let rx = if sk.dx <= 64 { sk.dx.max(52).clamp(50, 58) } else { (sk.dx - 14).clamp(74, 215) };
    let ry = if sk.dy <= 64 { sk.dy.max(48).clamp(46, 54) } else { (sk.dy - 12).clamp(48, 84) };
    (rx, ry)
}

/// Stand at the midpoint of 2 nearby same-floor mobs so 2-3 mobs die in place without teleporting.
pub fn compute_cluster_stand_x(target_x: i16, target_y: i16, rx: i16, ry: i16, others: &[(i16, i16)]) -> i16 {
    if others.is_empty() || rx < 24 {
        return target_x;
    }
    let max_span = (rx * 2 - 8).max(24);
    let y_tol = ry.min(32);
    let mut best_dx = i16::MAX;
    let mut best_ox = target_x;
    let mut found = false;
    for &(ox, oy) in others {
        if (oy - target_y).abs() > y_tol {
            continue;
        }
        let d = (ox - target_x).abs();
        if d < 12 || d > max_span {
            continue;
        }
        if d < best_dx {
            best_dx = d;
            best_ox = ox;
            found = true;
        }
    }
    if !found {
        return target_x;
    }
    let mid = ((target_x as i32 + best_ox as i32) / 2) as i16;
    let shift = (rx - 6).max(0).min(54);
    mid.clamp(target_x - shift, target_x + shift)
}

fn is_offensive(s: &SkillMeta) -> bool {
    s.skill_type == 1 || s.skill_type == 4
}

fn is_ready(st: &SessionState, s: &SkillMeta, now_ms: i64, stale_hits: u8) -> bool {
    if !is_offensive(s) {
        return false;
    }
    if s.template_id == 9 && st.hp_percent() <= 35 {
        return false;
    }
    let last = st.skill_last_use_ms.get(&s.skill_id).copied().unwrap_or(0);
    let pad = if stale_hits >= 2 { 35 } else { 5 };
    if now_ms - last < (s.cooldown_ms as i64 + pad).max(140) {
        return false;
    }
    let need_mp = match s.mana_use_type {
        2 => 1,
        1 => (st.mp_max * (s.mana_use as i64)) / 100,
        _ => s.mana_use as i64,
    };
    st.mp >= need_mp
}

/// Returns `(ready_skill_to_cast, representative_range_skill)` strictly enforcing all 4 modes.
pub fn choose_attack_skill(
    st: &SessionState,
    world: &Arc<SharedWorld>,
    cfg: &CskbSettings,
    now_ms: i64,
    stale_hits: u8,
    allow_switch: bool,
) -> (Option<SkillMeta>, Option<SkillMeta>) {
    let Ok(meta) = world.meta.read() else { return (None, None) };
    let learned: Vec<&SkillMeta> = st
        .skill_ids
        .iter()
        .filter_map(|sid| meta.skills.get(sid))
        .collect();
    if learned.is_empty() {
        return (None, None);
    }

    let mut mode = cfg.attack_skill_mode.trim().to_ascii_lowercase();
    let mut range_sk: Option<SkillMeta> = None;

    if mode == "slots" {
        if !cfg.attack_skill_ids.is_empty() {
            let mut any_matched = false;
            let mut best_ready: Option<&SkillMeta> = None;
            let mut cur_ready: Option<&SkillMeta> = None;
            for &want_tpl in &cfg.attack_skill_ids {
                if let Some(&s) = learned.iter().find(|x| x.template_id == want_tpl && is_offensive(x)) {
                    any_matched = true;
                    if range_sk.as_ref().map(|r| s.cooldown_ms < r.cooldown_ms).unwrap_or(true) {
                        range_sk = Some(s.clone());
                    }
                    if is_ready(st, s, now_ms, stale_hits) {
                        if s.template_id as i16 == st.selected_skill_tpl {
                            cur_ready = Some(s);
                        }
                        let pick = match best_ready {
                            None => true,
                            Some(cur) => {
                                st.skill_last_use_ms.get(&s.skill_id).copied().unwrap_or(0)
                                    < st.skill_last_use_ms.get(&cur.skill_id).copied().unwrap_or(0)
                            }
                        };
                        if pick {
                            best_ready = Some(s);
                        }
                    }
                }
            }
            if any_matched {
                let picked = if !allow_switch && cur_ready.is_some() { cur_ready } else { best_ready };
                if let Some(b) = picked {
                    range_sk = Some(b.clone());
                }
                return (picked.cloned(), range_sk);
            }
        }
        let slots = parse_skill_slots(&cfg.attack_skill_slots);
        let mut any_off = false;
        for slot in slots {
            if let Some(&s) = learned.get(slot - 1) {
                if !is_offensive(s) {
                    continue;
                }
                any_off = true;
                if range_sk.is_none() {
                    range_sk = Some(s.clone());
                }
                if is_ready(st, s, now_ms, stale_hits) {
                    return (Some(s.clone()), range_sk);
                }
            }
        }
        if any_off {
            return (None, range_sk);
        }
        mode = "punch_only".into();
    }

    let prio: &[i8] = match mode.as_str() {
        "melee_only" => &MELEE_SKILLS,
        "all" => &ALL_SKILLS,
        _ => &PUNCH_SKILLS,
    };
    for &want_tpl in prio {
        if let Some(&s) = learned.iter().find(|x| x.template_id == want_tpl && is_offensive(x)) {
            if range_sk.is_none() {
                range_sk = Some(s.clone());
            }
            if is_ready(st, s, now_ms, stale_hits) {
                return (Some(s.clone()), range_sk);
            }
        }
    }
    if mode == "all" {
        for &s in &learned {
            if is_offensive(s) {
                if range_sk.is_none() {
                    range_sk = Some(s.clone());
                }
                if is_ready(st, s, now_ms, stale_hits) {
                    return (Some(s.clone()), range_sk);
                }
            }
        }
    }
    (None, range_sk)
}

pub fn pick_grape_bag_slot(st: &SessionState, stamina_pct: i32, pref: &str) -> Option<i8> {
    let mut green: Option<i8> = None;
    let mut purple: Option<i8> = None;
    for it in st.bag.iter().flatten() {
        if it.template_id == ITEM_NHO_XANH && green.is_none() {
            green = Some(it.index_ui);
        } else if it.template_id == ITEM_NHO_TIM && purple.is_none() {
            purple = Some(it.index_ui);
        }
    }
    match pref.trim().to_ascii_lowercase().as_str() {
        "green" => green.or(purple),
        "purple" => purple.or(green),
        _ => if stamina_pct <= 15 { purple.or(green) } else { green.or(purple) },
    }
}

pub fn compute_remain_minutes(opts: &[ItemOption]) -> i32 {
    let mut mins = 0i32;
    for o in opts {
        if o.param <= 0 {
            continue;
        }
        match o.id {
            OPT_REMAIN_DAY => mins = mins.saturating_add(o.param.saturating_mul(1440)),
            OPT_REMAIN_HOUR => mins = mins.saturating_add(o.param.saturating_mul(60)),
            OPT_REMAIN_MIN => mins = mins.saturating_add(o.param),
            _ => {}
        }
    }
    mins
}

pub fn resolve_shop_buy_type(it: &ShopItemEntry) -> i8 {
    if it.is_buy_spec || it.buy_spec > 0 {
        3
    } else if it.buy_gold > 0 {
        1
    } else if it.buy_coin > 0 {
        0
    } else {
        1
    }
}

pub fn can_afford_shop_item(st: &SessionState, it: &ShopItemEntry) -> bool {
    if it.buy_gold > 0 && (st.luong + st.luong_khoa) < it.buy_gold {
        return false;
    }
    if it.buy_coin > 0 && st.xu < it.buy_coin as i64 {
        return false;
    }
    true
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
    st.bag.iter().flatten().find(|i| crate::bot::profile::is_tdlt_item(i.template_id)).map(|i| i.index_ui)
}

/// Non-blocking vacuum pickup for CSKB (380) & Gold (188..190) within 70px; returns `true` only while walking to far CSKB.
#[allow(clippy::too_many_arguments)]
pub fn try_pick_loot_non_blocking(
    st: &mut SessionState,
    has_tdlt_buff: bool,
    now_ms: i64,
    move_at: &mut i64,
    item_pick_at: &mut HashMap<i16, i64>,
    item_pick_tries: &mut HashMap<i16, u8>,
    pkts: &mut Vec<Packet>,
) -> bool {
    let mut far_cskb: Option<crate::state::ItemMapState> = None;
    let mut far_d = i32::MAX;
    let mut picked_now = 0u8;
    let items_snap = st.items.clone();
    for it in &items_snap {
        if it.player_id != -1 && it.player_id != st.char_id {
            continue;
        }
        let tries = item_pick_tries.get(&it.item_map_id).copied().unwrap_or(0);
        let last_t = item_pick_at.get(&it.item_map_id).copied().unwrap_or(0);
        if tries >= 6 && now_ms - last_t < 5000 {
            continue;
        }
        let is_cskb = it.template_id == crate::bot::profile::ITEM_CSKB;
        let is_gold = matches!(it.template_id, 188 | 189 | 190);
        if !is_cskb && !is_gold {
            continue;
        }
        let dx = (st.cx - it.x).abs();
        let dy = (st.cy - it.y).abs();
        if dx <= 70 && dy <= 70 {
            if picked_now < 4 && now_ms - last_t >= 150 {
                item_pick_at.insert(it.item_map_id, now_ms);
                item_pick_tries.insert(it.item_map_id, tries.saturating_add(1));
                pkts.push(tx::pick_item(it.item_map_id));
                picked_now += 1;
            }
        } else if is_cskb {
            let d = dx as i32 + dy as i32;
            if d < far_d {
                far_d = d;
                far_cskb = Some(it.clone());
            }
        }
    }
    let Some(it) = far_cskb else { return false };
    let can_move = st.last_reset_point_ms == 0 || now_ms - st.last_reset_point_ms >= 350;
    if can_move {
        if has_tdlt_buff && !is_tdlt_blink_paused(st, now_ms) && now_ms - *move_at >= 95 {
            *move_at = now_ms;
            instant_blink_to(st, it.x, it.y, true, now_ms, pkts);
        } else if now_ms - *move_at >= 120 {
            *move_at = now_ms;
            teleport_to_capped(st, it.x, it.y, true, 108, pkts);
        }
    }
    if (st.cx - it.x).abs() <= 70 && (st.cy - it.y).abs() <= 70 {
        let tries = item_pick_tries.get(&it.item_map_id).copied().unwrap_or(0);
        let last_t = item_pick_at.get(&it.item_map_id).copied().unwrap_or(0);
        if now_ms - last_t >= 150 {
            item_pick_at.insert(it.item_map_id, now_ms);
            item_pick_tries.insert(it.item_map_id, tries.saturating_add(1));
            pkts.push(tx::pick_item(it.item_map_id));
        }
        return false;
    }
    true
}

#[derive(Default)]
pub struct ShopController {
    santa_at: i64,
    charm_at: i64,
    move_at: i64,
    tdlt_trip_start_at: i64,
    next_tdlt_check_at: i64,
    charm_trip_start_at: i64,
    next_charm_check_at: i64,
    charm_buy_tries: HashMap<i16, u8>,
}

impl ShopController {
    pub fn trigger_charm_check_now(&mut self) {
        self.next_charm_check_at = 0;
    }

    pub fn trigger_tdlt_check_now(&mut self) {
        self.next_tdlt_check_at = 0;
    }

    pub fn reset_tdlt_trip(&mut self) {
        self.tdlt_trip_start_at = 0;
    }

    pub fn should_check_charms(&self, st: &SessionState, cfg: &CskbSettings, now_ms: i64) -> bool {
        cfg.auto_buy_charm
            && !cfg.charm_item_ids.is_empty()
            && now_ms >= self.next_charm_check_at
            && (st.luong + st.luong_khoa) > 0
    }

    pub fn should_buy_tdlt(&self, st: &SessionState, cfg: &CskbSettings, has_tdlt_buff: bool, tdlt_slot: Option<i8>, now_ms: i64) -> bool {
        cfg.auto_buy_tdlt
            && now_ms >= self.next_tdlt_check_at
            && !has_tdlt_buff
            && tdlt_slot.is_none()
            && (st.luong + st.luong_khoa) >= 1
            && st.free_bag_slots() > 0
    }

    pub fn tick_santa_tdlt(
        &mut self,
        st: &mut SessionState,
        cfg: &CskbSettings,
        nav: &mut Navigator,
        world: &Arc<SharedWorld>,
        graph: &Arc<MapGraph>,
        now_ms: i64,
        pkts: &mut Vec<Packet>,
    ) -> (&'static str, String) {
        if self.tdlt_trip_start_at == 0 {
            self.tdlt_trip_start_at = now_ms;
        }
        if now_ms - self.tdlt_trip_start_at > 45_000 {
            st.shop_open = false;
            st.menu = None;
            self.tdlt_trip_start_at = 0;
            self.next_tdlt_check_at = now_ms + 300_000;
            return ("FARM_NAV", "Hết giờ mua TĐLT -> về farm".into());
        }
        if st.map_id != MAP_DAO_KAME {
            if !nav.is_busy() || nav.target_map != Some(MAP_DAO_KAME) {
                nav.goto(MAP_DAO_KAME, st.map_id);
            }
            pkts.extend(nav.tick(st, graph, world, now_ms));
            return ("BUY_TDLT", "Qua Đảo Kame mua TĐLT".into());
        }
        if let Some(s) = st.npcs.iter().find(|n| n.template_id as i16 == NPC_SANTA).cloned() {
            if (st.cx - s.x).abs() > 40 || (st.cy - s.y).abs() > 55 {
                if now_ms - self.move_at >= 120 {
                    self.move_at = now_ms;
                    teleport_to_capped(st, s.x, s.y, true, 108, pkts);
                }
                return ("BUY_TDLT", "Lại gần Santa".into());
            }
        }
        if now_ms - self.santa_at >= 1200 {
            self.santa_at = now_ms;
            if st.shop_open {
                if let Some(it) = st.shop_items.iter().find(|x| x.template_id == cfg.tdlt_item_id) {
                    if !can_afford_shop_item(st, it) {
                        st.shop_open = false;
                        self.tdlt_trip_start_at = 0;
                        self.next_tdlt_check_at = now_ms + 900_000;
                        return ("FARM_NAV", "Không đủ ngọc mua TĐLT -> về farm".into());
                    }
                    pkts.push(tx::buy_item(resolve_shop_buy_type(it), cfg.tdlt_item_id, 0));
                } else {
                    st.shop_open = false;
                    st.last_opened_npc_id = NPC_SANTA;
                    pkts.push(tx::open_menu(NPC_SANTA));
                    return ("BUY_TDLT", "Mở lại cửa hàng Santa".into());
                }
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
        ("BUY_TDLT", "Mua TĐLT tại Santa".into())
    }

    pub fn tick_ba_hat_mit_charms(
        &mut self,
        st: &mut SessionState,
        cfg: &CskbSettings,
        nav: &mut Navigator,
        world: &Arc<SharedWorld>,
        graph: &Arc<MapGraph>,
        now_ms: i64,
        pkts: &mut Vec<Packet>,
    ) -> (&'static str, String) {
        if self.charm_trip_start_at == 0 {
            self.charm_trip_start_at = now_ms;
            self.charm_buy_tries.clear();
        }
        if now_ms - self.charm_trip_start_at > 45_000 {
            st.shop_open = false;
            st.menu = None;
            self.charm_trip_start_at = 0;
            self.next_charm_check_at = now_ms + 300_000;
            return ("FARM_NAV", "Hết giờ kiểm Bùa -> về farm".into());
        }

        let cliff_map = 42 + st.gender.clamp(0, 2) as u16;
        if st.map_id != cliff_map {
            if !nav.is_busy() || nav.target_map != Some(cliff_map) {
                nav.goto(cliff_map, st.map_id);
            }
            pkts.extend(nav.tick(st, graph, world, now_ms));
            return ("BUY_CHARM", format!("Qua Vách núi M{} kiểm Bùa", cliff_map));
        }
        if let Some(bhm) = st.npcs.iter().find(|n| n.template_id as i16 == NPC_BA_HAT_MIT).cloned() {
            if (st.cx - bhm.x).abs() > 45 || (st.cy - bhm.y).abs() > 55 {
                if now_ms - self.move_at >= 120 {
                    self.move_at = now_ms;
                    teleport_to_capped(st, bhm.x, bhm.y, true, 108, pkts);
                }
                return ("BUY_CHARM", "Lại gần Bà Hạt Mít".into());
            }
        }
        if now_ms - self.charm_at < 1100 {
            return ("BUY_CHARM", "Kiểm tra & mua Bùa".into());
        }
        self.charm_at = now_ms;

        let has_charm_shop = st.shop_open
            && st.shop_items.iter().any(|x| {
                world.item_type(x.template_id) == 13 || cfg.charm_item_ids.contains(&x.template_id)
            });
        if has_charm_shop {
            let mut min_rem = i32::MAX;
            let mut had_unaffordable = false;
            for &cid in &cfg.charm_item_ids {
                let Some(it) = st.shop_items.iter().find(|x| x.template_id == cid) else {
                    continue;
                };
                let rem = compute_remain_minutes(&it.options);
                if rem > 5 {
                    min_rem = min_rem.min(rem);
                    continue;
                }
                if !can_afford_shop_item(st, it) {
                    had_unaffordable = true;
                    continue;
                }
                let tries = self.charm_buy_tries.get(&cid).copied().unwrap_or(0);
                if tries >= 2 {
                    continue;
                }
                self.charm_buy_tries.insert(cid, tries + 1);
                pkts.push(tx::buy_item(resolve_shop_buy_type(it), cid, 0));
                return ("BUY_CHARM", format!("Mua Bùa ID {}...", cid));
            }
            st.shop_open = false;
            let delay_ms = if had_unaffordable {
                900_000
            } else if min_rem < i32::MAX {
                ((min_rem - 3) as i64 * 60_000).clamp(300_000, 21_600_000)
            } else {
                match cfg.charm_duration.as_str() {
                    "8h" => 27_000_000,
                    "1m" => 21_600_000,
                    _ => 3_300_000,
                }
            };
            self.charm_trip_start_at = 0;
            self.next_charm_check_at = now_ms + delay_ms;
            return ("FARM_NAV", "Đủ Bùa -> quay về Tương Lai".into());
        }

        if let Some(menu) = st.menu.take() {
            let dur = cfg.charm_duration.trim().to_ascii_lowercase();
            let sel_dur = menu.options.iter().position(|o| {
                let f = fold_vi(o);
                match dur.as_str() {
                    "8h" => f.contains("8gio"),
                    "1m" => f.contains("1thang") || f.contains("thang"),
                    _ => f.contains("1gio") && !f.contains("8gio"),
                }
            });
            let sel = sel_dur
                .or_else(|| {
                    menu.options.iter().position(|o| {
                        let f = fold_vi(o);
                        f.contains("cuahangbua") || f.contains("bua")
                    })
                })
                .unwrap_or(0) as i8;
            pkts.push(if menu.use_cmd22 {
                tx::menu(menu.npc_id as i8, sel, 0)
            } else {
                tx::confirm_menu(NPC_BA_HAT_MIT, sel)
            });
        } else {
            st.last_opened_npc_id = NPC_BA_HAT_MIT;
            pkts.push(tx::open_menu(NPC_BA_HAT_MIT));
        }
        ("BUY_CHARM", "Mở cửa hàng Bùa Bà Hạt Mít".into())
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::state::ItemSlot;
    use std::path::Path;

    fn make_skill(skill_id: i16, tpl: i8, stype: i8, cd: i32, dx: i16) -> SkillMeta {
        SkillMeta {
            skill_id,
            template_id: tpl,
            name: format!("Sk{}", tpl),
            skill_type: stype,
            mana_use_type: 0,
            mana_use: 5,
            cooldown_ms: cd,
            dx,
            dy: dx,
            max_fight: 1,
            damage: 100,
        }
    }

    #[test]
    fn skill_modes_and_custom_ids_strictly_honored() {
        let world = Arc::new(SharedWorld::load(Path::new("nonexistent")));
        {
            let mut m = world.meta.write().unwrap();
            m.skills.insert(10, make_skill(10, 2, 1, 400, 24));  // Demon
            m.skills.insert(20, make_skill(20, 3, 1, 800, 140)); // Masenko
            m.skills.insert(30, make_skill(30, 17, 1, 350, 30)); // Lien hoan
            m.skills.insert(40, make_skill(40, 12, 3, 360000, 0)); // Egg buff (type=3, excluded from attack)
            m.skills.insert(50, make_skill(50, 24, 4, 80000, 220)); // Super Kame (type=4 special attack)
        }
        let mut st = SessionState::default();
        st.mp = 500;
        st.mp_max = 500;
        st.hp = 500;
        st.hp_max = 500;
        st.skill_ids = vec![10, 20, 30, 40, 50];
        st.skill_last_use_ms.insert(10, 1000); // Demon on cooldown at t=1100

        let mut cfg = CskbSettings::default();
        cfg.attack_skill_mode = "punch_only".into();
        let (r, _) = choose_attack_skill(&st, &world, &cfg, 1100, 0, true);
        assert!(r.is_none());

        cfg.attack_skill_mode = "melee_only".into();
        let (r, _) = choose_attack_skill(&st, &world, &cfg, 1100, 0, true);
        assert_eq!(r.unwrap().template_id, 17);

        cfg.attack_skill_mode = "slots".into();
        cfg.attack_skill_ids = vec![12, 24]; // Egg ignored for attack, Super Kame selected
        let (r, _) = choose_attack_skill(&st, &world, &cfg, 200_000, 0, true);
        assert_eq!(r.unwrap().template_id, 24);

        // When allow_switch=false and selected_skill_tpl=17 is ready, stick to 17 (zero selectSkill spam)
        st.selected_skill_tpl = 17;
        st.skill_last_use_ms.insert(30, 199_000);
        cfg.attack_skill_ids = vec![17, 2, 3];
        let (r, _) = choose_attack_skill(&st, &world, &cfg, 200_000, 0, false);
        assert_eq!(r.unwrap().template_id, 17);
        let (r, _) = choose_attack_skill(&st, &world, &cfg, 200_000, 0, true);
        assert_eq!(r.unwrap().template_id, 3); // LRU picks least-recently-used ready skill

        cfg.attack_skill_ids = vec![3];
        let (r, range) = choose_attack_skill(&st, &world, &cfg, 1100, 0, true);
        assert_eq!(r.unwrap().template_id, 3);
        assert_eq!(skill_range(range.as_ref()), (126, 84));
        assert_eq!(skill_range(Some(&make_skill(10, 2, 1, 400, 24))), (52, 48));
        assert_eq!(compute_cluster_stand_x(400, 360, 52, 48, &[(470, 360), (900, 360)]), 435);
    }

    #[test]
    fn grape_picker_and_charm_options() {
        let mut st = SessionState::default();
        st.bag = vec![
            Some(ItemSlot { template_id: 380, quantity: 10, index_ui: 0, options: vec![] }),
            Some(ItemSlot { template_id: ITEM_NHO_XANH, quantity: 5, index_ui: 1, options: vec![] }),
            Some(ItemSlot { template_id: ITEM_NHO_TIM, quantity: 2, index_ui: 2, options: vec![] }),
        ];
        assert_eq!(pick_grape_bag_slot(&st, 10, "auto"), Some(2));
        assert_eq!(pick_grape_bag_slot(&st, 18, "auto"), Some(1));
        assert_eq!(pick_grape_bag_slot(&st, 5, "green"), Some(1));
        assert_eq!(pick_grape_bag_slot(&st, 19, "purple"), Some(2));

        let opts = vec![
            ItemOption { id: OPT_REMAIN_DAY, param: 1 },
            ItemOption { id: OPT_REMAIN_HOUR, param: 2 },
            ItemOption { id: OPT_REMAIN_MIN, param: 30 },
        ];
        assert_eq!(compute_remain_minutes(&opts), 1590);
        // Verify Service.buyItem wire format parity: 3 bytes when qty<=1, 5 bytes when qty>1
        assert_eq!(tx::buy_item(1, 521, 0).data.len(), 3);
        assert_eq!(tx::buy_item(1, 521, 1).data.len(), 3);
        assert_eq!(tx::buy_item(1, 521, 5).data.len(), 5);
    }
}
