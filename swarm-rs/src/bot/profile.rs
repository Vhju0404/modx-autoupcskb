use serde::Deserialize;

pub const ITEM_MAY_DO: i16 = 379;
pub const ICON_MAY_DO_BUFF: i16 = 2758;
pub const ITEM_CSKB: i16 = 380;
pub const ITEM_TDLT: i16 = 521;
pub const ITEM_TDLT_ALT1: i16 = 1523;
pub const ITEM_TDLT_ALT2: i16 = 1524;
pub const ICON_TDLT_BUFF: i16 = 4387;
pub const ITEM_NHO_TIM: i16 = 211;
pub const ITEM_NHO_XANH: i16 = 212;
pub const OPT_REMAIN_DAY: i16 = 63;
pub const OPT_REMAIN_HOUR: i16 = 64;
pub const OPT_REMAIN_MIN: i16 = 65;
pub const MAP_DAO_KAME: u16 = 5;
pub const MAP_SIEU_THI: u16 = 84;
pub const NPC_BA_HAT_MIT: i16 = 21;
pub const NPC_SANTA: i16 = 39;

pub fn is_future_map(map_id: u16) -> bool {
    matches!(map_id, 92 | 93 | 94 | 96 | 97 | 98 | 99 | 100 | 102 | 103)
}

pub fn is_tdlt_item(tpl_id: i16) -> bool {
    matches!(tpl_id, ITEM_TDLT | ITEM_TDLT_ALT1 | ITEM_TDLT_ALT2)
}

#[derive(Clone, Debug, Deserialize)]
#[serde(default)]
pub struct CskbSettings {
    pub farm_map_id: i32,
    pub farm_zone_id: i32,
    pub farm_zone_mode: String,
    pub lock_zone: bool,
    pub change_zone_no_mob: bool,
    pub skip_super_mob: bool,
    pub auto_goback: bool,
    pub maydo_interval_min: i32,
    pub use_tdlt_if_have: bool,
    pub auto_buy_tdlt: bool,
    pub tdlt_item_id: i16,
    pub tdlt_buy_qty: i32,
    pub eat_bean_hp_pct: i32,
    pub eat_bean_mp_pct: i32,
    pub auto_eat_grape: bool,
    pub eat_grape_stamina_pct: i32,
    pub grape_preference: String,
    pub auto_buy_charm: bool,
    pub charm_duration: String,
    pub charm_item_ids: Vec<i16>,
    pub attack_skill_mode: String,
    pub attack_skill_slots: String,
    pub attack_skill_ids: Vec<i8>,
    pub dodge_boss_pk: bool,
    pub pause_when_no_maydo: bool,
    pub auto_ask_clan_bean: bool,
    pub max_stack: i32,
    pub cskb_deposit_trigger: i32,
    pub deposit_clean_remainder: bool,
    pub maydo_refill_trigger: i32,
    pub maydo_default_quota: i32,
    pub meet_map_id: u16,
    pub meet_zone_id: i8,
    pub trade_timeout_sec: i32,
    pub anti_afk_mode: String,
}

impl Default for CskbSettings {
    fn default() -> Self {
        Self {
            farm_map_id: 92,
            farm_zone_id: -1,
            farm_zone_mode: "auto_split".into(),
            lock_zone: false,
            change_zone_no_mob: false,
            skip_super_mob: true,
            auto_goback: true,
            maydo_interval_min: 35,
            use_tdlt_if_have: true,
            auto_buy_tdlt: false,
            tdlt_item_id: ITEM_TDLT,
            tdlt_buy_qty: 1,
            eat_bean_hp_pct: 25,
            eat_bean_mp_pct: 20,
            auto_eat_grape: true,
            eat_grape_stamina_pct: 20,
            grape_preference: "auto".into(),
            auto_buy_charm: false,
            charm_duration: "1h".into(),
            charm_item_ids: vec![213, 214, 219],
            attack_skill_mode: "melee_only".into(),
            attack_skill_slots: "1".into(),
            attack_skill_ids: vec![0, 2, 4, 17],
            dodge_boss_pk: true,
            pause_when_no_maydo: true,
            auto_ask_clan_bean: false,
            max_stack: 999,
            cskb_deposit_trigger: 999,
            deposit_clean_remainder: false,
            maydo_refill_trigger: 1,
            maydo_default_quota: 200,
            meet_map_id: MAP_DAO_KAME,
            meet_zone_id: -1,
            trade_timeout_sec: 100,
            anti_afk_mode: "nudge".into(),
        }
    }
}

#[derive(Clone, Debug, Deserialize)]
#[serde(default)]
pub struct FarmProfile {
    pub role: String, // "farmer" | "storage" | "supplier"
    pub maydo_quota: i32,
    pub farm_map_id: i32,
    pub farm_zone_id: i32,
    pub avoid_farm_zones: Vec<i8>,
    pub preferred_gender: i8,
    pub char_name_prefix: String,
    pub settings: CskbSettings,
}

impl Default for FarmProfile {
    fn default() -> Self {
        Self {
            role: "farmer".into(),
            maydo_quota: 0,
            farm_map_id: -1,
            farm_zone_id: -1,
            avoid_farm_zones: Vec::new(),
            preferred_gender: -1,
            char_name_prefix: String::new(),
            settings: CskbSettings::default(),
        }
    }
}

impl FarmProfile {
    pub fn effective_farm_map(&self) -> u16 {
        if self.farm_map_id >= 0 {
            self.farm_map_id as u16
        } else if self.settings.farm_map_id >= 0 {
            self.settings.farm_map_id as u16
        } else {
            92
        }
    }

    pub fn effective_farm_zone(&self) -> i8 {
        if self.farm_zone_id >= 0 {
            self.farm_zone_id as i8
        } else if self.settings.farm_zone_id >= 0 {
            self.settings.farm_zone_id as i8
        } else {
            -1
        }
    }

    pub fn normalized_role(&self) -> &str {
        match self.role.trim() {
            "storage" => "storage",
            "supplier" => "supplier",
            _ => "farmer",
        }
    }
}

#[derive(Clone, Debug, Deserialize)]
pub struct TradeAssignment {
    pub session_id: String,
    #[serde(default = "default_kind")]
    pub kind: String,
    #[serde(default = "default_item")]
    pub item_id: i16,
    #[serde(default = "default_side")]
    pub side: String,
    #[serde(default)]
    pub partner_account_id: String,
    #[serde(default)]
    pub partner_char_id: i32,
    #[serde(default)]
    pub partner_char_name: String,
    #[serde(default)]
    pub qty: i32,
    #[serde(default = "default_max_stack")]
    pub max_stack: i32,
    #[serde(default = "default_meet_map")]
    pub meet_map_id: u16,
    #[serde(default = "neg_one_i8")]
    pub meet_zone_id: i8,
    #[serde(default)]
    pub is_zone_picker: bool,
    #[serde(default = "default_timeout")]
    pub timeout_sec: i32,
    #[serde(default)]
    pub pre_action: String,
}

fn default_kind() -> String { "deposit_cskb".into() }
fn default_item() -> i16 { ITEM_CSKB }
fn default_side() -> String { "giver".into() }
fn default_max_stack() -> i32 { 999 }
fn default_meet_map() -> u16 { MAP_DAO_KAME }
fn neg_one_i8() -> i8 { -1 }
fn default_timeout() -> i32 { 100 }

impl TradeAssignment {
    pub fn is_giver(&self) -> bool {
        self.side.eq_ignore_ascii_case("giver")
    }
}
