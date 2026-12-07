use std::sync::Arc;

use crate::bot::profile::CskbSettings;
use crate::proto::codec::Packet;
use crate::proto::tx;
use crate::state::SessionState;
use crate::world::shared::{SharedWorld, SkillMeta};

#[derive(Default)]
pub struct SupportComboRunner {
    last_cast_at: i64,
    charge_start_at: i64,
    charge_tick_at: i64,
    charging_regen: bool,
}

impl SupportComboRunner {
    pub fn reset_on_map_change(&mut self) {
        self.charging_regen = false;
        self.charge_start_at = 0;
        self.charge_tick_at = 0;
    }

    pub fn try_tick(
        &mut self,
        st: &mut SessionState,
        world: &Arc<SharedWorld>,
        cfg: &CskbSettings,
        has_mob_near_250: bool,
        now_ms: i64,
        pkts: &mut Vec<Packet>,
    ) -> bool {
        if !cfg.attack_skill_mode.eq_ignore_ascii_case("slots") || cfg.attack_skill_ids.is_empty() {
            return false;
        }
        let hp_pct = st.hp_percent();
        let mp_pct = st.mp_percent();

        if self.charging_regen {
            if (hp_pct >= 92 && mp_pct >= 90) || now_ms - self.charge_start_at >= 5000 || !cfg.attack_skill_ids.contains(&8) {
                pkts.push(tx::skill_not_focus(3));
                self.charging_regen = false;
                st.selected_skill_tpl = -1;
                return false;
            }
            if now_ms - self.charge_tick_at >= 600 {
                self.charge_tick_at = now_ms;
                pkts.push(tx::skill_not_focus(2));
            }
            return true;
        }

        if now_ms - self.last_cast_at < 900 {
            return false;
        }
        let Ok(meta) = world.meta.read() else { return false };
        let learned: Vec<SkillMeta> = st.skill_ids.iter().filter_map(|sid| meta.skills.get(sid).cloned()).collect();
        drop(meta);

        let priority: [i8; 8] = [7, 19, 13, 21, 12, 6, 8, 14];
        for id in priority {
            if !cfg.attack_skill_ids.contains(&id) {
                continue;
            }
            let Some(sk) = learned.iter().find(|s| s.template_id == id) else {
                continue;
            };
            if !is_support_ready(st, sk, now_ms) {
                continue;
            }
            let should_cast = match id {
                7 => hp_pct <= 85 || mp_pct <= 80,
                19 | 13 | 21 | 12 => true,
                6 => has_mob_near_250,
                8 => hp_pct <= 60 || mp_pct <= 35,
                14 => hp_pct >= 70 && has_mob_near_250,
                _ => false,
            };
            if !should_cast {
                continue;
            }

            self.last_cast_at = now_ms;
            st.skill_last_use_ms.insert(sk.skill_id, now_ms);
            pkts.push(tx::select_skill(id as i16));
            st.selected_skill_tpl = -1;
            match id {
                7 => pkts.push(tx::attack_char(st.char_id, st.cdir)),
                6 => pkts.push(tx::skill_not_focus(0)),
                8 => {
                    pkts.push(tx::skill_not_focus(1));
                    self.charging_regen = true;
                    self.charge_start_at = now_ms;
                    self.charge_tick_at = now_ms;
                }
                12 => pkts.push(tx::skill_not_focus(8)),
                13 => pkts.push(tx::skill_not_focus(6)),
                14 => pkts.push(tx::skill_not_focus(7)),
                19 => pkts.push(tx::skill_not_focus(9)),
                21 => pkts.push(tx::skill_not_focus(10)),
                _ => {}
            }
            return true;
        }
        false
    }
}

fn is_support_ready(st: &SessionState, s: &SkillMeta, now_ms: i64) -> bool {
    let last = st.skill_last_use_ms.get(&s.skill_id).copied().unwrap_or(0);
    let cd = (s.cooldown_ms as i64 + 80).max(1500);
    if now_ms - last < cd {
        return false;
    }
    let need_mp = match s.mana_use_type {
        2 => 1,
        1 => (st.mp_max * (s.mana_use as i64)) / 100,
        _ => s.mana_use as i64,
    };
    st.mp >= need_mp
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::path::Path;

    fn mk_sk(skill_id: i16, tpl: i8, stype: i8, cd: i32) -> SkillMeta {
        SkillMeta {
            skill_id, template_id: tpl, name: format!("Sk{}", tpl), skill_type: stype,
            mana_use_type: 0, mana_use: 5, cooldown_ms: cd, dx: 100, dy: 100, max_fight: 1, damage: 100,
        }
    }

    #[test]
    fn support_combo_heals_and_casts_egg_and_shield() {
        let world = Arc::new(SharedWorld::load(Path::new("nonexistent")));
        {
            let mut m = world.meta.write().unwrap();
            m.skills.insert(70, mk_sk(70, 7, 2, 30_000));
            m.skills.insert(120, mk_sk(120, 12, 3, 360_000));
            m.skills.insert(190, mk_sk(190, 19, 3, 75_000));
        }
        let mut st = SessionState::default();
        st.char_id = 42;
        st.hp = 70;
        st.hp_max = 100;
        st.mp = 100;
        st.mp_max = 100;
        st.skill_ids = vec![70, 120, 190];

        let mut cfg = CskbSettings::default();
        cfg.attack_skill_mode = "slots".into();
        cfg.attack_skill_ids = vec![17, 7, 12, 19];

        let mut runner = SupportComboRunner::default();
        let mut pkts = Vec::new();
        assert!(runner.try_tick(&mut st, &world, &cfg, true, 500_000, &mut pkts));
        assert_eq!(pkts[0].cmd, 34); // select_skill(7)
        assert_eq!(pkts[1].cmd, -60); // attack_char(self) = heal

        pkts.clear();
        assert!(runner.try_tick(&mut st, &world, &cfg, true, 501_500, &mut pkts));
        assert_eq!(pkts[0].cmd, 34); // select_skill(19)
        assert_eq!(pkts[1].cmd, -45); // skill_not_focus(9) = shield
        assert_eq!(pkts[1].data, vec![9]);

        pkts.clear();
        assert!(runner.try_tick(&mut st, &world, &cfg, true, 503_000, &mut pkts));
        assert_eq!(pkts[0].cmd, 34); // select_skill(12)
        assert_eq!(pkts[1].cmd, -45); // skill_not_focus(8) = egg
        assert_eq!(pkts[1].data, vec![8]);
    }
}
