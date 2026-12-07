package main

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"auto-up-cskb/internal/desktop"
	"auto-up-cskb/internal/model"
	"auto-up-cskb/internal/proxy"
	"auto-up-cskb/internal/store"
)

type AddProxiesRequest struct {
	Lines       string `json:"lines"`
	DefaultType string `json:"default_type"`
}

type AddProxiesResult struct {
	Added   int               `json:"added"`
	Proxies []model.ProxyItem `json:"proxies"`
}

type CheckProxiesRequest struct {
	Server string   `json:"server"`
	IDs    []string `json:"ids"`
}

type ControlAccountsRequest struct {
	AccountID  string   `json:"account_id"`
	AccountIDs []string `json:"account_ids"`
	Headless   *bool    `json:"headless,omitempty"`
}

type StartAllFarmersRequest struct {
	Server   string `json:"server"`
	Headless *bool  `json:"headless,omitempty"`
}

type TestTelegramRequest struct {
	TelegramToken  string `json:"telegram_token"`
	TelegramChatID string `json:"telegram_chat_id"`
}

type HotCmdRequest struct {
	AccountID  string                 `json:"account_id"`
	AccountIDs []string               `json:"account_ids"`
	Action     string                 `json:"action"`
	Extra      map[string]interface{} `json:"extra,omitempty"`
}

func (a *App) GetSettings() model.Settings {
	return a.store.GetSettings()
}

func (a *App) SaveSettings(cfg model.Settings) (model.Settings, error) {
	prev := a.store.GetSettings()
	saved, err := a.store.SaveSettings(cfg)
	if err != nil {
		return model.Settings{}, err
	}
	a.mgr.BroadcastConfigSync()
	a.mgr.RetryPendingCaptchas()
	if prev.PrivacyMode != saved.PrivacyMode {
		a.mgr.SetPrivacyMode(saved.PrivacyMode)
	}
	if prev.WindowWidth != saved.WindowWidth || prev.WindowHeight != saved.WindowHeight || (!prev.AutoArrangeWindows && saved.AutoArrangeWindows) {
		a.mgr.ArrangeAllWindows()
	}
	a.scheduleStateEmit()
	return saved, nil
}

func (a *App) GetServers() []model.ServerConfig {
	return a.store.GetServers()
}

func (a *App) SaveServers(list []model.ServerConfig) error {
	for i := range list {
		if strings.TrimSpace(list[i].ID) == "" {
			list[i].ID = newID("sv")
		}
		if list[i].Port <= 0 {
			list[i].Port = 14445
		}
	}
	if err := a.store.SaveServers(list); err != nil {
		return err
	}
	a.scheduleStateEmit()
	return nil
}

func (a *App) ResetDefaultServers() ([]model.ServerConfig, error) {
	defs := store.DefaultOfficialServers()
	if err := a.store.SaveServers(defs); err != nil {
		return nil, err
	}
	a.scheduleStateEmit()
	return defs, nil
}

func (a *App) GetProxies() []model.ProxyItem {
	return a.store.GetProxies()
}

func (a *App) AddProxies(req AddProxiesRequest) (AddProxiesResult, error) {
	existing := a.store.GetProxies()
	seen := make(map[string]bool, len(existing))
	for _, p := range existing {
		seen[fmt.Sprintf("%s:%d:%s", p.Host, p.Port, p.Username)] = true
	}

	added := 0
	for _, line := range strings.Split(strings.ReplaceAll(req.Lines, "\r\n", "\n"), "\n") {
		p, err := proxy.ParseLine(line, req.DefaultType)
		if err != nil {
			continue
		}
		k := fmt.Sprintf("%s:%d:%s", p.Host, p.Port, p.Username)
		if seen[k] {
			continue
		}
		seen[k] = true
		p.ID = newID("prx")
		existing = append(existing, p)
		added++
	}
	if err := a.store.SaveProxies(existing); err != nil {
		return AddProxiesResult{}, err
	}
	a.scheduleStateEmit()
	return AddProxiesResult{Added: added, Proxies: existing}, nil
}

func (a *App) DeleteProxy(id string) error {
	list := a.store.GetProxies()
	kept := make([]model.ProxyItem, 0, len(list))
	for _, p := range list {
		if p.ID != id {
			kept = append(kept, p)
		}
	}
	if err := a.store.SaveProxies(kept); err != nil {
		return err
	}
	a.scheduleStateEmit()
	return nil
}

func (a *App) CheckProxies(req CheckProxiesRequest) ([]model.ProxyItem, error) {
	list := a.store.GetProxies()
	if len(list) == 0 {
		return list, nil
	}

	targetHost := "dragon1.teamobi.com"
	targetPort := 14445
	if sv, ok := a.store.GetServerByID(req.Server); ok && sv.Host != "" {
		targetHost = sv.Host
		if sv.Port > 0 {
			targetPort = sv.Port
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if len(req.IDs) == 0 {
		checked := proxy.CheckBatch(ctx, list, targetHost, targetPort, 16)
		if err := a.store.SaveProxies(checked); err != nil {
			return nil, err
		}
		a.scheduleStateEmit()
		return checked, nil
	}

	want := make(map[string]bool, len(req.IDs))
	for _, id := range req.IDs {
		want[id] = true
	}
	subset := make([]model.ProxyItem, 0, len(req.IDs))
	for _, p := range list {
		if want[p.ID] {
			subset = append(subset, p)
		}
	}
	checkedSub := proxy.CheckBatch(ctx, subset, targetHost, targetPort, 16)
	byID := make(map[string]model.ProxyItem, len(checkedSub))
	for _, p := range checkedSub {
		byID[p.ID] = p
	}
	for i := range list {
		if u, ok := byID[list[i].ID]; ok {
			list[i] = u
		}
	}
	if err := a.store.SaveProxies(list); err != nil {
		return nil, err
	}
	a.scheduleStateEmit()
	return checkedSub, nil
}

func collectControlIDs(req ControlAccountsRequest) []string {
	ids := make([]string, 0, len(req.AccountIDs)+1)
	seen := make(map[string]bool)
	if id := strings.TrimSpace(req.AccountID); id != "" {
		seen[id] = true
		ids = append(ids, id)
	}
	for _, id := range req.AccountIDs {
		id = strings.TrimSpace(id)
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids
}

func (a *App) StartControl(req ControlAccountsRequest) int {
	return a.mgr.StartAccounts(collectControlIDs(req), req.Headless)
}

func (a *App) StopControl(req ControlAccountsRequest) int {
	return a.mgr.StopAccounts(collectControlIDs(req))
}

func (a *App) StartAllFarmers(server string, headless *bool) int {
	return a.mgr.StartAllFarmers(server, headless)
}

func (a *App) StopAll() int {
	return a.mgr.StopAllTabs()
}

func (a *App) ArrangeWindows() int {
	return a.mgr.ArrangeAllWindows()
}

func (a *App) FocusWindow(accountID string) {
	a.mgr.FocusAccountWindow(accountID)
}

func (a *App) SendHotCmd(req HotCmdRequest) int {
	ids := collectControlIDs(ControlAccountsRequest{AccountID: req.AccountID, AccountIDs: req.AccountIDs})
	return a.mgr.SendHotCommand(ids, req.Action, req.Extra)
}

func (a *App) TestTelegram(req TestTelegramRequest) error {
	return a.mgr.TestTelegram(req.TelegramToken, req.TelegramChatID)
}

func (a *App) GetLogs(limit int) []model.LogEntry {
	return a.mgr.GetLogs(limit)
}

func (a *App) ClearLogs() {
	a.mgr.ClearLogs()
}

func (a *App) OpenDataFolder() {
	dir, _ := filepath.Abs(a.store.DataDir())
	cmd := exec.Command("explorer", dir)
	if err := cmd.Start(); err == nil {
		go func() { _ = cmd.Wait() }()
	}
}

func (a *App) ShutdownApp() {
	go func() {
		time.Sleep(150 * time.Millisecond)
		desktop.RequestTrayQuit()
	}()
}
