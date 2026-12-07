package manager

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"auto-up-cskb/internal/model"
	"auto-up-cskb/internal/socket"
)

const (
	zoneSplitCooldown      = 8 * time.Second
	bossZoneBlacklistTTL   = 10 * time.Minute
	bossAlertBroadcastGap  = 15 * time.Second
)

func bossZoneKey(server string, mapID, zoneID int) string {
	return fmt.Sprintf("%s|%d|%d", strings.ToLower(strings.TrimSpace(server)), mapID, zoneID)
}

func parseBossZoneKey(k string) (server string, mapID, zoneID int, ok bool) {
	parts := strings.Split(k, "|")
	if len(parts) != 3 {
		return "", 0, 0, false
	}
	mid, err1 := strconv.Atoi(parts[1])
	zid, err2 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil {
		return "", 0, 0, false
	}
	return parts[0], mid, zid, true
}

// RecordBossSpotted lưu khu có Boss/PK vào danh sách đen 10 phút và phát sóng boss_alert tới toàn bộ acc cùng server.
func (m *Manager) RecordBossSpotted(accountID string, mapID, zoneID int, bossName string) {
	acc, ok := m.store.GetAccountByID(accountID)
	if !ok || mapID < 0 || zoneID < 0 {
		return
	}
	bossName = strings.TrimSpace(bossName)
	if bossName == "" {
		bossName = "Boss/PK"
	}
	now := time.Now()
	key := bossZoneKey(acc.Server, mapID, zoneID)
	shouldBroadcast := true

	m.mu.Lock()
	m.bossZones[key] = now.Add(bossZoneBlacklistTTL)
	if lastSent, has := m.bossAlertSentAt[key]; has && now.Sub(lastSent) < bossAlertBroadcastGap {
		shouldBroadcast = false
	} else {
		m.bossAlertSentAt[key] = now
	}
	for k, exp := range m.bossZones {
		if now.After(exp) {
			delete(m.bossZones, k)
			delete(m.bossAlertSentAt, k)
		}
	}
	m.mu.Unlock()

	if !shouldBroadcast {
		return
	}

	all := m.store.GetAccounts()
	notified := 0
	for _, other := range all {
		if !strings.EqualFold(other.Server, acc.Server) {
			continue
		}
		if !m.hub.IsConnected(other.ID) {
			continue
		}
		_ = m.hub.SendTo(other.ID, socket.ServerCmd{
			Cmd: "boss_alert",
			Data: map[string]interface{}{
				"map_id":    mapID,
				"zone_id":   zoneID,
				"boss_name": bossName,
				"ttl_sec":   int(bossZoneBlacklistTTL.Seconds()),
				"reporter":  acc.Username,
			},
		})
		notified++
	}
	m.addLog("WARN", acc.Username, fmt.Sprintf("⚠️ [BOSS RADAR] %s tại M%d K%d → Báo %d acc %s né khu K%d (10 phút)",
		bossName, mapID, zoneID, notified, strings.ToUpper(acc.Server), zoneID))
}

// SendActiveBossAlertsTo đẩy toàn bộ khu đang có Boss (còn hạn) cho acc vừa kết nối/relog cùng server.
func (m *Manager) SendActiveBossAlertsTo(accountID string) {
	if !m.hub.IsConnected(accountID) {
		return
	}
	acc, ok := m.store.GetAccountByID(accountID)
	if !ok {
		return
	}
	type alertItem struct {
		mapID  int
		zoneID int
		ttlSec int
	}
	now := time.Now()
	svLow := strings.ToLower(strings.TrimSpace(acc.Server))
	var items []alertItem

	m.mu.RLock()
	for k, exp := range m.bossZones {
		if !exp.After(now) {
			continue
		}
		sv, mid, zid, valid := parseBossZoneKey(k)
		if !valid || sv != svLow {
			continue
		}
		ttl := int(exp.Sub(now).Seconds())
		if ttl >= 5 {
			items = append(items, alertItem{mapID: mid, zoneID: zid, ttlSec: ttl})
		}
	}
	m.mu.RUnlock()

	for _, it := range items {
		_ = m.hub.SendTo(accountID, socket.ServerCmd{
			Cmd: "boss_alert",
			Data: map[string]interface{}{
				"map_id":    it.mapID,
				"zone_id":   it.zoneID,
				"boss_name": "Boss (đã cảnh báo)",
				"ttl_sec":   it.ttlSec,
			},
		})
	}
}

// ZoneAssignmentItem mô tả kết quả chia khu cho 1 Acc Up.
type ZoneAssignmentItem struct {
	AccountID string `json:"account_id"`
	Username  string `json:"username"`
	Server    string `json:"server"`
	MapID     int    `json:"map_id"`
	ZoneID    int    `json:"zone_id"`
}

// DistributeZonesResult kết quả trả về cho API /api/accounts/distribute-zones.
type DistributeZonesResult struct {
	Mode        string               `json:"mode"` // "sequential" | "auto_split"
	Server      string               `json:"server"`
	StartZone   int                  `json:"start_zone"`
	FarmerCount int                  `json:"farmer_count"`
	UpdatedIDs  []string             `json:"updated_ids"`
	Zones       map[string]int       `json:"zones"`
	Assignments []ZoneAssignmentItem `json:"assignments"`
}

// PlanFarmerZoneSplit tính bản đồ chia khu không trùng cho các Acc Up theo từng cặp (server, map_id).
func PlanFarmerZoneSplit(accounts []model.Account, cfg model.Settings, serverFilter, mode string, startZone int) DistributeZonesResult {
	serverFilter = strings.TrimSpace(serverFilter)
	if serverFilter == "" || strings.EqualFold(serverFilter, "all") || serverFilter == "__ALL__" {
		serverFilter = "all"
	}
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != "auto_split" {
		mode = "sequential"
	}
	if startZone < 0 {
		startZone = 2
	}
	if startZone > 60 {
		startZone = 60
	}

	res := DistributeZonesResult{
		Mode:        mode,
		Server:      serverFilter,
		StartZone:   startZone,
		Zones:       make(map[string]int),
		Assignments: make([]ZoneAssignmentItem, 0),
	}

	nextZoneByGroup := make(map[string]int)
	for _, acc := range accounts {
		if acc.Role != model.RoleFarmer {
			continue
		}
		if serverFilter != "all" && !strings.EqualFold(acc.Server, serverFilter) {
			continue
		}
		effMap := acc.FarmMapID
		if effMap < 0 {
			effMap = cfg.FarmMapID
		}
		z := -1
		if mode == "sequential" {
			key := fmt.Sprintf("%s#%d", strings.ToLower(acc.Server), effMap)
			cur, ok := nextZoneByGroup[key]
			if !ok {
				cur = startZone
			}
			z = cur
			nextZoneByGroup[key] = cur + 1
		}
		res.FarmerCount++
		res.Zones[acc.ID] = z
		res.Assignments = append(res.Assignments, ZoneAssignmentItem{
			AccountID: acc.ID,
			Username:  acc.Username,
			Server:    acc.Server,
			MapID:     effMap,
			ZoneID:    z,
		})
	}
	return res
}

// AvoidFarmZonesFor trả danh sách các khu đang bị Acc Up KHÁC cùng Server + cùng Map chiếm giữ.
func (m *Manager) AvoidFarmZonesFor(accountID string) []int {
	target, ok := m.store.GetAccountByID(accountID)
	if !ok || target.Role != model.RoleFarmer {
		return nil
	}
	cfg := m.store.GetSettings()
	targetMap := target.FarmMapID
	if targetMap < 0 {
		targetMap = cfg.FarmMapID
	}
	all := m.store.GetAccounts()

	m.mu.RLock()
	if rt, has := m.runtimes[accountID]; has && rt.Connected && rt.MapID >= 0 && isFutureMapID(rt.MapID) {
		targetMap = rt.MapID
	}
	seen := make(map[int]bool)
	for _, other := range all {
		if other.ID == accountID || other.Role != model.RoleFarmer {
			continue
		}
		if !strings.EqualFold(other.Server, target.Server) {
			continue
		}
		otherMap := other.FarmMapID
		if otherMap < 0 {
			otherMap = cfg.FarmMapID
		}
		if other.FarmZoneID >= 0 && otherMap == targetMap {
			seen[other.FarmZoneID] = true
		}
		if rt, has := m.runtimes[other.ID]; has && rt.Connected && rt.MapID == targetMap && rt.ZoneID >= 0 {
			if rt.FSMState == "FARM_GRIND" || rt.FSMState == "FARM_NAV" || rt.FSMState == "INIT_SYNC" {
				seen[rt.ZoneID] = true
			}
		}
	}
	now := time.Now()
	svLow := strings.ToLower(strings.TrimSpace(target.Server))
	for k, exp := range m.bossZones {
		if !exp.After(now) {
			continue
		}
		sv, mid, zid, valid := parseBossZoneKey(k)
		if valid && sv == svLow && mid == targetMap && zid >= 0 {
			seen[zid] = true
		}
	}
	m.mu.RUnlock()

	if len(seen) == 0 {
		return nil
	}
	out := make([]int, 0, len(seen))
	for z := range seen {
		out = append(out, z)
	}
	sort.Ints(out)
	return out
}

// checkFarmerZoneCollision phát hiện 2 Acc Up cùng (server, map) đứng chung 1 khu khi bật chế độ auto_split
// và tự đẩy lệnh switch_farm_zone né danh sách khu đang bị chiếm cho acc vào sau.
func (m *Manager) checkFarmerZoneCollision(accountID string) {
	cfg := m.store.GetSettings()
	if cfg.FarmZoneMode != "auto_split" {
		return
	}
	acc, ok := m.store.GetAccountByID(accountID)
	if !ok || acc.Role != model.RoleFarmer {
		return
	}
	// Nếu người dùng chủ động ép cứng 1 khu riêng trên tài khoản này thì tôn trọng lựa chọn tay.
	if acc.FarmZoneID >= 0 {
		return
	}
	all := m.store.GetAccounts()

	m.mu.Lock()
	meRT, ok := m.runtimes[accountID]
	if !ok || !meRT.Connected || meRT.ZoneID < 0 || !isFutureMapID(meRT.MapID) {
		m.mu.Unlock()
		return
	}
	if meRT.FSMState != "FARM_GRIND" && meRT.FSMState != "FARM_NAV" {
		m.mu.Unlock()
		return
	}
	if last, has := m.lastZoneSplitAt[accountID]; has && time.Since(last) < zoneSplitCooldown {
		m.mu.Unlock()
		return
	}

	myMap := meRT.MapID
	myZone := meRT.ZoneID
	collidedWith := ""
	avoidSet := map[int]bool{myZone: true}
	for _, other := range all {
		if other.ID == accountID || other.Role != model.RoleFarmer {
			continue
		}
		if !strings.EqualFold(other.Server, acc.Server) {
			continue
		}
		oRT, has := m.runtimes[other.ID]
		if !has || !oRT.Connected || oRT.MapID != myMap || oRT.ZoneID < 0 {
			continue
		}
		if oRT.FSMState != "FARM_GRIND" && oRT.FSMState != "FARM_NAV" {
			continue
		}
		avoidSet[oRT.ZoneID] = true
		if oRT.ZoneID == myZone {
			// Acc giữ khu ưu tiên: acc bị ép cứng khu hoặc acc có ID đứng trước theo thứ tự từ điển
			if other.FarmZoneID == myZone || other.ID < accountID {
				collidedWith = other.Username
			}
		}
	}
	now := time.Now()
	svLow := strings.ToLower(strings.TrimSpace(acc.Server))
	for k, exp := range m.bossZones {
		if !exp.After(now) {
			continue
		}
		sv, mid, zid, valid := parseBossZoneKey(k)
		if valid && sv == svLow && mid == myMap && zid >= 0 {
			avoidSet[zid] = true
		}
	}
	if collidedWith == "" {
		m.mu.Unlock()
		return
	}
	m.lastZoneSplitAt[accountID] = time.Now()
	m.mu.Unlock()

	avoid := make([]int, 0, len(avoidSet))
	for z := range avoidSet {
		avoid = append(avoid, z)
	}
	sort.Ints(avoid)

	_ = m.hub.SendTo(accountID, socket.ServerCmd{
		Cmd: "cmd",
		Data: map[string]interface{}{
			"action":      "switch_farm_zone",
			"avoid_zones": avoid,
			"reason":      fmt.Sprintf("Trùng khu K%d với %s", myZone, collidedWith),
		},
	})
	m.addLog("INFO", acc.Username, fmt.Sprintf("Tự tách khu: trùng K%d (Map %d) với %s → chuyển sang khu vắng khác", myZone, myMap, collidedWith))
}

func isFutureMapID(mapID int) bool {
	switch mapID {
	case 92, 93, 94, 96, 97, 98, 99, 100, 102, 103:
		return true
	default:
		return false
	}
}
