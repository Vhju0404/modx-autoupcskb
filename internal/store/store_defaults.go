package store

import (
	"strings"

	"auto-up-cskb/internal/model"
)

// DefaultOfficialServers danh sách cụm Server NRO chính Teamobi theo NRlink2 chuẩn gốc.
func DefaultOfficialServers() []model.ServerConfig {
	return []model.ServerConfig{
		{ID: "sv1", Name: "Vũ trụ 1", Host: "dragon1.teamobi.com", Port: 14445},
		{ID: "sv2", Name: "Vũ trụ 2", Host: "dragon2.teamobi.com", Port: 14445},
		{ID: "sv3", Name: "Vũ trụ 3", Host: "dragon3.teamobi.com", Port: 14445},
		{ID: "sv4", Name: "Vũ trụ 4", Host: "dragon4.teamobi.com", Port: 14445},
		{ID: "sv5", Name: "Vũ trụ 5", Host: "dragon5.teamobi.com", Port: 14445},
		{ID: "sv6", Name: "Vũ trụ 6", Host: "dragon6.teamobi.com", Port: 14445},
		{ID: "sv7", Name: "Vũ trụ 7", Host: "dragon7.teamobi.com", Port: 14445},
		{ID: "sv8", Name: "Vũ trụ 8", Host: "dragon10.teamobi.com", Port: 14446},
		{ID: "sv9", Name: "Vũ trụ 9", Host: "dragon10.teamobi.com", Port: 14447},
		{ID: "sv10", Name: "Vũ trụ 10", Host: "dragon10.teamobi.com", Port: 14445},
		{ID: "sv11", Name: "Vũ trụ 11", Host: "dragon11.teamobi.com", Port: 14445},
		{ID: "sv12", Name: "Vũ trụ 12", Host: "dragon12.teamobi.com", Port: 14445},
		{ID: "sv13", Name: "Vũ trụ 13", Host: "dragon13.teamobi.com", Port: 14446},
		{ID: "sv14", Name: "Vũ trụ 14", Host: "dragon14.teamobi.com", Port: 18001},
		{ID: "sv15", Name: "Vũ trụ 15", Host: "dragon15.teamobi.com", Port: 14445},
		{ID: "super1", Name: "Super 1", Host: "dragon11.teamobi.com", Port: 14446},
		{ID: "super2", Name: "Super 2", Host: "dragonsuper.teamobi.com", Port: 17001},
		{ID: "super3", Name: "Super 3", Host: "dragonsuper3.teamobi.com", Port: 17001},
		{ID: "vip2", Name: "VIP 2", Host: "dragon11.teamobi.com", Port: 18001},
		{ID: "u1", Name: "Universe 1", Host: "dragon.indonaga.com", Port: 14445},
		{ID: "naga", Name: "Naga", Host: "dragon.indonaga.com", Port: 14446},
	}
}

func (s *Store) syncOfficialServersLocked() bool {
	defs := DefaultOfficialServers()
	defByID := make(map[string]model.ServerConfig, len(defs))
	for _, d := range defs {
		defByID[d.ID] = d
	}
	dirty := false
	seenID := make(map[string]bool, len(s.Servers))
	for i := range s.Servers {
		seenID[s.Servers[i].ID] = true
		if d, ok := defByID[s.Servers[i].ID]; ok && strings.TrimSpace(s.Servers[i].Host) == "" {
			s.Servers[i].Host = d.Host
			s.Servers[i].Port = d.Port
			dirty = true
		}
	}
	for _, d := range defs {
		if !seenID[d.ID] {
			s.Servers = append(s.Servers, d)
			seenID[d.ID] = true
			dirty = true
		}
	}
	return dirty
}

// NormalizeRole chuẩn hóa vai trò về 1 trong 3 giá trị hợp lệ: farmer | storage | supplier.
func NormalizeRole(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case model.RoleStorage:
		return model.RoleStorage
	case model.RoleSupplier:
		return model.RoleSupplier
	default:
		return model.RoleFarmer
	}
}

// NormalizeAccount làm sạch các giá trị mặc định cho 1 tài khoản CSKB.
func NormalizeAccount(acc model.Account) model.Account {
	acc.Username = strings.TrimSpace(acc.Username)
	acc.Role = NormalizeRole(acc.Role)
	acc.Server = strings.TrimSpace(acc.Server)
	if acc.Server == "" {
		acc.Server = "sv1"
	}
	if strings.TrimSpace(acc.ProxyID) == "" {
		acc.ProxyID = "home"
	}
	if acc.MaydoQuota < 0 {
		acc.MaydoQuota = 0
	}
	if acc.FarmMapID == 0 {
		acc.FarmMapID = -1
	}
	if acc.ManualMaydoStock < -1 {
		acc.ManualMaydoStock = -1
	}
	if acc.BagCSKB < 0 {
		acc.BagCSKB = 0
	}
	if acc.BoxCSKB < 0 {
		acc.BoxCSKB = 0
	}
	if acc.BagMaydo < 0 {
		acc.BagMaydo = 0
	}
	if acc.BoxMaydo < 0 {
		acc.BoxMaydo = 0
	}
	return acc
}

// NormalizeSettings chuẩn hóa & kẹp biên an toàn cho toàn bộ Settings Auto Up CSKB 24/7.
func NormalizeSettings(cfg model.Settings) model.Settings {
	def := model.DefaultSettings()
	if cfg.SocketPort < 1024 || cfg.SocketPort > 65535 {
		cfg.SocketPort = def.SocketPort
	}
	if cfg.WebPort < 1024 || cfg.WebPort > 65535 {
		cfg.WebPort = def.WebPort
	}
	if strings.TrimSpace(cfg.GameExePath) == "" || !strings.HasSuffix(strings.ToLower(strings.TrimSpace(cfg.GameExePath)), "nroclient250.exe") {
		cfg.GameExePath = def.GameExePath
	}
	if cfg.WindowWidth < 120 {
		cfg.WindowWidth = def.WindowWidth
	}
	if cfg.WindowWidth > 1600 {
		cfg.WindowWidth = 1600
	}
	if cfg.WindowHeight < 90 {
		cfg.WindowHeight = def.WindowHeight
	}
	if cfg.WindowHeight > 1000 {
		cfg.WindowHeight = 1000
	}
	if cfg.MaxTabs <= 0 {
		cfg.MaxTabs = def.MaxTabs
	}
	if cfg.FarmMapID <= 0 {
		cfg.FarmMapID = def.FarmMapID
	}
	if cfg.FarmZoneID < -1 {
		cfg.FarmZoneID = -1
	}
	switch strings.ToLower(strings.TrimSpace(cfg.FarmZoneMode)) {
	case "auto_split", "fixed":
		cfg.FarmZoneMode = strings.ToLower(strings.TrimSpace(cfg.FarmZoneMode))
	default:
		if cfg.FarmZoneID >= 0 {
			cfg.FarmZoneMode = "fixed"
		} else {
			cfg.FarmZoneMode = def.FarmZoneMode
		}
	}
	switch cfg.TdltItemID {
	case 521, 1523, 1524:
	default:
		cfg.TdltItemID = model.ItemIDTDLT
	}
	if cfg.TdltBuyQty < 1 {
		cfg.TdltBuyQty = 1
	}
	if cfg.TdltBuyQty > 50 {
		cfg.TdltBuyQty = 50
	}
	if cfg.MaydoIntervalMin <= 0 {
		cfg.MaydoIntervalMin = def.MaydoIntervalMin
	}
	if cfg.EatBeanHpPct < 0 || cfg.EatBeanHpPct > 95 {
		cfg.EatBeanHpPct = def.EatBeanHpPct
	}
	if cfg.EatBeanMpPct < 0 || cfg.EatBeanMpPct > 95 {
		cfg.EatBeanMpPct = def.EatBeanMpPct
	}
	if cfg.EatGrapeStaminaPct <= 0 || cfg.EatGrapeStaminaPct > 95 {
		cfg.EatGrapeStaminaPct = def.EatGrapeStaminaPct
	}
	switch strings.ToLower(strings.TrimSpace(cfg.GrapePreference)) {
	case "auto", "green", "purple":
		cfg.GrapePreference = strings.ToLower(strings.TrimSpace(cfg.GrapePreference))
	default:
		cfg.GrapePreference = def.GrapePreference
	}
	switch strings.ToLower(strings.TrimSpace(cfg.CharmDuration)) {
	case "1h", "8h", "1m":
		cfg.CharmDuration = strings.ToLower(strings.TrimSpace(cfg.CharmDuration))
	default:
		cfg.CharmDuration = def.CharmDuration
	}
	cfg.CharmItemIDs = normalizeCharmIDs(cfg.CharmItemIDs)
	switch strings.ToLower(strings.TrimSpace(cfg.AttackSkillMode)) {
	case "punch_only", "melee_only", "all", "slots":
		cfg.AttackSkillMode = strings.ToLower(strings.TrimSpace(cfg.AttackSkillMode))
	default:
		cfg.AttackSkillMode = def.AttackSkillMode
	}
	cfg.AttackSkillSlots = strings.TrimSpace(cfg.AttackSkillSlots)
	if cfg.AttackSkillSlots == "" {
		cfg.AttackSkillSlots = def.AttackSkillSlots
	}
	cfg.AttackSkillIDs = normalizeSkillIDs(cfg.AttackSkillIDs)
	if cfg.GameSpeed < 1.0 || cfg.GameSpeed > 2.0 {
		if cfg.GameSpeed > 2.0 {
			cfg.GameSpeed = 2.0
		} else {
			cfg.GameSpeed = def.GameSpeed
		}
	}
	if cfg.CharSpeed < 4 || cfg.CharSpeed > 15 {
		cfg.CharSpeed = def.CharSpeed
	}
	cfg.CaptchaAPIKey = strings.TrimSpace(cfg.CaptchaAPIKey)
	cfg.CaptchaURL = strings.TrimSpace(cfg.CaptchaURL)
	if cfg.MaxStack <= 0 {
		cfg.MaxStack = def.MaxStack
	}
	if cfg.CskbDepositTrigger <= 0 {
		cfg.CskbDepositTrigger = cfg.MaxStack
	}
	if cfg.CskbDepositTrigger > cfg.MaxStack {
		cfg.CskbDepositTrigger = cfg.MaxStack
	}
	if cfg.MaydoRefillTrigger < 0 {
		cfg.MaydoRefillTrigger = def.MaydoRefillTrigger
	}
	if cfg.MaydoDefaultQuota <= 0 {
		cfg.MaydoDefaultQuota = def.MaydoDefaultQuota
	}
	if cfg.MaydoDefaultQuota > cfg.MaxStack {
		cfg.MaydoDefaultQuota = cfg.MaxStack
	}
	if cfg.MeetMapID != 5 && cfg.MeetMapID != 84 {
		cfg.MeetMapID = def.MeetMapID
	}
	if cfg.MeetZoneID < -1 {
		cfg.MeetZoneID = -1
	}
	if cfg.TradeTimeoutSec < 30 {
		cfg.TradeTimeoutSec = def.TradeTimeoutSec
	}
	switch strings.ToLower(strings.TrimSpace(cfg.AntiAfkMode)) {
	case "nudge", "jump", "off":
		cfg.AntiAfkMode = strings.ToLower(strings.TrimSpace(cfg.AntiAfkMode))
	default:
		cfg.AntiAfkMode = def.AntiAfkMode
	}
	switch strings.ToLower(strings.TrimSpace(cfg.EcoMode)) {
	case "maponly", "lite", "full", "blackout":
		cfg.EcoMode = strings.ToLower(strings.TrimSpace(cfg.EcoMode))
	default:
		cfg.EcoMode = def.EcoMode
	}
	if cfg.FpsLimit < 5 || cfg.FpsLimit > 120 {
		cfg.FpsLimit = def.FpsLimit
	}
	if cfg.StaggerMs < 300 {
		cfg.StaggerMs = def.StaggerMs
	}
	if cfg.CheckLagSec < 15 {
		cfg.CheckLagSec = def.CheckLagSec
	}
	cfg.TelegramToken = strings.TrimSpace(cfg.TelegramToken)
	cfg.TelegramChatID = strings.TrimSpace(cfg.TelegramChatID)
	return cfg
}

func normalizeCharmIDs(in []int) []int {
	if len(in) == 0 {
		return []int{}
	}
	allowed := map[int]bool{
		213: true, 214: true, 215: true, 216: true, 217: true,
		218: true, 219: true, 522: true, 671: true, 672: true,
	}
	seen := make(map[int]bool, len(in))
	out := make([]int, 0, len(in))
	for _, id := range in {
		if allowed[id] && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func normalizeSkillIDs(in []int) []int {
	if len(in) == 0 {
		return []int{}
	}
	seen := make(map[int]bool, len(in))
	out := make([]int, 0, len(in))
	for _, id := range in {
		if id >= 0 && id <= 30 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
