package store

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"auto-up-cskb/internal/model"
)

const maxTradeHistoryRecords = 2000

// InventoryUpdate dữ liệu tồn kho mới cần lưu bền xuống accounts.json.
type InventoryUpdate struct {
	CharID        int
	CharName      string
	BagCSKB       int
	BoxCSKB       int
	BagMaydo      int
	BoxMaydo      int
	BagFree       int
	BoxFree       int
	StorageFull   *bool
	SupplierEmpty *bool
	SyncedAt      int64
}

func (s *Store) GetAccounts() []model.Account {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Account, len(s.Accounts))
	copy(out, s.Accounts)
	return out
}

func (s *Store) GetAccountByID(id string) (model.Account, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, a := range s.Accounts {
		if a.ID == id {
			return a, true
		}
	}
	return model.Account{}, false
}

func (s *Store) SaveAccounts(list []model.Account) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Accounts = make([]model.Account, len(list))
	for i, a := range list {
		s.Accounts[i] = NormalizeAccount(a)
	}
	return s.persistAccountsLocked()
}

func (s *Store) UpdateAccount(acc model.Account) (model.Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	acc = NormalizeAccount(acc)
	for i := range s.Accounts {
		if s.Accounts[i].ID == acc.ID {
			if acc.Password == "" {
				acc.Password = s.Accounts[i].Password
			}
			if acc.CreatedAt == 0 {
				acc.CreatedAt = s.Accounts[i].CreatedAt
			}
			s.Accounts[i] = acc
			if err := s.persistAccountsLocked(); err != nil {
				return model.Account{}, err
			}
			return s.Accounts[i], nil
		}
	}
	if acc.CreatedAt == 0 {
		acc.CreatedAt = model.NowUnixMs()
	}
	s.Accounts = append(s.Accounts, acc)
	if err := s.persistAccountsLocked(); err != nil {
		return model.Account{}, err
	}
	return acc, nil
}

func (s *Store) DeleteAccounts(ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	del := make(map[string]bool, len(ids))
	for _, id := range ids {
		del[id] = true
		_ = os.Remove(filepath.Join(s.RuntimeDir(), fmt.Sprintf("profile_%s.json", id)))
	}
	kept := make([]model.Account, 0, len(s.Accounts))
	for _, a := range s.Accounts {
		if !del[a.ID] {
			kept = append(kept, a)
		}
	}
	s.Accounts = kept
	return s.persistAccountsLocked()
}

// UpdateAccountInventory cập nhật & lưu bền tồn kho CSKB/Máy Dò của 1 tài khoản (dùng khi sync hoặc sau giao dịch).
func (s *Store) UpdateAccountInventory(id string, u InventoryUpdate) (model.Account, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.Accounts {
		if s.Accounts[i].ID != id {
			continue
		}
		if u.CharID > 0 {
			s.Accounts[i].CharID = u.CharID
		}
		if strings.TrimSpace(u.CharName) != "" {
			s.Accounts[i].CharName = strings.TrimSpace(u.CharName)
		}
		if u.BagCSKB >= 0 {
			s.Accounts[i].BagCSKB = u.BagCSKB
		}
		if u.BoxCSKB >= 0 {
			s.Accounts[i].BoxCSKB = u.BoxCSKB
		}
		if u.BagMaydo >= 0 {
			s.Accounts[i].BagMaydo = u.BagMaydo
		}
		if u.BoxMaydo >= 0 {
			s.Accounts[i].BoxMaydo = u.BoxMaydo
		}
		if u.BagFree >= 0 {
			s.Accounts[i].BagFree = u.BagFree
		}
		if u.BoxFree >= 0 {
			s.Accounts[i].BoxFree = u.BoxFree
		}
		if u.StorageFull != nil {
			s.Accounts[i].StorageFull = *u.StorageFull
		}
		if u.SupplierEmpty != nil {
			s.Accounts[i].SupplierEmpty = *u.SupplierEmpty
		}
		if u.SyncedAt > 0 {
			s.Accounts[i].LastInventorySync = u.SyncedAt
		}
		if err := s.persistAccountsLocked(); err != nil {
			return model.Account{}, true, err
		}
		return s.Accounts[i], true, nil
	}
	return model.Account{}, false, nil
}

// SetStorageFull đặt cờ đầy kho 2xMaxStack của Acc Chứa và lưu bền xuống đĩa.
func (s *Store) SetStorageFull(id string, full bool) (model.Account, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.Accounts {
		if s.Accounts[i].ID == id {
			s.Accounts[i].StorageFull = full
			if err := s.persistAccountsLocked(); err != nil {
				return model.Account{}, true, err
			}
			return s.Accounts[i], true, nil
		}
	}
	return model.Account{}, false, nil
}

// SetSupplierEmpty đặt cờ cạn Máy Dò của Acc Bơm và lưu bền xuống đĩa.
func (s *Store) SetSupplierEmpty(id string, empty bool) (model.Account, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.Accounts {
		if s.Accounts[i].ID == id {
			s.Accounts[i].SupplierEmpty = empty
			if err := s.persistAccountsLocked(); err != nil {
				return model.Account{}, true, err
			}
			return s.Accounts[i], true, nil
		}
	}
	return model.Account{}, false, nil
}

// ResetAccountStock reset trạng thái đầy kho / cạn Máy Dò (và tùy chọn cập nhật tồn dự kiến) sau khi chủ acc xử lý tay.
func (s *Store) ResetAccountStock(id string, manualMaydo *int, resetCounts bool) (model.Account, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.Accounts {
		if s.Accounts[i].ID != id {
			continue
		}
		s.Accounts[i].StorageFull = false
		s.Accounts[i].SupplierEmpty = false
		s.Accounts[i].LastInventorySync = 0
		if s.Accounts[i].Role == model.RoleStorage {
			s.Accounts[i].BagCSKB = 0
			s.Accounts[i].BoxCSKB = 0
		}
		if manualMaydo != nil {
			val := *manualMaydo
			if val < -1 {
				val = -1
			}
			s.Accounts[i].ManualMaydoStock = val
		}
		if resetCounts {
			s.Accounts[i].BagCSKB = 0
			s.Accounts[i].BoxCSKB = 0
			s.Accounts[i].BagMaydo = 0
			s.Accounts[i].BoxMaydo = 0
		}
		if err := s.persistAccountsLocked(); err != nil {
			return model.Account{}, true, err
		}
		return s.Accounts[i], true, nil
	}
	return model.Account{}, false, nil
}

// ApplyMaydoQuotas áp định mức Máy Dò mới cho danh sách Acc Up và lưu 1 lần atomic.
func (s *Store) ApplyMaydoQuotas(quotas map[string]int) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	updated := make([]string, 0, len(quotas))
	for i := range s.Accounts {
		if q, ok := quotas[s.Accounts[i].ID]; ok {
			if q < 0 {
				q = 0
			}
			s.Accounts[i].MaydoQuota = q
			updated = append(updated, s.Accounts[i].ID)
		}
	}
	if len(updated) == 0 {
		return updated, nil
	}
	if err := s.persistAccountsLocked(); err != nil {
		return nil, err
	}
	return updated, nil
}

// ApplyFarmZones cập nhật FarmZoneID hàng loạt cho danh sách Acc Up và lưu 1 lần atomic.
func (s *Store) ApplyFarmZones(zones map[string]int) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	updated := make([]string, 0, len(zones))
	for i := range s.Accounts {
		if z, ok := zones[s.Accounts[i].ID]; ok {
			if z < -1 {
				z = -1
			}
			s.Accounts[i].FarmZoneID = z
			updated = append(updated, s.Accounts[i].ID)
		}
	}
	if len(updated) == 0 {
		return updated, nil
	}
	if err := s.persistAccountsLocked(); err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *Store) persistAccountsLocked() error {
	disk := make([]model.Account, 0, len(s.Accounts))
	for _, a := range s.Accounts {
		enc, err := s.encrypt(a.Password)
		if err != nil {
			return err
		}
		copyAcc := a
		copyAcc.Password = ""
		copyAcc.PasswordEnc = enc
		disk = append(disk, copyAcc)
	}
	return writeJSONAtomic(filepath.Join(s.dataDir, "accounts.json"), disk)
}

func (s *Store) GetProxies() []model.ProxyItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.ProxyItem, len(s.Proxies))
	copy(out, s.Proxies)
	return out
}

func (s *Store) SaveProxies(list []model.ProxyItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Proxies = make([]model.ProxyItem, len(list))
	copy(s.Proxies, list)
	return writeJSONAtomic(filepath.Join(s.dataDir, "proxies.json"), s.Proxies)
}

func (s *Store) GetServers() []model.ServerConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.ServerConfig, len(s.Servers))
	copy(out, s.Servers)
	return out
}

func (s *Store) GetServerByID(id string) (model.ServerConfig, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, sv := range s.Servers {
		if sv.ID == id {
			return sv, true
		}
	}
	if len(s.Servers) > 0 {
		return s.Servers[0], true
	}
	return model.ServerConfig{}, false
}

func (s *Store) SaveServers(list []model.ServerConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Servers = make([]model.ServerConfig, len(list))
	copy(s.Servers, list)
	return writeJSONAtomic(filepath.Join(s.dataDir, "servers.json"), s.Servers)
}

func (s *Store) GetSettings() model.Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.Settings
}

func (s *Store) SaveSettings(cfg model.Settings) (model.Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Settings = NormalizeSettings(cfg)
	if err := writeJSONAtomic(filepath.Join(s.dataDir, "settings.json"), s.Settings); err != nil {
		return model.Settings{}, err
	}
	return s.Settings, nil
}

func (s *Store) AppendTradeHistory(rec model.TradeHistoryRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.TradeHistory = append([]model.TradeHistoryRecord{rec}, s.TradeHistory...)
	if len(s.TradeHistory) > maxTradeHistoryRecords {
		s.TradeHistory = s.TradeHistory[:maxTradeHistoryRecords]
	}
	return writeJSONAtomic(filepath.Join(s.dataDir, "trade_history.json"), s.TradeHistory)
}

func (s *Store) GetTradeHistory(serverFilter, kindFilter string, limit int) []model.TradeHistoryRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 {
		limit = 200
	}
	out := make([]model.TradeHistoryRecord, 0, len(s.TradeHistory))
	for _, r := range s.TradeHistory {
		if serverFilter != "" && !strings.EqualFold(r.Server, serverFilter) {
			continue
		}
		if kindFilter != "" && !strings.EqualFold(r.Kind, kindFilter) {
			continue
		}
		out = append(out, r)
		if len(out) >= limit {
			break
		}
	}
	return out
}

func (s *Store) ClearTradeHistory() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.TradeHistory = []model.TradeHistoryRecord{}
	return writeJSONAtomic(filepath.Join(s.dataDir, "trade_history.json"), s.TradeHistory)
}
