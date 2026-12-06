# Spec: MOD X · H TEAM — Auto Up CSKB v2.5.0 (Clean-Room Hybrid)

## 1. Provenance & Architecture
- **100% Clean-Room Hybrid stack (zero legacy 32-bit client / zero third-party skeletons):**
  - **Control Plane:** Go QLTK (`ModX_HTeam_AutoUpCSKB.exe`), Web UI `127.0.0.1:20299`, NDJSON Hub `127.0.0.1:20298`, TradeHub 1-1 coordinator (`internal/tradehub`), Tray 24/7, Watchdog (auto-relogs `farmer` only; keeps `storage`/`supplier` dormant until TradeHub wakes them), Smart Maintenance, Captcha Solver, Telegram Bot.
  - **Mode 1 (`👁 Chạy hiện tab`):** `.NET 10` Win32 `game\NroClient250.exe` (`Mod\Cskb\*`), `--stdin-launch` JSON handoff (`extra.customIpc = "1"`), zero credentials on CLI.
  - **Mode 2 (`👻 Chạy ẩn tab`):** Single Rust Tokio IOCP multi-session process `game\nro-swarm.exe --daemon --assets <resDir>` (~1 MB RAM/acc, 0 windows, 0 GDI), supporting all 3 roles + full `cmd -86` (`giaodich`) 1-1 trade engine!
  - **Run Picker Modal:** Clicking Start (row, bulk, or `StartAllFarmers`) opens `[1] 👁 Chạy hiện tab` vs `[2] 👻 Chạy ẩn tab (Siêu nhẹ)`.

## 2. Wire Protocol & TradeHub Contract (`127.0.0.1:20298`)
- Handshake: `hello` with `sig = fnv64a("MOD X:H TEAM:HX9#2026!HTEAM@MODX:C:" + account_id)` and `role`.
- Client -> Hub messages (`ClientMsg{type, account_id, username, role, pid, sig, payload}`):
  - `telemetry`: `TelemetryPayload` (incl. `bag_cskb`, `box_cskb`, `bag_maydo`, `box_maydo`, `maydo_buff_active`, `tdlt_active`, `fsm_state`, `status_text`).
  - `trade_request`: `kind` (`deposit_cskb` | `refill_maydo`), `need_deposit_cskb`, `need_refill_maydo`, `char_id`, `char_name`, `bag_cskb`, `bag_maydo`, `bag_free`.
  - `meet_zone_locked` / `meet_zone_failed`: `session_id`, `meet_map_id`, `meet_zone_id`, `zone_players`, `zone_max` / `reason`.
  - `trade_progress`: `session_id`, `stage` (`arrived` | `invited` | `accepted` | `items_put` | `locked` | `confirmed` | `completed` | `cancelled`), `actual_qty`, `giver_after_bag`, `receiver_after_bag`, `receiver_after_box`, `reason`.
  - `inventory_synced`: `char_id`, `char_name`, `bag_cskb`, `box_cskb`, `bag_maydo`, `box_maydo`, `bag_free`, `box_free`, `storage_full`, `supplier_empty`, `ready_to_sleep`, `reason`.
  - `event` & `captcha`.
- Hub -> Client commands (`ServerCmd{cmd, data}`):
  - `session_sync`, `config_sync`, `trade_assign`, `trade_zone_update`, `trade_cancel`, `post_trade_action` (`store_and_sleep` | `sleep` | `stay_for_next` | `return_farm`), `sync_inventory`, `switch_zone`, `switch_farm_zone`, `pause`, `resume`, `captcha_answer`, `exit`.

## 3. Core Game Logic & Trade Security Invariants
- Verified IDs: `ITEM_MAY_DO = 379` (buff icon `2758`), `ITEM_CSKB = 380`, `ITEM_TDLT = 521` (`1523`, `1524`, buff icon `4387`), Future maps `92..103` (excluding 95, 101), Meet maps `5` (Đảo Kame) / `84` (Siêu thị), Santa NPC `39` on Map 5.
- **Strict 1-1 Partner Lock (`cmd -86` `giaodich`):**
  - Incoming `action == 0` invite accepted ONLY when an active `trade_assign` exists and `inviter_char_id == partner_char_id` (or exact `partner_char_name` when `partner_char_id == 0`). All stranger invites are rejected/ignored.
  - Receiver verifies partner's locked offer (`action == 6`): non-empty, every item has `template_id == assignment.item_id`, `bag_before + offered_qty <= max_stack`; aborts (`action == 3`) immediately on mismatch.
  - Trade timeout watchdog (`trade_timeout_sec`) + panel stuck watchdog (35s).
- **3 Roles:**
  - `farmer`: Survive (return town on death, eat bean by HP/MP %), send `trade_request` when `bag_cskb >= cskb_deposit_trigger` or `bag_maydo <= maydo_refill_trigger`, optional Santa TDLT buyer (Map 5 NPC 39), navigate to Future map (`farm_map_id`), split/lock zone, dodge boss/PK, activate Máy Dò (379) only on Future maps, prioritize picking CSKB (380), grind mobs (skipping super mobs if configured), anti-AFK.
  - `storage`: Dormant until TradeHub wakes; pre-store CSKB to home box (`getItem(1, idx)`), meet at quiet zone, receive CSKB (strict partner check), post-trade `store_and_sleep` -> `inventory_synced(ready_to_sleep: true)` -> clean exit.
  - `supplier`: Dormant until TradeHub wakes; withdraw Máy Dò (379) from home box (`getItem(0, idx)`), meet at quiet zone, give target qty to paired farmer, post-trade `sleep` -> `inventory_synced(ready_to_sleep: true)` -> clean exit.

## 4. Verification Gates
- Tier 1: `.NET 10 --selftest | Out-Host` (`MODKIT_SELFTEST: ALL PASS`, `RC=0`), `cargo test` (`cmd -86` codec, partner lock, offer verification, CSKB FSM), `go test -count=1 ./...` (including `internal/tradehub`), `node --check frontend/js/*.js`.
- Tier 2: Build 3 EXEs (`ModX_HTeam_AutoUpCSKB.exe`, `NroClient250.exe`, `nro-swarm.exe`) zero path leaks; 6-gate source + 3-EXE binary scan = 0 hits; ZIP (`ModX_HTeam_AutoUpCSKB_v250_Public.zip`) `SENSITIVE=0`.
- Tier 3: Live TeaMobi read-only smoke test (`live_smoke`) verifying real TCP handshake, login, map/zone/HP/power telemetry (`LIVE_SMOKE_OK`).
