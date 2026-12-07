use crate::bot::fsm::{count_bag_item, count_box_item};
use crate::bot::profile::{FarmProfile, ITEM_CSKB, ITEM_MAY_DO};
use crate::state::SessionState;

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
    pub fn event(kind: &str, message: String) -> Self {
        Self::Event(BotEvent { kind: kind.into(), message })
    }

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
