package main

import (
	"net/http"
	"strings"

	"auto-up-cskb/internal/captcha"
)

type CheckCaptchaKeyRequest struct {
	URL    string `json:"url"`
	APIKey string `json:"api_key"`
}

type BulkAccountIDsRequest struct {
	AccountIDs []string `json:"account_ids"`
}

type BulkProxyRequest struct {
	AccountIDs []string `json:"account_ids"`
	ProxyID    string   `json:"proxy_id"`
}

func (a *App) CheckCaptchaKey(req CheckCaptchaKeyRequest) captcha.CheckResult {
	return a.mgr.CheckCaptchaKey(req.URL, req.APIKey)
}

func (a *App) BulkDeleteAccounts(ids []string) (int, error) {
	clean := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		if _, ok := a.store.GetAccountByID(id); !ok {
			continue
		}
		seen[id] = true
		clean = append(clean, id)
	}
	if len(clean) == 0 {
		return 0, nil
	}
	for _, id := range clean {
		a.mgr.PurgeAccount(id)
	}
	if err := a.store.DeleteAccounts(clean); err != nil {
		return 0, err
	}
	a.scheduleStateEmit()
	return len(clean), nil
}

func (a *App) BulkUpdateProxy(ids []string, proxyID string) (int, error) {
	proxyID = strings.TrimSpace(proxyID)
	if proxyID == "" {
		proxyID = "home"
	}
	updated := 0
	for _, id := range ids {
		acc, ok := a.store.GetAccountByID(strings.TrimSpace(id))
		if !ok {
			continue
		}
		acc.ProxyID = proxyID
		if proxyID != "custom" {
			acc.CustomProxy = ""
		}
		if _, err := a.store.UpdateAccount(acc); err != nil {
			return updated, err
		}
		updated++
	}
	if updated > 0 {
		a.scheduleStateEmit()
	}
	return updated, nil
}

func (a *App) handleCaptchaCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "Chỉ hỗ trợ POST")
		return
	}
	var req CheckCaptchaKeyRequest
	if !decodeJSONBody(w, r, &req, true) {
		return
	}
	writeJSON(w, http.StatusOK, a.CheckCaptchaKey(req))
}

func (a *App) handleAccountsBulkDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "Chỉ hỗ trợ POST")
		return
	}
	var req BulkAccountIDsRequest
	if !decodeJSONBody(w, r, &req, false) {
		return
	}
	n, err := a.BulkDeleteAccounts(req.AccountIDs)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"deleted": n})
}

func (a *App) handleAccountsBulkProxy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "Chỉ hỗ trợ POST")
		return
	}
	var req BulkProxyRequest
	if !decodeJSONBody(w, r, &req, false) {
		return
	}
	n, err := a.BulkUpdateProxy(req.AccountIDs, req.ProxyID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"updated": n})
}
