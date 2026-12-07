use std::collections::HashMap;

use crate::state::SessionState;
use crate::text::fold_vi;

pub const DEFAULT_BOSS_BLACKLIST_MS: i64 = 600_000; // 10 phút
const REPORT_DEDUPE_MS: i64 = 25_000;
const DEATH_WINDOW_MS: i64 = 300_000; // 5 phút

const KNOWN_BOSS_TOKENS: &[&str] = &[
    "blackgoku", "superblack", "zamas", "bohung", "sieuxen", "xenbohung",
    "android", "drkore", "drgero", "kingkong", "fide", "cooler", "broly",
    "kuku", "mapdaudinh", "rambo", "tieudoi", "so1", "so2", "so3", "so4",
    "hirudegarn", "cumber", "chilled", "xinho", "cell",
];

pub fn is_known_boss_name(raw: &str) -> bool {
    let trim = raw.trim();
    if trim.is_empty() || trim.starts_with('$') || trim.starts_with('#') {
        return false;
    }
    let f = fold_vi(trim);
    if f.is_empty() || f.contains("detu") {
        return false;
    }
    if f == "pic" || f == "poc" {
        return true;
    }
    KNOWN_BOSS_TOKENS.iter().any(|tok| f.contains(tok))
}

pub fn is_hostile_boss_or_pk(
    my_char_id: i32,
    other_char_id: i32,
    other_name: &str,
    other_type_pk: i8,
    other_is_die: bool,
    other_hp: i64,
) -> bool {
    if other_is_die || other_hp <= 0 || other_char_id == my_char_id {
        return false;
    }
    if other_type_pk == 5 || other_type_pk == 3 {
        return true;
    }
    if other_char_id < 0 && is_known_boss_name(other_name) {
        return true;
    }
    false
}

#[derive(Default)]
pub struct BossRadar {
    blocked_until: HashMap<(u16, i8), i64>,
    reported_at: HashMap<(u16, i8), i64>,
    death_times: HashMap<(u16, i8), Vec<i64>>,
}

impl BossRadar {
    pub fn detect_hostile_in_zone(&self, st: &SessionState) -> Option<String> {
        for c in &st.others {
            if is_hostile_boss_or_pk(st.char_id, c.char_id, &c.name, c.type_pk, c.is_die, c.hp) {
                let name = c.name.trim();
                return Some(if name.is_empty() { "Boss/PK".into() } else { name.into() });
            }
        }
        None
    }

    pub fn mark_zone_blocked(&mut self, map_id: u16, zone_id: i8, ttl_ms: i64, now_ms: i64) {
        if zone_id < 0 {
            return;
        }
        let until = now_ms + ttl_ms.max(30_000);
        let entry = self.blocked_until.entry((map_id, zone_id)).or_insert(0);
        if until > *entry {
            *entry = until;
        }
    }

    pub fn is_zone_blocked(&mut self, map_id: u16, zone_id: i8, now_ms: i64) -> bool {
        if let Some(&until) = self.blocked_until.get(&(map_id, zone_id)) {
            if until > now_ms {
                return true;
            }
            self.blocked_until.remove(&(map_id, zone_id));
        }
        false
    }

    pub fn should_report_to_hub(&mut self, map_id: u16, zone_id: i8, now_ms: i64) -> bool {
        if let Some(&prev) = self.reported_at.get(&(map_id, zone_id)) {
            if now_ms - prev < REPORT_DEDUPE_MS {
                return false;
            }
        }
        self.reported_at.insert((map_id, zone_id), now_ms);
        true
    }

    pub fn record_death_at(&mut self, map_id: u16, zone_id: i8, now_ms: i64) -> bool {
        if zone_id < 0 {
            return false;
        }
        let list = self.death_times.entry((map_id, zone_id)).or_default();
        list.retain(|&t| now_ms - t <= DEATH_WINDOW_MS);
        list.push(now_ms);
        if list.len() >= 2 {
            list.clear();
            self.mark_zone_blocked(map_id, zone_id, DEFAULT_BOSS_BLACKLIST_MS, now_ms);
            return true;
        }
        false
    }

    pub fn pick_fallback_safe_zone(&mut self, map_id: u16, current_zone: i8, avoid_zones: &[i8], now_ms: i64) -> i8 {
        let start: i8 = if current_zone >= 2 { ((current_zone - 2 + 3) % 13) + 2 } else { 2 };
        for off in 0..13i8 {
            let z = ((start - 2 + off) % 13) + 2;
            if z == current_zone || self.is_zone_blocked(map_id, z, now_ms) || avoid_zones.contains(&z) {
                continue;
            }
            return z;
        }
        for z in 2..=14i8 {
            if z != current_zone && !self.is_zone_blocked(map_id, z, now_ms) {
                return z;
            }
        }
        if current_zone == 2 { 3 } else { 2 }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn detects_black_goku_red_pk_and_ignores_pets() {
        assert!(is_hostile_boss_or_pk(100, 99999, "Black Goku 0", 5, false, 5_000_000));
        assert!(is_hostile_boss_or_pk(100, -15, "Black Goku 0", 0, false, 5_000_000));
        assert!(is_hostile_boss_or_pk(100, 555, "PKPlayer", 3, false, 100_000));
        assert!(!is_hostile_boss_or_pk(100, -100, "$De tu", 0, false, 100_000));
        assert!(!is_hostile_boss_or_pk(100, -100, "Đệ tử", 0, false, 100_000));
        assert!(!is_hostile_boss_or_pk(100, 99999, "Black Goku 0", 5, true, 0));

        let mut radar = BossRadar::default();
        assert!(!radar.record_death_at(92, 4, 10_000));
        assert!(radar.record_death_at(92, 4, 45_000));
        assert!(radar.is_zone_blocked(92, 4, 60_000));
        let fb = radar.pick_fallback_safe_zone(92, 4, &[7], 60_000);
        assert!(fb >= 2 && fb != 4 && fb != 7);
    }
}
