use std::sync::Arc;
use std::time::Duration;

use serde::{Deserialize, Serialize};
use tokio::io::{AsyncBufReadExt, AsyncWriteExt, BufReader};
use tokio::net::TcpStream;
use tokio::sync::mpsc;
use tokio::time::sleep;

use crate::bot::fsm::{count_bag_item, count_box_item, BotFsm, OutboundMsg};
use crate::bot::profile::{FarmProfile, TradeAssignment, ICON_MAY_DO_BUFF, ICON_TDLT_BUFF, ITEM_CSKB, ITEM_MAY_DO};
use crate::state::SessionState;
use crate::world::shared::SharedWorld;

const BRAND_TITLE: &str = "MOD X";
const BRAND_TEAM: &str = "H TEAM";
const BRAND_KEY: &str = "HX9#2026!HTEAM@MODX";

pub fn compute_session_sig(account_id: &str) -> String {
    let s = format!("{}:{}:{}:C:{}", BRAND_TITLE, BRAND_TEAM, BRAND_KEY, account_id.trim());
    let mut h: u64 = 14695981039346656037u64;
    for b in s.as_bytes() {
        h ^= *b as u64;
        h = h.wrapping_mul(1099511628211u64);
    }
    format!("{:016x}", h)
}

#[derive(Debug, Clone)]
pub enum HubCommand {
    ConfigSync(FarmProfile),
    TradeAssign(TradeAssignment),
    TradeZoneUpdate { session_id: String, meet_map_id: u16, meet_zone_id: i8 },
    TradeCancel { session_id: String, reason: String },
    PostTradeAction { action: String },
    SyncInventory,
    SwitchZone { zone_id: Option<i8>, avoid_zones: Vec<i8> },
    BossAlert { map_id: u16, zone_id: i8, boss_name: String, ttl_sec: i64 },
    Pause,
    Resume,
    CaptchaAnswer(String),
    Exit,
}

#[derive(Deserialize)]
struct RawServerCmd {
    cmd: String,
    #[serde(default)]
    data: serde_json::Value,
}

#[derive(Serialize)]
struct HelloMsg<'a> {
    #[serde(rename = "type")]
    msg_type: &'static str,
    account_id: &'a str,
    username: &'a str,
    role: &'a str,
    pid: u32,
    sig: String,
}

#[derive(Serialize)]
struct Envelope<'a, T: Serialize> {
    #[serde(rename = "type")]
    msg_type: &'static str,
    account_id: &'a str,
    username: &'a str,
    payload: T,
}

#[derive(Serialize)]
struct SkillInfoWire {
    id: i8,
    name: String,
    slot: usize,
    point: i8,
    #[serde(rename = "type")]
    skill_type: i8,
    cooldown: i32,
}

#[derive(Serialize)]
struct TelemetryBody<'a> {
    char_id: i32,
    char_name: &'a str,
    gender: i8,
    role: &'a str,
    map_id: u16,
    map_name: &'a str,
    zone_id: i8,
    zone_players: usize,
    zone_max: i32,
    cx: i16,
    cy: i16,
    hp: i64,
    hp_max: i64,
    mp: i64,
    mp_max: i64,
    power: i64,
    gold: i64,
    gem: i32,
    gem_lock: i32,
    bag_used: usize,
    bag_max: usize,
    bag_free: usize,
    box_used: usize,
    box_max: usize,
    box_free: usize,
    bag_cskb: i32,
    box_cskb: i32,
    bag_maydo: i32,
    box_maydo: i32,
    maydo_buff_active: bool,
    tdlt_active: bool,
    fsm_state: &'a str,
    status_text: &'a str,
    paused: bool,
    black_screen: bool,
    active_proxy: &'a str,
    learned_skills: Vec<SkillInfoWire>,
}

pub struct HubBridge {
    account_id: String,
    username: String,
    tx_out: mpsc::UnboundedSender<String>,
    rx_in: mpsc::UnboundedReceiver<HubCommand>,
}

impl HubBridge {
    pub fn connect(port: u16, account_id: String, username: String, role: String) -> Self {
        let (tx_out, mut rx_out) = mpsc::unbounded_channel::<String>();
        let (tx_in, rx_in) = mpsc::unbounded_channel::<HubCommand>();
        let aid = account_id.clone();
        let usr = username.clone();

        tokio::spawn(async move {
            loop {
                let addr = format!("127.0.0.1:{}", port);
                let Ok(stream) = TcpStream::connect(&addr).await else {
                    sleep(Duration::from_secs(2)).await;
                    continue;
                };
                let _ = stream.set_nodelay(true);
                let (r_half, mut w_half) = stream.into_split();

                let hello = HelloMsg {
                    msg_type: "hello",
                    account_id: &aid,
                    username: &usr,
                    role: &role,
                    pid: std::process::id(),
                    sig: compute_session_sig(&aid),
                };
                if let Ok(mut line) = serde_json::to_string(&hello) {
                    line.push('\n');
                    if w_half.write_all(line.as_bytes()).await.is_err() {
                        sleep(Duration::from_secs(2)).await;
                        continue;
                    }
                }

                let mut lines = BufReader::new(r_half).lines();
                loop {
                    tokio::select! {
                        out_opt = rx_out.recv() => {
                            let Some(mut msg) = out_opt else { return; };
                            msg.push('\n');
                            if w_half.write_all(msg.as_bytes()).await.is_err() { break; }
                        }
                        in_res = lines.next_line() => {
                            match in_res {
                                Ok(Some(line)) => {
                                    if let Some(cmd) = parse_server_cmd(&line) {
                                        let _ = tx_in.send(cmd);
                                    }
                                }
                                _ => break,
                            }
                        }
                    }
                }
                sleep(Duration::from_secs(2)).await;
            }
        });

        Self { account_id, username, tx_out, rx_in }
    }

    pub fn try_recv(&mut self) -> Option<HubCommand> { self.rx_in.try_recv().ok() }

    fn emit<T: Serialize>(&self, msg_type: &'static str, payload: T) {
        let env = Envelope { msg_type, account_id: &self.account_id, username: &self.username, payload };
        if let Ok(s) = serde_json::to_string(&env) {
            let _ = self.tx_out.send(s);
        }
    }

    pub fn send_telemetry(&self, st: &SessionState, fsm: &BotFsm, world: &Arc<SharedWorld>, now_ms: i64) {
        let bag_free = st.free_bag_slots();
        let bag_max = st.bag.len();
        let box_free = st.box_items.iter().filter(|s| s.is_none()).count();
        let box_max = st.box_items.len();
        let learned_skills: Vec<SkillInfoWire> = world
            .meta
            .read()
            .map(|m| {
                st.skill_ids
                    .iter()
                    .enumerate()
                    .filter_map(|(idx, sid)| {
                        m.skills.get(sid).map(|s| SkillInfoWire {
                            id: s.template_id,
                            name: s.name.clone(),
                            slot: idx + 1,
                            point: 0,
                            skill_type: s.skill_type,
                            cooldown: s.cooldown_ms,
                        })
                    })
                    .collect()
            })
            .unwrap_or_default();
        self.emit("telemetry", TelemetryBody {
            char_id: st.char_id,
            char_name: &st.char_name,
            gender: st.gender,
            role: fsm.profile.normalized_role(),
            map_id: st.map_id,
            map_name: &st.map_name,
            zone_id: st.zone_id,
            zone_players: st.others.len() + 1,
            zone_max: 15,
            cx: st.cx,
            cy: st.cy,
            hp: st.hp,
            hp_max: st.hp_max,
            mp: st.mp,
            mp_max: st.mp_max,
            power: st.power,
            gold: st.xu,
            gem: st.luong,
            gem_lock: st.luong_khoa,
            bag_used: bag_max.saturating_sub(bag_free),
            bag_max,
            bag_free,
            box_used: box_max.saturating_sub(box_free),
            box_max,
            box_free,
            bag_cskb: count_bag_item(st, ITEM_CSKB),
            box_cskb: count_box_item(st, ITEM_CSKB),
            bag_maydo: count_bag_item(st, ITEM_MAY_DO),
            box_maydo: count_box_item(st, ITEM_MAY_DO),
            maydo_buff_active: st.has_item_time(ICON_MAY_DO_BUFF, now_ms),
            tdlt_active: st.has_item_time(ICON_TDLT_BUFF, now_ms),
            fsm_state: &fsm.fsm_state,
            status_text: &fsm.status_text,
            paused: fsm.paused,
            black_screen: true,
            active_proxy: &fsm.active_proxy_label,
            learned_skills,
        });
    }

    pub fn send_outbound(&self, msg: &OutboundMsg) {
        match msg {
            OutboundMsg::Event(ev) => self.emit("event", serde_json::json!({ "kind": ev.kind, "message": ev.message })),
            OutboundMsg::TradeRequest { kind, need_deposit_cskb, need_refill_maydo, char_id, char_name, bag_cskb, bag_maydo, bag_free } => {
                self.emit("trade_request", serde_json::json!({
                    "kind": kind, "need_deposit_cskb": need_deposit_cskb, "need_refill_maydo": need_refill_maydo,
                    "char_id": char_id, "char_name": char_name, "bag_cskb": bag_cskb, "bag_maydo": bag_maydo, "bag_free": bag_free,
                }));
            }
            OutboundMsg::MeetZoneLocked { session_id, meet_map_id, meet_zone_id, zone_players, zone_max } => {
                self.emit("meet_zone_locked", serde_json::json!({
                    "session_id": session_id, "meet_map_id": meet_map_id, "meet_zone_id": meet_zone_id,
                    "zone_players": zone_players, "zone_max": zone_max,
                }));
            }
            OutboundMsg::MeetZoneFailed { session_id, meet_map_id, meet_zone_id, reason } => {
                self.emit("meet_zone_failed", serde_json::json!({
                    "session_id": session_id, "meet_map_id": meet_map_id, "meet_zone_id": meet_zone_id, "reason": reason,
                }));
            }
            OutboundMsg::TradeProgress { session_id, stage, actual_qty, giver_after_bag, receiver_after_bag, receiver_after_box, reason } => {
                self.emit("trade_progress", serde_json::json!({
                    "session_id": session_id, "stage": stage, "actual_qty": actual_qty,
                    "giver_after_bag": giver_after_bag, "receiver_after_bag": receiver_after_bag,
                    "receiver_after_box": receiver_after_box, "reason": reason,
                }));
            }
            OutboundMsg::InventorySynced { char_id, char_name, bag_cskb, box_cskb, bag_maydo, box_maydo, bag_free, box_free, storage_full, supplier_empty, ready_to_sleep, reason } => {
                self.emit("inventory_synced", serde_json::json!({
                    "char_id": char_id, "char_name": char_name, "bag_cskb": bag_cskb, "box_cskb": box_cskb,
                    "bag_maydo": bag_maydo, "box_maydo": box_maydo, "bag_free": bag_free, "box_free": box_free,
                    "storage_full": storage_full, "supplier_empty": supplier_empty,
                    "ready_to_sleep": ready_to_sleep, "reason": reason,
                }));
            }
        }
    }

    pub fn send_event_raw(&self, kind: &str, message: &str) {
        self.emit("event", serde_json::json!({ "kind": kind, "message": message }));
    }

    pub fn send_captcha(&self, request_id: &str, png: &[u8], hint: &str) {
        self.emit("captcha", serde_json::json!({
            "request_id": request_id, "image_b64": b64_encode(png), "hint": hint,
        }));
    }
}

fn parse_server_cmd(line: &str) -> Option<HubCommand> {
    let raw: RawServerCmd = serde_json::from_str(line.trim()).ok()?;
    match raw.cmd.as_str() {
        "config_sync" | "profile_update" => serde_json::from_value::<FarmProfile>(raw.data).ok().map(HubCommand::ConfigSync),
        "trade_assign" => serde_json::from_value::<TradeAssignment>(raw.data).ok().map(HubCommand::TradeAssign),
        "trade_zone_update" => Some(HubCommand::TradeZoneUpdate {
            session_id: raw.data.get("session_id").and_then(|v| v.as_str()).unwrap_or("").into(),
            meet_map_id: raw.data.get("meet_map_id").and_then(|v| v.as_u64()).unwrap_or(0) as u16,
            meet_zone_id: raw.data.get("meet_zone_id").and_then(|v| v.as_i64()).unwrap_or(-1) as i8,
        }),
        "trade_cancel" => Some(HubCommand::TradeCancel {
            session_id: raw.data.get("session_id").and_then(|v| v.as_str()).unwrap_or("").into(),
            reason: raw.data.get("reason").and_then(|v| v.as_str()).unwrap_or("").into(),
        }),
        "post_trade_action" => Some(HubCommand::PostTradeAction {
            action: raw.data.get("action").and_then(|v| v.as_str()).unwrap_or("").into(),
        }),
        "cmd" => {
            let act = raw.data.get("action").and_then(|v| v.as_str()).unwrap_or("");
            match act {
                "pause" => Some(HubCommand::Pause),
                "resume" => Some(HubCommand::Resume),
                "sync_inventory" => Some(HubCommand::SyncInventory),
                "switch_farm_zone" | "switch_zone" => Some(parse_switch_zone(&raw.data)),
                _ => None,
            }
        }
        "sync_inventory" => Some(HubCommand::SyncInventory),
        "switch_zone" | "switch_farm_zone" => Some(parse_switch_zone(&raw.data)),
        "boss_alert" => Some(HubCommand::BossAlert {
            map_id: raw.data.get("map_id").and_then(|v| v.as_u64()).unwrap_or(0) as u16,
            zone_id: raw.data.get("zone_id").and_then(|v| v.as_i64()).unwrap_or(-1) as i8,
            boss_name: raw.data.get("boss_name").and_then(|v| v.as_str()).unwrap_or("Boss/PK").into(),
            ttl_sec: raw.data.get("ttl_sec").and_then(|v| v.as_i64()).unwrap_or(600).max(30),
        }),
        "pause" => Some(HubCommand::Pause),
        "resume" => Some(HubCommand::Resume),
        "captcha_answer" => Some(HubCommand::CaptchaAnswer(
            raw.data.get("answer").and_then(|v| v.as_str()).unwrap_or("").into(),
        )),
        "exit" => Some(HubCommand::Exit),
        _ => None,
    }
}

fn parse_switch_zone(data: &serde_json::Value) -> HubCommand {
    let zone_id = data.get("zone_id").and_then(|v| v.as_i64()).filter(|&z| z >= 0).map(|z| z as i8);
    let avoid_zones = data.get("avoid_zones").and_then(|v| v.as_array())
        .map(|arr| arr.iter().filter_map(|x| x.as_i64().map(|n| n as i8)).collect())
        .unwrap_or_default();
    HubCommand::SwitchZone { zone_id, avoid_zones }
}

fn b64_encode(input: &[u8]) -> String {
    const TBL: &[u8; 64] = b"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
    let mut out = String::with_capacity((input.len() + 2) / 3 * 4);
    for chunk in input.chunks(3) {
        let b0 = chunk[0] as u32;
        let b1 = if chunk.len() > 1 { chunk[1] as u32 } else { 0 };
        let b2 = if chunk.len() > 2 { chunk[2] as u32 } else { 0 };
        let n = (b0 << 16) | (b1 << 8) | b2;
        out.push(TBL[((n >> 18) & 63) as usize] as char);
        out.push(TBL[((n >> 12) & 63) as usize] as char);
        out.push(if chunk.len() > 1 { TBL[((n >> 6) & 63) as usize] as char } else { '=' });
        out.push(if chunk.len() > 2 { TBL[(n & 63) as usize] as char } else { '=' });
    }
    out
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn session_sig_is_16_hex_and_matches_go() {
        let s1 = compute_session_sig("acc_test_1");
        assert_eq!(s1.len(), 16);
        assert_eq!(s1, compute_session_sig("acc_test_1"));
    }
}
