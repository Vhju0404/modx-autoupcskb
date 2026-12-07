package model

import "time"

const (
	RoleFarmer   = "farmer"
	RoleStorage  = "storage"
	RoleSupplier = "supplier"

	ItemIDMayDo      = 379 // Máy dò Capsule kì bí (buff icon 2758)
	ItemIDCSKB       = 380 // Viên Capsule kì bí (icon 2759)
	ItemIDTDLT       = 521 // Tự động luyện tập (icon 4387)
	ItemIDNhoTim     = 211 // Nho tím (hồi 100% thể lực)
	ItemIDNhoXanh    = 212 // Nho xanh (hồi 20% thể lực)

	TradeKindDepositCSKB = "deposit_cskb"
	TradeKindRefillMayDo = "refill_maydo"

	DefaultSocketPort = 20298
	DefaultWebPort    = 20299
)

// SkillInfo thông tin 1 chiêu thức thật mà nhân vật đã học (đồng bộ live từ Client C# / Rust).
type SkillInfo struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Slot     int    `json:"slot"`
	Point    int    `json:"point,omitempty"`
	Type     int    `json:"type"`
	Cooldown int    `json:"cooldown"`
}

// ServerConfig lưu thông tin cụm máy chủ NRO chính hoặc server tùy chỉnh (IP:Port).
type ServerConfig struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Host string `json:"host"`
	Port int    `json:"port"`
}

// Account lưu cấu hình + tồn kho bền vững của 1 tài khoản (3 vai: farmer | storage | supplier).
// Mật khẩu chỉ tồn tại trên RAM/UI ở Password; trên đĩa chỉ lưu PasswordEnc (AES-256-GCM).
type Account struct {
	ID          string `json:"id"`
	Tag         string `json:"tag,omitempty"`
	Username    string `json:"username"`
	Password    string `json:"password,omitempty"`
	PasswordEnc string `json:"password_enc,omitempty"`
	Role        string `json:"role"`   // "farmer" | "storage" | "supplier"
	Server      string `json:"server"` // mã server (vd: "sv1".."sv13" hoặc server custom ID)
	ProxyID     string `json:"proxy_id,omitempty"`
	CustomProxy string `json:"custom_proxy,omitempty"`
	Enabled     bool   `json:"enabled"`
	Note        string `json:"note,omitempty"`
	CreatedAt   int64  `json:"created_at"`

	// Thông số CSKB riêng theo từng tài khoản
	MaydoQuota       int `json:"maydo_quota"`        // định mức Máy Dò cho Acc Up (0 = dùng settings.maydo_default_quota)
	FarmMapID        int `json:"farm_map_id"`        // -1 = dùng settings.farm_map_id (mặc định 92)
	FarmZoneID       int `json:"farm_zone_id"`       // -1 = dùng settings.farm_zone_id
	ManualMaydoStock int `json:"manual_maydo_stock"` // SL Máy Dò nhập tay cho Acc Bơm trước khi login (-1 = chưa nhập)

	// Ảnh chụp tồn kho lưu bền xuống disk để lúc Acc Chứa / Acc Bơm ngủ đông vẫn xem được số thật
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

// Settings chứa toàn bộ cấu hình riêng rẽ của Auto Up CSKB 24/7.
type Settings struct {
	SocketPort   int    `json:"socket_port"`
	WebPort      int    `json:"web_port"`
	GameExePath  string `json:"game_exe_path,omitempty"`
	WindowWidth        int    `json:"window_width,omitempty"`
	WindowHeight       int    `json:"window_height,omitempty"`
	AutoArrangeWindows bool   `json:"auto_arrange_windows"`
	MaxTabs            int    `json:"max_tabs,omitempty"`

	// Cài đặt Farm Tương Lai
	FarmMapID        int    `json:"farm_map_id"`
	FarmZoneID       int    `json:"farm_zone_id"`
	FarmZoneMode     string `json:"farm_zone_mode"` // "auto_split" | "fixed"
	LockZone         bool   `json:"lock_zone"`
	ChangeZoneNoMob  bool   `json:"change_zone_no_mob"`
	SkipSuperMob     bool   `json:"skip_super_mob"`
	AutoGoback       bool   `json:"auto_goback"`
	MaydoIntervalMin int    `json:"maydo_interval_min"`
	UseTdltIfHave    bool   `json:"use_tdlt_if_have"`
	AutoBuyTdlt      bool   `json:"auto_buy_tdlt"`
	TdltItemID       int    `json:"tdlt_item_id"` // 521 (30p) | 1523 (5h) | 1524 (1 ngày)
	TdltBuyQty       int    `json:"tdlt_buy_qty"`
	EatBeanHpPct     int     `json:"eat_bean_hp_pct"`
	EatBeanMpPct     int     `json:"eat_bean_mp_pct"`
	AutoEatGrape     bool    `json:"auto_eat_grape"`
	EatGrapeStaminaPct int   `json:"eat_grape_stamina_pct"`
	GrapePreference  string  `json:"grape_preference"` // "auto" | "green" | "purple"
	AutoBuyCharm     bool    `json:"auto_buy_charm"`
	CharmDuration    string  `json:"charm_duration"` // "1h" | "8h" | "1m"
	CharmItemIDs     []int   `json:"charm_item_ids"`
	AttackSkillMode  string  `json:"attack_skill_mode"`  // "punch_only" | "melee_only" | "all" | "slots"
	AttackSkillSlots string  `json:"attack_skill_slots"` // vd "1,2" (fallback cũ)
	AttackSkillIDs   []int   `json:"attack_skill_ids"`   // danh sách Template ID skill đã tích chọn (vd [0,2,4,17])
	GameSpeed        float64 `json:"game_speed"`         // 1.0 .. 5.0
	CharSpeed        int     `json:"char_speed"`         // 4 .. 15
	DodgeBossPk      bool    `json:"dodge_boss_pk"`      // tự đổi khu khi có Boss/PK hoặc chết lặp
	PauseWhenNoMaydo bool    `json:"pause_when_no_maydo"` // dừng đánh chờ Acc Bơm khi hết Máy Dò & hết buff
	AutoAskClanBean  bool    `json:"auto_ask_clan_bean"` // tự xin đậu bang hội định kỳ

	// Tự giải Captcha NRO (mặc định https://antibug.online/api/solve-text nếu để trống URL)
	CaptchaAutoSolve bool   `json:"captcha_auto_solve"`
	CaptchaAPIKey    string `json:"captcha_api_key"`
	CaptchaURL       string `json:"captcha_url"`

	// Cài đặt Ngưỡng giao CSKB & Bơm Máy Dò
	MaxStack               int  `json:"max_stack"`
	CskbDepositTrigger     int  `json:"cskb_deposit_trigger"`
	DepositCleanRemainder  bool `json:"deposit_clean_remainder"`
	MaydoRefillTrigger     int  `json:"maydo_refill_trigger"`
	MaydoDefaultQuota      int  `json:"maydo_default_quota"`
	MeetMapID              int  `json:"meet_map_id"`
	MeetZoneID             int  `json:"meet_zone_id"`
	TradeTimeoutSec        int  `json:"trade_timeout_sec"`
	BatchTradeQueue        bool `json:"batch_trade_queue"`
	CombineCskbAndMaydoTrip bool `json:"combine_cskb_and_maydo_trip"`

	// Tối ưu VPS & Chống AFK
	AntiAfkMode string `json:"anti_afk_mode"` // "nudge" | "jump" | "off"
	EcoMode     string `json:"eco_mode"`      // "maponly" | "lite" | "full" | "blackout"
	FpsLimit    int    `json:"fps_limit"`
	BlackScreen bool   `json:"black_screen"`
	Headless    bool   `json:"headless"`
	StaggerMs   int    `json:"stagger_ms"`
	CheckLagSec int    `json:"check_lag_sec"`
	PrivacyMode bool   `json:"privacy_mode,omitempty"`

	// Thông báo Telegram
	TelegramToken   string `json:"telegram_token"`
	TelegramChatID  string `json:"telegram_chat_id"`
	TelegramEnabled bool   `json:"telegram_enabled"`
}

// DefaultSettings trả bộ thông số mặc định đúng theo docs/PROTOCOL.md.
func DefaultSettings() Settings {
	return Settings{
		SocketPort:              DefaultSocketPort,
		WebPort:                 DefaultWebPort,
		GameExePath:             "game\\NroClient250.exe",
		WindowWidth:             380,
		WindowHeight:            240,
		AutoArrangeWindows:      true,
		MaxTabs:                 20,
		FarmMapID:               92,
		FarmZoneID:              -1,
		FarmZoneMode:            "auto_split",
		LockZone:                false,
		ChangeZoneNoMob:         false,
		SkipSuperMob:            true,
		AutoGoback:              true,
		MaydoIntervalMin:        35,
		UseTdltIfHave:           true,
		AutoBuyTdlt:             false,
		TdltItemID:              ItemIDTDLT,
		TdltBuyQty:              1,
		EatBeanHpPct:            25,
		EatBeanMpPct:            20,
		AutoEatGrape:            true,
		EatGrapeStaminaPct:      20,
		GrapePreference:         "auto",
		AutoBuyCharm:            false,
		CharmDuration:           "1h",
		CharmItemIDs:            []int{213, 214, 219},
		AttackSkillMode:         "melee_only",
		AttackSkillSlots:        "1",
		AttackSkillIDs:          []int{0, 2, 4, 17},
		GameSpeed:               1.0,
		CharSpeed:               9,
		DodgeBossPk:             true,
		PauseWhenNoMaydo:        true,
		AutoAskClanBean:         false,
		CaptchaAutoSolve:        true,
		CaptchaAPIKey:           "",
		CaptchaURL:              "",
		MaxStack:                999,
		CskbDepositTrigger:      999,
		DepositCleanRemainder:   false,
		MaydoRefillTrigger:      1,
		MaydoDefaultQuota:       200,
		MeetMapID:               5,
		MeetZoneID:              -1,
		TradeTimeoutSec:         100,
		BatchTradeQueue:         true,
		CombineCskbAndMaydoTrip: true,
		AntiAfkMode:             "nudge",
		EcoMode:                 "maponly",
		FpsLimit:                20,
		BlackScreen:             false,
		Headless:                false,
		StaggerMs:               1500,
		CheckLagSec:             45,
		TelegramEnabled:         false,
	}
}

// TradeHistoryRecord lưu lịch sử từng chuyến giao CSKB (380) hoặc bơm Máy Dò (379).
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

// ProxyItem lưu thông tin 1 proxy HTTP hoặc SOCKS5.
type ProxyItem struct {
	ID          string `json:"id"`
	Raw         string `json:"raw"`
	Type        string `json:"type"` // "http" | "socks5"
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	Status      string `json:"status"` // "unknown" | "live" | "die"
	PingMs      int64  `json:"ping_ms"`
	LastCheckAt int64  `json:"last_check_at"`
}

// AccountRuntime trạng thái live trong RAM của từng tab game.
type AccountRuntime struct {
	AccountID       string   `json:"account_id"`
	Running         bool     `json:"running"`
	Connected       bool     `json:"connected"`
	Paused          bool     `json:"paused"`
	PID             int      `json:"pid"`
	HWND            uintptr  `json:"hwnd"`
	CharID          int      `json:"char_id"`
	CharName        string   `json:"char_name"`
	Gender          int      `json:"gender"`
	MapID           int      `json:"map_id"`
	MapName         string   `json:"map_name"`
	ZoneID          int      `json:"zone_id"`
	ZonePlayers     int      `json:"zone_players"`
	ZoneMax         int      `json:"zone_max"`
	CX              int      `json:"cx"`
	CY              int      `json:"cy"`
	HP              int64    `json:"hp"`
	HPMax           int64    `json:"hp_max"`
	MP              int64    `json:"mp"`
	MPMax           int64    `json:"mp_max"`
	Power           int64    `json:"power"`
	Gold            int64    `json:"gold"`
	Gem             int      `json:"gem"`
	GemLock         int      `json:"gem_lock"`
	BagUsed         int      `json:"bag_used"`
	BagMax          int      `json:"bag_max"`
	BagFree         int      `json:"bag_free"`
	BoxUsed         int      `json:"box_used"`
	BoxMax          int      `json:"box_max"`
	BoxFree         int      `json:"box_free"`
	BagCSKB         int      `json:"bag_cskb"`
	BoxCSKB         int      `json:"box_cskb"`
	BagMaydo        int      `json:"bag_maydo"`
	BoxMaydo        int      `json:"box_maydo"`
	MaydoBuffActive bool     `json:"maydo_buff_active"`
	TdltActive      bool     `json:"tdlt_active"`
	FSMState        string   `json:"fsm_state"`
	StatusText      string   `json:"status_text"`
	ActiveProxy     string   `json:"active_proxy"`
	BlackScreen     bool     `json:"black_screen"`
	Headless        bool     `json:"headless"`
	StartedAt       int64    `json:"started_at"`
	LastHeartbeat   int64    `json:"last_heartbeat"`
	RestartCount    int      `json:"restart_count"`
	RamMB           int      `json:"ram_mb"`
	LastError       string   `json:"last_error"`
	ActiveSessionID string      `json:"active_session_id,omitempty"`
	LearnedSkills   []SkillInfo `json:"learned_skills,omitempty"`
	RecentEvents    []string    `json:"recent_events,omitempty"`
}

// AccountRow kết hợp Account + AccountRuntime + nhãn hiển thị cho UI.
type AccountRow struct {
	Account     Account        `json:"account"`
	Runtime     AccountRuntime `json:"runtime"`
	ServerName  string         `json:"server_name"`
	ProxyLabel  string         `json:"proxy_label"`
	ProxyStatus string         `json:"proxy_status"`
}

// TradeSession mô tả 1 phiên giao dịch 1-1 đang chạy trong Trade Hub theo Server.
type TradeSession struct {
	SessionID    string `json:"session_id"`
	Server       string `json:"server"`
	Kind         string `json:"kind"`    // "deposit_cskb" | "refill_maydo"
	ItemID       int    `json:"item_id"` // 380 | 379
	GiverID      string `json:"giver_id"`
	GiverName    string `json:"giver_name"`
	GiverCharID  int    `json:"giver_char_id"`
	ReceiverID   string `json:"receiver_id"`
	ReceiverName string `json:"receiver_name"`
	ReceiverCharID int  `json:"receiver_char_id"`
	PlannedQty   int    `json:"planned_qty"`
	MeetMapID    int    `json:"meet_map_id"`
	MeetZoneID   int    `json:"meet_zone_id"`
	Stage        string `json:"stage"` // "waking_partner" | "navigating" | "zone_locked" | "trading" | "post_store" | "completed" | "cancelled"
	StartedAt    int64  `json:"started_at"`
	DeadlineAt   int64  `json:"deadline_at"`
	RetryCount   int    `json:"retry_count"`
}

// TradeQueueItem 1 yêu cầu giao dịch đang xếp hàng chờ tại Trade Hub.
type TradeQueueItem struct {
	ID         string `json:"id"`
	Server     string `json:"server"`
	Kind       string `json:"kind"` // "deposit_cskb" | "refill_maydo"
	AccountID  string `json:"account_id"`
	Username   string `json:"username"`
	CharID     int    `json:"char_id"`
	CharName   string `json:"char_name"`
	BagCSKB    int    `json:"bag_cskb"`
	BagMaydo   int    `json:"bag_maydo"`
	DesiredQty int    `json:"desired_qty"`
	EnqueuedAt int64  `json:"enqueued_at"`
}

// TradeStatusSnapshot trạng thái toàn bộ Đài Điều Phối Giao Dịch trả cho UI (/api/trade/status).
type TradeStatusSnapshot struct {
	ActiveSessions []TradeSession   `json:"active_sessions"`
	Queue          []TradeQueueItem `json:"queue"`
	UpdatedAt      int64            `json:"updated_at"`
}

// LogEntry 1 dòng nhật ký hiển thị trên Web UI.
type LogEntry struct {
	Time      string `json:"time"`
	Level     string `json:"level"` // INFO | WARN | ERROR | TRADE
	Account   string `json:"account"`
	Message   string `json:"message"`
	Timestamp int64  `json:"timestamp"`
}

// NowUnixMs trả Unix millisecond hiện tại.
func NowUnixMs() int64 {
	return time.Now().UnixMilli()
}
