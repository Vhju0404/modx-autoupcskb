# PROTOCOL CONTRACT — MOD X · H TEAM — Auto Up CSKB 24/7

> **Single Source of Truth** dùng chung cho 3 mảng: **Go QLTK (`cskb-go`)**, **Client Mod C# (`cskb-mod`)**, và **Web UI (`cskb-ui`)**.
> Mọi tên trường JSON, gói Socket NDJSON, endpoint REST và hằng số game **bắt buộc khớp 1-1** với tài liệu này và `internal/model/types.go`.

---

## 1. Cổng mạng, Bảo mật & Quy ước chung

| Hạng mục | Giá trị cố định | Ghi chú |
|---|---|---|
| TCP Socket Hub (NDJSON) | `127.0.0.1:20298` | Chỉ bind loopback `127.0.0.1`, mỗi dòng 1 JSON kết thúc `\n` (UTF-8 no BOM) |
| Web UI / REST / SSE | `http://127.0.0.1:20299` | Tự tăng tối đa +20 nếu bận; Tray & UI dùng đúng port thực tế |
| Thư mục dữ liệu cục bộ | `data/` | `accounts.json`, `settings.json`, `trade_history.json`, `proxies.json`, `servers.json`, `.vault.key` (AES-256-GCM) |
| Auto Captcha | `https://antibug.online/api/solve-text` (mặc định) | Client chụp PNG raw `case -85` gửi `captcha` qua Socket -> Go giải bằng HTTPS -> trả `captcha_answer`. Không có hệ thống khóa license |
| MOD X Integrity | `internal/store/layout_cache.go` + `assets/emblem.png` | **Giữ nguyên byte-for-byte** cho SHA-256 & handshake `ComputeSessionSig` / `ComputeServerAck`. Nhãn hiển thị CSKB (Tray/Title/Notify) dùng chuỗi CSKB riêng (`Auto Up CSKB 24/7`) |

### Hằng số Game NRO v2.5.0 (đã xác minh từ client chuẩn)
- **Máy Dò Capsule kì bí:** `item_id = 379`, `type = 29`, buff icon `2758` (`ItemTime.isExistItem(2758)`).
- **Viên Capsule kì bí (CSKB):** `item_id = 380`, `type = 27`, icon `2759`, `max_stack = 999` (chỉnh được).
- **TĐLT:** `item_id = 521` (hoặc `1523`/`1524`), buff icon `4387`. **Capsule bay:** `193` / `194`.
- **Map Tương Lai:** `92, 93, 94, 96, 97, 98, 99, 100, 102, 103` (vào từ `27/28/29 → NPC Calick ID 38 menu 1 → 102`, bỏ tàu vũ trụ `-65`).
- **Điểm hẹn giao dịch:** `5` (Đảo Kame — mặc định), `84` (Siêu Thị).
- **Map Nhà (Rương đồ):** `cgender + 21` (`21` Trái Đất, `22` Namec, `23` Xayda).
- **Giao dịch 1-1 (`msg -86`, `Service.giaodich`):** `0` mời, `1` nhận, `2` bỏ đồ `(indexUI, qty)`, `3` hủy, `5` khóa, `6` (server) đối tác đã khóa + `vFriendGD`, `7` xác nhận/hoàn tất. Hook `GameScr.giaodich(int)` chỉ chấp nhận đúng `partner_char_id`.
- **Rương nhà (`msg -40`, `Service.getItem`):** `BOX_BAG = 0` (rút rương → túi), `BAG_BOX = 1` (cất túi → rương).

---

## 2. Go Structs & JSON Schema (`internal/model/types.go`)

### 2.1. `Account`
```go
type Account struct {
	ID                string `json:"id"`
	Tag               string `json:"tag,omitempty"`
	Username          string `json:"username"`
	Password          string `json:"password,omitempty"`     // chỉ RAM/UI, KHÔNG ghi plaintext ra đĩa
	PasswordEnc       string `json:"password_enc,omitempty"` // AES-256-GCM trên đĩa
	Role              string `json:"role"`                   // "farmer" | "storage" | "supplier"
	Server            string `json:"server"`                 // "sv1".."sv13" hoặc custom server ID
	ProxyID           string `json:"proxy_id,omitempty"`     // "home" | "auto" | "custom" | proxy.ID
	CustomProxy       string `json:"custom_proxy,omitempty"`
	Enabled           bool   `json:"enabled"`
	Note              string `json:"note,omitempty"`
	CreatedAt         int64  `json:"created_at"`

	MaydoQuota        int    `json:"maydo_quota"`            // định mức Máy Dò cho Acc Up (0 = dùng settings.maydo_default_quota)
	FarmMapID         int    `json:"farm_map_id"`            // -1 = dùng settings.farm_map_id
	FarmZoneID        int    `json:"farm_zone_id"`           // -1 = dùng settings.farm_zone_id
	ManualMaydoStock  int    `json:"manual_maydo_stock"`     // SL Máy Dò nhập tay cho Acc Bơm trước khi login (-1 = chưa nhập)

	// Lưu bền xuống data/accounts.json để tab ngủ đông vẫn hiển thị tồn kho thật
	BagCSKB           int    `json:"bag_cskb"`
	BoxCSKB           int    `json:"box_cskb"`
	BagMaydo          int    `json:"bag_maydo"`
	BoxMaydo          int    `json:"box_maydo"`
	BagFree           int    `json:"bag_free"`
	BoxFree           int    `json:"box_free"`
	CharID            int    `json:"char_id"`
	CharName          string `json:"char_name"`
	StorageFull       bool   `json:"storage_full"`
	SupplierEmpty     bool   `json:"supplier_empty"`
	LastInventorySync int64  `json:"last_inventory_sync"`
}
```

### 2.2. `Settings` (giá trị mặc định chuẩn)
```go
type Settings struct {
	SocketPort              int    `json:"socket_port"`                 // 20298
	WebPort                 int    `json:"web_port"`                    // 20299
	GameExePath             string `json:"game_exe_path,omitempty"`     // "game\\NroClient250.exe"
	WindowWidth             int    `json:"window_width,omitempty"`      // 380
	WindowHeight            int    `json:"window_height,omitempty"`     // 240
	MaxTabs                 int    `json:"max_tabs,omitempty"`          // 20

	FarmMapID               int    `json:"farm_map_id"`                 // 92
	FarmZoneID              int    `json:"farm_zone_id"`                // -1 (tự do)
	LockZone                bool   `json:"lock_zone"`                   // false
	ChangeZoneNoMob         bool   `json:"change_zone_no_mob"`          // false
	SkipSuperMob            bool   `json:"skip_super_mob"`              // true
	AutoGoback              bool   `json:"auto_goback"`                 // true
	MaydoIntervalMin        int    `json:"maydo_interval_min"`          // 35
	UseTdltIfHave           bool   `json:"use_tdlt_if_have"`            // true
	EatBeanHpPct            int    `json:"eat_bean_hp_pct"`             // 25
	EatBeanMpPct            int    `json:"eat_bean_mp_pct"`             // 20

	MaxStack                int    `json:"max_stack"`                   // 999
	CskbDepositTrigger      int    `json:"cskb_deposit_trigger"`        // 999
	DepositCleanRemainder   bool   `json:"deposit_clean_remainder"`     // false
	MaydoRefillTrigger      int    `json:"maydo_refill_trigger"`        // 1
	MaydoDefaultQuota       int    `json:"maydo_default_quota"`         // 200
	MeetMapID               int    `json:"meet_map_id"`                 // 5 (Đảo Kame) | 84 (Siêu Thị)
	MeetZoneID              int    `json:"meet_zone_id"`                // -1 (tự tìm khu vắng chung)
	TradeTimeoutSec         int    `json:"trade_timeout_sec"`           // 100
	BatchTradeQueue         bool   `json:"batch_trade_queue"`           // true
	CombineCskbAndMaydoTrip bool   `json:"combine_cskb_and_maydo_trip"` // true

	AntiAfkMode             string `json:"anti_afk_mode"`               // "nudge" | "jump" | "off"
	FpsLimit                int    `json:"fps_limit"`                   // 20
	BlackScreen             bool   `json:"black_screen"`                // false
	Headless                bool   `json:"headless"`                    // false
	StaggerMs               int    `json:"stagger_ms"`                  // 1500
	CheckLagSec             int    `json:"check_lag_sec"`               // 45
	PrivacyMode             bool   `json:"privacy_mode,omitempty"`      // false

	TelegramToken           string `json:"telegram_token"`              // ""
	TelegramChatID          string `json:"telegram_chat_id"`            // ""
	TelegramEnabled         bool   `json:"telegram_enabled"`            // false
}
```

### 2.3. `TradeHistoryRecord`
```go
type TradeHistoryRecord struct {
	ID               string `json:"id"`
	Timestamp        int64  `json:"timestamp"`
	Server           string `json:"server"`
	Kind             string `json:"kind"`    // "deposit_cskb" | "refill_maydo"
	ItemID           int    `json:"item_id"` // 380 | 379
	GiverID          string `json:"giver_id"`
	GiverName        string `json:"giver_name"`
	ReceiverID       string `json:"receiver_id"`
	ReceiverName     string `json:"receiver_name"`
	Qty              int    `json:"qty"`
	MeetMapID        int    `json:"meet_map_id"`
	MeetZoneID       int    `json:"meet_zone_id"`
	GiverAfterBag    int    `json:"giver_after_bag"`
	ReceiverAfterBag int    `json:"receiver_after_bag"`
	ReceiverAfterBox int    `json:"receiver_after_box"`
	Status           string `json:"status"` // "success" | "cancelled" | "timeout" | "failed"
	Note             string `json:"note,omitempty"`
}
```

### 2.4. `AccountRuntime`, `TradeSession`, `TradeQueueItem`, `ProxyItem`, `LogEntry`
Xem định nghĩa đầy đủ tại `internal/model/types.go`.

---

## 3. Công thức Tính toán Trade Hub (Khớp giữa Go & C#)

1. **Chiều giao CSKB (`deposit_cskb`, `item_id = 380`):**
   - `storageCanTake = max(0, settings.max_stack - storage.bag_cskb)`.
   - Nếu `storageCanTake == 0` và `storage.box_cskb < settings.max_stack` → `pre_action = "store_cskb"` (Acc Chứa cất túi vào rương trước khi ra điểm hẹn).
   - `plannedQty = min(farmer.bag_cskb, storageCanTake)`.
   - Nếu `storage.box_cskb >= settings.max_stack && storage.bag_cskb >= settings.max_stack` (hoặc `box_free == 0 && bag_cskb >= max_stack`) → đặt `storage_full = true`, tự chuyển sang Acc Chứa kế tiếp cùng `server`.
2. **Chiều bơm Máy Dò (`refill_maydo`, `item_id = 379`):**
   - `quota = farmer.maydo_quota > 0 ? farmer.maydo_quota : settings.maydo_default_quota`.
   - `need = max(0, quota - farmer.bag_maydo)`.
   - `farmerCanTake = max(0, settings.max_stack - farmer.bag_maydo)`.
   - `supplierAvail = supplier.bag_maydo + supplier.box_maydo` (nếu chưa sync lần nào mà `manual_maydo_stock > 0`, dùng `manual_maydo_stock` để ước lượng chọn acc, khi login xong dùng số thật từ `inventory_synced`).
   - Nếu `supplier.bag_maydo < min(need, farmerCanTake)` và `supplier.box_maydo > 0` → `pre_action = "withdraw_maydo"` (Acc Bơm rút từ rương trước khi ra điểm hẹn).
   - `plannedQty = min(need, farmerCanTake, supplierAvail)`.
   - Nếu `supplier.bag_maydo == 0 && supplier.box_maydo == 0` (sau khi đã đồng bộ thật) → đặt `supplier_empty = true`, tự chuyển sang Acc Bơm kế tiếp cùng `server`.
3. **Ngủ đông & Gom hàng đợi (Batching):**
   - Khi `batch_trade_queue == true`: sau khi hoàn tất 1 phiên giao dịch, Go Hub kiểm tra còn hàng đợi cùng `server` & cùng `kind` mà Acc Chứa còn chỗ (hoặc Acc Bơm còn Máy Dò) hay không → nếu còn thì gửi `post_trade_action: {action: "stay_for_next"}` và ghép phiên kế tiếp ngay; nếu hết thì gửi `"store_and_sleep"` (Chứa còn CSKB trong túi & rương chưa đầy) hoặc `"sleep"`.
   - Khi `combine_cskb_and_maydo_trip == true`: nếu Acc Up vừa cần giao CSKB vừa cần bơm Máy Dò, Go Hub xếp liên tiếp 2 phiên tại cùng điểm hẹn để Acc Up khỏi bay về Tương Lai rồi lại quay ra.

---

## 4. Giao thức TCP Socket NDJSON (`127.0.0.1:20298`)

### 4.1. Client Mod C# → Go Hub (`socket.ClientMsg`)
Khung chung:
```json
{"type":"<msg_type>","account_id":"acc_01","username":"user01","role":"farmer","pid":1234,"sig":"...","payload":{...}}
```

| `type` | `payload` JSON Fields | Ý nghĩa |
|---|---|---|
| `hello` | *(rỗng — dùng top-level `account_id`, `username`, `role`, `pid`, `sig`)* | Bắt tay đầu phiên. Go kiểm `sig == store.ComputeSessionSig(account_id)` rồi gửi lại `session_sync` + `config_sync` |
| `telemetry` | `char_id`, `char_name`, `gender`, `role`, `map_id`, `map_name`, `zone_id`, `zone_players`, `zone_max`, `cx`, `cy`, `hp`, `hp_max`, `mp`, `mp_max`, `power`, `gold`, `gem`, `gem_lock`, `bag_used`, `bag_max`, `bag_free`, `box_used`, `box_max`, `box_free`, `bag_cskb`, `box_cskb`, `bag_maydo`, `box_maydo`, `maydo_buff_active`, `tdlt_active`, `fsm_state`, `status_text`, `paused`, `black_screen`, `active_proxy` | Nhịp sống & số liệu live (2–3s/lần hoặc khi đổi state/số lượng) |
| `trade_request` | `kind` (`"deposit_cskb"`\|`"refill_maydo"`), `need_deposit_cskb`, `need_refill_maydo`, `char_id`, `char_name`, `bag_cskb`, `bag_maydo`, `bag_free` | Acc Up xin vào hàng đợi Trade Hub của Server |
| `meet_zone_locked` | `session_id`, `meet_map_id`, `meet_zone_id`, `zone_players`, `zone_max` | Acc tới điểm hẹn trước chốt khu vắng nhất → Go gửi `trade_zone_update` cho đối tác |
| `meet_zone_failed` | `session_id`, `meet_map_id`, `meet_zone_id`, `reason` | Không vào được khu hẹn (đầy / timeout) → Go chọn khu mới hoặc hủy phiên |
| `trade_progress` | `session_id`, `stage` (`"arrived"`\|`"invited"`\|`"accepted"`\|`"items_put"`\|`"locked"`\|`"confirmed"`\|`"completed"`\|`"failed"`\|`"cancelled"`), `actual_qty`, `giver_after_bag`, `receiver_after_bag`, `receiver_after_box`, `reason` | Cập nhật tiến độ phiên GD 1-1; khi `completed`, Go ghi `TradeHistoryRecord` và quyết định `post_trade_action` |
| `inventory_synced` | `char_id`, `char_name`, `bag_cskb`, `box_cskb`, `bag_maydo`, `box_maydo`, `bag_free`, `box_free`, `storage_full`, `supplier_empty`, `ready_to_sleep`, `reason` | Ảnh chụp thật `arrItemBag` + `arrItemBox` lưu bền xuống `data/accounts.json`; nếu `ready_to_sleep=true`, Go đóng gọn tab Chứa/Bơm |
| `event` | `kind` (`"login_status"`\|`"login_heartbeat"`\|`"maint_notice"`\|`"server_maintenance"`\|`"stuck"`\|`"fatal_error"`), `message` | Sự kiện cảnh báo nóng |

### 4.2. Go Hub → Client Mod C# (`socket.ServerCmd`)
Khung chung:
```json
{"cmd":"<cmd_name>","data":{...}}
```

| `cmd` | `data` JSON Fields | Ý nghĩa |
|---|---|---|
| `session_sync` | `ack` (`store.ComputeServerAck`), `tag` (`"MOD X \| H TEAM"`) | Xác thực bắt tay 2 chiều MOD X |
| `config_sync` | `role`, `maydo_quota`, `farm_map_id`, `farm_zone_id`, `settings` (full `model.Settings` JSON) | Đồng bộ cấu hình live ngay khi kết nối hoặc khi user bấm Lưu Settings |
| `trade_assign` | `session_id`, `kind` (`"deposit_cskb"`\|`"refill_maydo"`), `item_id` (`380`\|`379`), `side` (`"giver"`\|`"receiver"`), `partner_account_id`, `partner_char_id`, `partner_char_name`, `qty`, `max_stack`, `meet_map_id`, `meet_zone_id`, `timeout_sec`, `pre_action` (`"none"`\|`"store_cskb"`\|`"withdraw_maydo"`) | Giao lệnh vào phiên GD 1-1 cứng theo `partner_char_id` |
| `trade_zone_update` | `session_id`, `meet_map_id`, `meet_zone_id` | Báo khu vắng đã chốt để đối tác nhảy thẳng vào đúng khu |
| `trade_cancel` | `session_id`, `reason` | Hủy phiên GD ngay (Client gửi `giaodich(3)` nếu panel đang mở và thoát trạng thái GD) |
| `post_trade_action` | `session_id`, `action` (`"store_and_sleep"`\|`"sleep"`\|`"stay_for_next"`\|`"return_farm"`), `reason` | Chỉ đạo bước sau giao dịch (cất rương rồi ngủ / ngủ ngay / ở lại nhận đơn tiếp / bay về Tương Lai farm tiếp) |
| `cmd` | `action` (`"pause"`\|`"resume"`\|`"switch_zone"`\|`"toggle_black_screen"`\|`"toggle_mob_graphics"`\|`"toggle_char_graphics"`\|`"toggle_inventory_mode"`\|`"set_privacy"`\|`"trim_memory"`\|`"sync_inventory"`\|`"exit"`), cùng tham số phụ (`zone_id`, `enabled`) | Lệnh điều khiển nóng từ Web UI / Supervisor *(Client cũng chấp nhận lệnh tắt top-level `pause`/`resume`/`exit`)* |

---

## 5. Khởi chạy Client Game v2.5.0 Hybrid (`internal/desktop/windows.go` & `swarm.go`)

- **Chế độ Hiện tab (`.NET 10` Win32):**
```text
game\NroClient250.exe --stdin-launch
  STDIN JSON: { accountId, username, password, serverHost, serverPort, ipcPort, proxy, windowW, windowH, title, ecoMode, fps, maskCreds, extra: { customIpc: "1", profileFile, role } }
```
- **Chế độ Ẩn tab (Rust Win32 IOCP Multi-Session ~1 MB RAM/acc):**
```text
game\nro-swarm.exe --daemon --assets game\assets\files\res
  STDIN NDJSON: { op: "start", account_id, username, password, host, port, proxy, hub_port, role, maydo_quota, farm_map_id, farm_zone_id, avoid_farm_zones, settings }
```

---

## 6. REST API & SSE Contract (`http://127.0.0.1:20299`)

Mọi response trả `Content-Type: application/json; charset=utf-8`. Lỗi trả `{"error":"<thông báo tiếng Việt>"}` với HTTP 4xx/5xx.

### 6.1. Tổng quan & Trạng thái
- `GET /api/state` → Trả toàn bộ snapshot cho lần load trang đầu:
  ```json
  {
    "brand": { "t1": "MOD X", "t2": "H TEAM", "full": "MOD X · H TEAM", "sub": "Auto Up CSKB 24/7", "glyph": "data:image/png;base64,...", "fp": "...", "ok": true },
    "settings": { "...Settings..." },
    "servers": [ { "id": "sv1", "name": "Server 1", "host": "...", "port": 14445 } ],
    "accounts": [ { "account": {}, "runtime": {}, "server_name": "", "proxy_label": "", "proxy_status": "" } ],
    "trade": { "active_sessions": [], "queue": [], "updated_at": 0 },
    "proxies": [],
    "summary": {
      "total_farmers": 0, "running_farmers": 0,
      "total_storages": 0, "storage_full_count": 0,
      "total_suppliers": 0, "supplier_empty_count": 0,
      "total_cskb_stored": 0, "total_cskb_bag_farmers": 0,
      "total_maydo_stock": 0, "active_trades": 0, "queued_trades": 0,
      "web_port": 20299, "socket_port": 20298
    }
  }
  ```

### 6.2. Tài khoản (3 Vai trò: `farmer` / `storage` / `supplier`)
- `GET /api/accounts` *(tùy chọn query `?role=farmer&server=sv1`)* → `AccountRow[]`
- `POST /api/accounts` → tạo 1 acc (`Account` payload, `password` được mã hóa AES-256-GCM trước khi lưu) → `201 AccountRow`
- `PUT /api/accounts/{id}` → cập nhật acc (nếu `password == ""` giữ nguyên mật khẩu cũ; cho phép sửa nhanh `maydo_quota`, `farm_map_id`, `farm_zone_id`, `manual_maydo_stock`, `role`, `server`, `proxy_id`, `enabled`, `note`) → `200 AccountRow`
- `DELETE /api/accounts/{id}` → dừng tab nếu đang chạy và xóa acc → `200 {"ok":true}`
- `POST /api/accounts/import` → nhập hàng loạt:
  - Body: `{"role":"farmer","server":"sv1","proxy_id":"home","lines":"user1|pass1\nuser2:pass2"}` (hỗ trợ phân tách `|`, `:`, `;`, tab)
  - Response: `{"imported": 5, "skipped": 1, "errors": [...]}`
- `POST /api/accounts/distribute-maydo` → **Chia đều Máy Dò cho các Acc Up cùng Server**:
  - Body: `{"server":"sv1","total_override":0,"account_ids":[]}` (`total_override <= 0` → tự cộng tổng `bag_maydo + box_maydo` hoặc `manual_maydo_stock` của mọi Acc Bơm cùng `server`; nếu `account_ids` rỗng thì chia cho toàn bộ Acc Up của `server`)
  - Response: `{"server":"sv1","total_maydo":1200,"farmer_count":6,"quota_per_farmer":200,"remainder":0,"updated_ids":["..."]}`
- `POST /api/accounts/{id}/reset-stock` → reset cờ `storage_full` / `supplier_empty` (và tùy chọn nhập lại `manual_maydo_stock` sau khi user tự tiếp đồ / dọn rương tay) → `200 AccountRow`

### 6.3. Cài đặt (`Settings`)
- `GET /api/settings` → `Settings`
- `PUT /api/settings` → lưu `data/settings.json` và bắn `config_sync` live xuống toàn bộ tab đang kết nối → `200 Settings`

### 6.4. Đài Điều Phối Giao Dịch & Lịch sử
- `GET /api/trade/status` → `TradeStatusSnapshot` (`active_sessions`, `queue`, `updated_at`)
- `POST /api/trade/cancel` → Body `{"session_id":"..."}` (hoặc `{"account_id":"..."}` / `{"all":true}`) → gửi `trade_cancel` cho 2 bên, nhả lock server → `200 {"ok":true}`
- `GET /api/history` *(tùy chọn `?server=sv1&kind=deposit_cskb&limit=200`)* → `TradeHistoryRecord[]` (mới nhất trước)
- `DELETE /api/history` → xóa lịch sử giao dịch → `200 {"ok":true}`

### 6.5. Proxy HTTP / SOCKS5
- `GET /api/proxies` → `ProxyItem[]`
- `POST /api/proxies` → Body `{"lines":"ip:port:user:pass\n...","default_type":"http"}` → `200 {"added":N,"proxies":[...]}`
- `DELETE /api/proxies/{id}` → `200 {"ok":true}`
- `POST /api/proxies/check` → Body `{"server":"sv1","ids":[]}` (`ids` rỗng = check toàn bộ) → `200 ProxyItem[]`

### 6.6. Điều khiển Tab & Hệ thống
- `POST /api/control/start` → Body `{"account_id":"..."}` hoặc `{"account_ids":["..."]}` → mở tab có giãn nhịp `stagger_ms` → `200 {"started":N}`
- `POST /api/control/stop` → Body `{"account_id":"..."}` hoặc `{"account_ids":["..."]}` → gửi `exit` + kill fallback → `200 {"stopped":N}`
- `POST /api/control/start-all-farmers` → Body tùy chọn `{"server":""}` (rỗng = mọi server) → chỉ khởi chạy Acc Up (`role == "farmer"` & `enabled == true`), giữ Acc Chứa/Bơm ngủ đông → `200 {"started":N}`
- `POST /api/control/stop-all` → tắt toàn bộ tab + hủy phiên giao dịch đang mở → `200 {"stopped":N}`
- `POST /api/control/arrange` → gọi `desktop.ArrangeGrid` xếp lưới cửa sổ game đang mở → `200 {"ok":true,"count":N}`
- `POST /api/control/test-telegram` → gửi tin test tới Telegram từ cấu hình hiện tại (hoặc body `{"telegram_token":"...","telegram_chat_id":"..."}`) → `200 {"ok":true}`

### 6.7. Nhật ký & Luồng Sự kiện Thời gian thực (SSE)
- `GET /api/logs` *(tùy chọn `?limit=200`)* → `LogEntry[]`
- `GET /api/events` → `Content-Type: text/event-stream; charset=utf-8`
  - Gửi `event: <type>\ndata: <json>\n\n` với các loại:
    - `state` (snapshot rút gọn định kỳ hoặc khi đổi trạng thái lớn)
    - `account` (`AccountRow` cập nhật 1 acc)
    - `trade` (`TradeStatusSnapshot`)
    - `history` (`TradeHistoryRecord` mới)
    - `log` (`LogEntry` mới)
    - `ping` (heartbeat mỗi 15s giữ kết nối sống)
