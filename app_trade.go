package main

import (
	"net/http"

	"auto-up-cskb/internal/model"
)

type CancelTradeRequest struct {
	SessionID string `json:"session_id"`
	AccountID string `json:"account_id"`
	All       bool   `json:"all"`
	Reason    string `json:"reason,omitempty"`
}

func (a *App) GetTradeStatus() model.TradeStatusSnapshot {
	return a.mgr.GetTradeSnapshot()
}

func (a *App) CancelTrade(req CancelTradeRequest) {
	a.mgr.CancelTrade(req.SessionID, req.AccountID, req.All, req.Reason)
}

func (a *App) GetHistory(server, kind string, limit int) []model.TradeHistoryRecord {
	return a.store.GetTradeHistory(server, kind, limit)
}

func (a *App) ClearHistory() error {
	if err := a.store.ClearTradeHistory(); err != nil {
		return err
	}
	a.scheduleStateEmit()
	return nil
}

func (a *App) handleAccountsDistributeZones(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "Chỉ hỗ trợ POST")
		return
	}
	var req DistributeZonesRequest
	if !decodeJSONBody(w, r, &req, true) {
		return
	}
	res, err := a.DistributeZones(req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}
