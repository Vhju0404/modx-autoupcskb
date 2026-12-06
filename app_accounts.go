package main

import (
	"errors"
	"fmt"
	"strings"

	"auto-up-cskb/internal/manager"
	"auto-up-cskb/internal/model"
	"auto-up-cskb/internal/proxy"
	"auto-up-cskb/internal/store"
	"auto-up-cskb/internal/tradehub"
)

type ImportAccountsRequest struct {
	Role        string `json:"role"`
	Server      string `json:"server"`
	ProxyID     string `json:"proxy_id"`
	CustomProxy string `json:"custom_proxy,omitempty"`
	Lines       string `json:"lines"`
}

type ImportAccountsResult struct {
	Imported int      `json:"imported"`
	Skipped  int      `json:"skipped"`
	Errors   []string `json:"errors"`
}

type DistributeMayDoRequest struct {
	Server        string   `json:"server"`
	TotalOverride int      `json:"total_override"`
	AccountIDs    []string `json:"account_ids"`
}

type DistributeZonesRequest struct {
	Server    string `json:"server"`
	Mode      string `json:"mode"` // "sequential" | "auto_split"
	StartZone int    `json:"start_zone"`
}

type ResetStockRequest struct {
	ManualMaydoStock *int `json:"manual_maydo_stock,omitempty"`
	ResetCounts      bool `json:"reset_counts,omitempty"`
}

func (a *App) ListAccounts(roleFilter, serverFilter string) []model.AccountRow {
	return a.mgr.GetAccountRows(roleFilter, serverFilter)
}

func (a *App) CreateAccount(acc model.Account) (model.AccountRow, error) {
	acc.Username = strings.TrimSpace(acc.Username)
	if acc.Username == "" {
		return model.AccountRow{}, errors.New("tên tài khoản không được để trống")
	}
	if acc.Password == "" {
		return model.AccountRow{}, errors.New("mật khẩu không được để trống khi tạo tài khoản mới")
	}
	acc.Role = store.NormalizeRole(acc.Role)
	if strings.TrimSpace(acc.Server) == "" {
		acc.Server = "sv1"
	}
	if err := validateCustomProxy(&acc); err != nil {
		return model.AccountRow{}, err
	}

	// Kiểm tra trùng username + server.
	for _, existing := range a.store.GetAccounts() {
		if strings.EqualFold(existing.Username, acc.Username) && strings.EqualFold(existing.Server, acc.Server) {
			return model.AccountRow{}, fmt.Errorf("tài khoản %s đã tồn tại ở %s", acc.Username, acc.Server)
		}
	}

	acc.ID = newID("acc")
	acc.CreatedAt = model.NowUnixMs()
	if acc.FarmMapID == 0 {
		acc.FarmMapID = -1
	}
	if _, err := a.store.UpdateAccount(acc); err != nil {
		return model.AccountRow{}, err
	}
	row, _ := a.mgr.GetAccountRow(acc.ID)
	a.broadcastSSE("account", row)
	a.mgr.TriggerTradeSchedule()
	return row, nil
}

func (a *App) UpdateAccount(id string, acc model.Account) (model.AccountRow, error) {
	oldAcc, exists := a.store.GetAccountByID(id)
	if !exists {
		return model.AccountRow{}, errors.New("không tìm thấy tài khoản cần cập nhật")
	}

	acc.ID = id
	acc.Username = strings.TrimSpace(acc.Username)
	if acc.Username == "" {
		acc.Username = oldAcc.Username
	}
	if strings.TrimSpace(acc.Role) == "" {
		acc.Role = oldAcc.Role
	} else {
		acc.Role = store.NormalizeRole(acc.Role)
	}
	if strings.TrimSpace(acc.Server) == "" {
		acc.Server = oldAcc.Server
	}
	if acc.CreatedAt == 0 {
		acc.CreatedAt = oldAcc.CreatedAt
	}
	if err := validateCustomProxy(&acc); err != nil {
		return model.AccountRow{}, err
	}

	// Giữ lại tồn kho bền vững nếu payload UI gửi số 0 mặc định mà không cố ý xóa.
	if acc.LastInventorySync == 0 && oldAcc.LastInventorySync > 0 &&
		acc.BagCSKB == 0 && acc.BoxCSKB == 0 && acc.BagMaydo == 0 && acc.BoxMaydo == 0 {
		acc.BagCSKB = oldAcc.BagCSKB
		acc.BoxCSKB = oldAcc.BoxCSKB
		acc.BagMaydo = oldAcc.BagMaydo
		acc.BoxMaydo = oldAcc.BoxMaydo
		acc.BagFree = oldAcc.BagFree
		acc.BoxFree = oldAcc.BoxFree
		acc.CharID = oldAcc.CharID
		acc.CharName = oldAcc.CharName
		acc.StorageFull = oldAcc.StorageFull
		acc.SupplierEmpty = oldAcc.SupplierEmpty
		acc.LastInventorySync = oldAcc.LastInventorySync
	}

	if _, err := a.store.UpdateAccount(acc); err != nil {
		return model.AccountRow{}, err
	}
	a.mgr.ResetCircuitBreaker([]string{id})
	a.mgr.SendConfigSyncTo(id)
	row, _ := a.mgr.GetAccountRow(id)
	a.broadcastSSE("account", row)
	a.mgr.TriggerTradeSchedule()
	return row, nil
}

func (a *App) DeleteAccount(id string) error {
	if _, exists := a.store.GetAccountByID(id); !exists {
		return errors.New("không tìm thấy tài khoản cần xóa")
	}
	a.mgr.PurgeAccount(id)
	if err := a.store.DeleteAccounts([]string{id}); err != nil {
		return err
	}
	a.scheduleStateEmit()
	return nil
}

func (a *App) ImportAccounts(req ImportAccountsRequest) (ImportAccountsResult, error) {
	raw := strings.TrimPrefix(req.Lines, "\uFEFF")
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")

	role := store.NormalizeRole(req.Role)
	server := strings.TrimSpace(req.Server)
	if server == "" {
		server = "sv1"
	}
	proxyID := strings.TrimSpace(req.ProxyID)
	if proxyID == "" {
		proxyID = "home"
	}
	customPrx := strings.TrimSpace(req.CustomProxy)
	if customPrx != "" {
		cp, err := proxy.ParseLine(customPrx, "http")
		if err != nil {
			return ImportAccountsResult{}, fmt.Errorf("proxy riêng không hợp lệ: %v", err)
		}
		customPrx = proxy.NormalizeRaw(cp)
		proxyID = "custom"
	}

	existing := a.store.GetAccounts()
	seen := make(map[string]bool, len(existing))
	for _, e := range existing {
		seen[strings.ToLower(e.Username)+"@"+strings.ToLower(e.Server)] = true
	}

	res := ImportAccountsResult{Errors: []string{}}
	for idx, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := splitAccountLine(line)
		if len(parts) < 2 {
			res.Skipped++
			res.Errors = append(res.Errors, fmt.Sprintf("Dòng %d sai định dạng (cần taikhoan|matkhau)", idx+1))
			continue
		}
		user := strings.TrimSpace(parts[0])
		pass := strings.TrimSpace(parts[1])
		if user == "" || pass == "" {
			res.Skipped++
			res.Errors = append(res.Errors, fmt.Sprintf("Dòng %d thiếu tài khoản hoặc mật khẩu", idx+1))
			continue
		}

		key := strings.ToLower(user) + "@" + strings.ToLower(server)
		if seen[key] {
			res.Skipped++
			continue
		}
		seen[key] = true

		note := ""
		if len(parts) >= 3 {
			note = strings.TrimSpace(parts[2])
		}
		existing = append(existing, model.Account{
			ID:               newID("acc"),
			Username:         user,
			Password:         pass,
			Role:             role,
			Server:           server,
			ProxyID:          proxyID,
			CustomProxy:      customPrx,
			Enabled:          true,
			Note:             note,
			CreatedAt:        model.NowUnixMs(),
			FarmMapID:        -1,
			FarmZoneID:       -1,
			ManualMaydoStock: -1,
		})
		res.Imported++
	}

	if res.Imported > 0 {
		if err := a.store.SaveAccounts(existing); err != nil {
			return ImportAccountsResult{}, err
		}
		a.scheduleStateEmit()
		a.mgr.TriggerTradeSchedule()
	}
	return res, nil
}

func (a *App) DistributeMayDo(req DistributeMayDoRequest) (tradehub.DistributeMayDoResult, error) {
	cfg := a.store.GetSettings()
	accounts := a.store.GetAccounts()
	server := strings.TrimSpace(req.Server)
	if server == "__ALL__" {
		server = "all"
	}

	result := tradehub.DistributeMayDoEvenly(server, req.TotalOverride, accounts, req.AccountIDs, cfg.MaxStack)
	if result.FarmerCount == 0 {
		return result, errors.New("không có Acc Up nào thuộc Server đã chọn để chia Máy Dò")
	}
	if result.TotalStock <= 0 {
		return result, errors.New("tổng Máy Dò bằng 0 — hãy nhập tồn dự kiến cho Acc Bơm hoặc nhập ô ghi đè tổng số")
	}

	updatedIDs, err := a.store.ApplyMaydoQuotas(result.Quotas)
	if err != nil {
		return result, err
	}
	result.UpdatedIDs = updatedIDs
	for _, id := range updatedIDs {
		a.mgr.SendConfigSyncTo(id)
	}
	a.scheduleStateEmit()
	return result, nil
}

func (a *App) DistributeZones(req DistributeZonesRequest) (manager.DistributeZonesResult, error) {
	cfg := a.store.GetSettings()
	accounts := a.store.GetAccounts()
	startZone := req.StartZone
	if startZone < 0 {
		startZone = 2
	}
	res := manager.PlanFarmerZoneSplit(accounts, cfg, req.Server, req.Mode, startZone)
	if res.FarmerCount == 0 {
		return res, errors.New("không có Acc Up nào thuộc Server đã chọn để chia khu")
	}

	updatedIDs, err := a.store.ApplyFarmZones(res.Zones)
	if err != nil {
		return res, err
	}
	res.UpdatedIDs = updatedIDs

	if res.Mode == "auto_split" && cfg.FarmZoneMode != "auto_split" {
		cfg.FarmZoneMode = "auto_split"
		cfg.FarmZoneID = -1
		_, _ = a.store.SaveSettings(cfg)
		a.mgr.BroadcastConfigSync()
	} else {
		for _, id := range updatedIDs {
			a.mgr.SendConfigSyncTo(id)
		}
	}
	a.scheduleStateEmit()
	return res, nil
}

func (a *App) ResetAccountStock(id string, req ResetStockRequest) (model.AccountRow, error) {
	_, ok, err := a.store.ResetAccountStock(id, req.ManualMaydoStock, req.ResetCounts)
	if err != nil {
		return model.AccountRow{}, err
	}
	if !ok {
		return model.AccountRow{}, errors.New("không tìm thấy tài khoản")
	}
	a.mgr.ResetCircuitBreaker([]string{id})
	row, _ := a.mgr.GetAccountRow(id)
	a.broadcastSSE("account", row)
	a.mgr.TriggerTradeSchedule()
	return row, nil
}

func validateCustomProxy(acc *model.Account) error {
	acc.CustomProxy = strings.TrimSpace(acc.CustomProxy)
	if acc.CustomProxy != "" {
		cp, err := proxy.ParseLine(acc.CustomProxy, "http")
		if err != nil {
			return fmt.Errorf("proxy riêng không hợp lệ: %v", err)
		}
		acc.CustomProxy = proxy.NormalizeRaw(cp)
		acc.ProxyID = "custom"
	} else if acc.ProxyID == "custom" {
		acc.ProxyID = "home"
	}
	return nil
}

func splitAccountLine(line string) []string {
	for _, sep := range []string{"|", "\t", ";", ":"} {
		if strings.Contains(line, sep) {
			return strings.Split(line, sep)
		}
	}
	return []string{line}
}
