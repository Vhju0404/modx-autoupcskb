package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"auto-up-cskb/internal/model"
)

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst interface{}, allowEmpty bool) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		if allowEmpty && err == io.EOF {
			return true
		}
		writeErr(w, http.StatusBadRequest, "Dữ liệu JSON không hợp lệ: "+err.Error())
		return false
	}
	return true
}

// HTTPHandler cung cấp toàn bộ REST API, luồng SSE (/api/events) và Web UI nhúng theo docs/PROTOCOL.md.
func (a *App) HTTPHandler(frontendFS fs.FS, faviconICO []byte) http.Handler {
	mux := http.NewServeMux()
	fileServer := http.FileServer(http.FS(frontendFS))

	mux.HandleFunc("/api/events", a.handleSSE)
	mux.HandleFunc("/api/state", a.handleState)
	mux.HandleFunc("/api/accounts", a.handleAccountsRoot)
	mux.HandleFunc("/api/accounts/import", a.handleAccountsImport)
	mux.HandleFunc("/api/accounts/distribute-maydo", a.handleAccountsDistributeMayDo)
	mux.HandleFunc("/api/accounts/distribute-zones", a.handleAccountsDistributeZones)
	mux.HandleFunc("/api/accounts/bulk-delete", a.handleAccountsBulkDelete)
	mux.HandleFunc("/api/accounts/bulk-proxy", a.handleAccountsBulkProxy)
	mux.HandleFunc("/api/accounts/", a.handleAccountByID)
	mux.HandleFunc("/api/settings", a.handleSettings)
	mux.HandleFunc("/api/captcha/check", a.handleCaptchaCheck)
	mux.HandleFunc("/api/servers", a.handleServers)
	mux.HandleFunc("/api/servers/reset", a.handleServersReset)
	mux.HandleFunc("/api/trade/status", a.handleTradeStatus)
	mux.HandleFunc("/api/trade/cancel", a.handleTradeCancel)
	mux.HandleFunc("/api/history", a.handleHistory)
	mux.HandleFunc("/api/proxies", a.handleProxiesRoot)
	mux.HandleFunc("/api/proxies/check", a.handleProxiesCheck)
	mux.HandleFunc("/api/proxies/", a.handleProxyByID)
	mux.HandleFunc("/api/control/start", a.handleControlStart)
	mux.HandleFunc("/api/control/stop", a.handleControlStop)
	mux.HandleFunc("/api/control/start-all-farmers", a.handleControlStartAllFarmers)
	mux.HandleFunc("/api/control/stop-all", a.handleControlStopAll)
	mux.HandleFunc("/api/control/arrange", a.handleControlArrange)
	mux.HandleFunc("/api/control/focus", a.handleControlFocus)
	mux.HandleFunc("/api/control/cmd", a.handleControlCmd)
	mux.HandleFunc("/api/control/test-telegram", a.handleControlTestTelegram)
	mux.HandleFunc("/api/logs", a.handleLogs)

	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		if len(faviconICO) > 0 {
			w.Header().Set("Content-Type", "image/x-icon")
			w.Header().Set("Cache-Control", "public, max-age=3600")
			_, _ = w.Write(faviconICO)
			return
		}
		http.NotFound(w, r)
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		fileServer.ServeHTTP(w, r)
	})

	return mux
}

func (a *App) handleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "Trình duyệt không hỗ trợ SSE")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ch, unsub := a.SubscribeSSE()
	defer unsub()

	if b, err := json.Marshal(a.GetStateSnapshot()); err == nil {
		_, _ = fmt.Fprintf(w, "event: state\ndata: %s\n\n", b)
		flusher.Flush()
	}

	pingTicker := time.NewTicker(15 * time.Second)
	defer pingTicker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case frame, alive := <-ch:
			if !alive {
				return
			}
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", frame.Event, frame.Data)
			flusher.Flush()
		case <-pingTicker.C:
			_, _ = fmt.Fprintf(w, "event: ping\ndata: {\"ts\":%d}\n\n", model.NowUnixMs())
			flusher.Flush()
		}
	}
}

func (a *App) handleState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "Chỉ hỗ trợ GET")
		return
	}
	writeJSON(w, http.StatusOK, a.GetStateSnapshot())
}

func (a *App) handleAccountsRoot(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		q := r.URL.Query()
		writeJSON(w, http.StatusOK, a.ListAccounts(q.Get("role"), q.Get("server")))
	case http.MethodPost:
		var acc model.Account
		if !decodeJSONBody(w, r, &acc, false) {
			return
		}
		row, err := a.CreateAccount(acc)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, row)
	default:
		writeErr(w, http.StatusMethodNotAllowed, "Phương thức không được hỗ trợ")
	}
}

func (a *App) handleAccountsImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "Chỉ hỗ trợ POST")
		return
	}
	var req ImportAccountsRequest
	if !decodeJSONBody(w, r, &req, false) {
		return
	}
	res, err := a.ImportAccounts(req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *App) handleAccountsDistributeMayDo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "Chỉ hỗ trợ POST")
		return
	}
	var req DistributeMayDoRequest
	if !decodeJSONBody(w, r, &req, true) {
		return
	}
	res, err := a.DistributeMayDo(req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *App) handleAccountByID(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/accounts/")
	if rest == "" {
		writeErr(w, http.StatusNotFound, "Thiếu mã tài khoản")
		return
	}

	if strings.HasSuffix(rest, "/reset-stock") {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "Chỉ hỗ trợ POST")
			return
		}
		id, _ := url.PathUnescape(strings.TrimSuffix(rest, "/reset-stock"))
		var req ResetStockRequest
		if !decodeJSONBody(w, r, &req, true) {
			return
		}
		row, err := a.ResetAccountStock(id, req)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, row)
		return
	}

	id, _ := url.PathUnescape(rest)
	switch r.Method {
	case http.MethodGet:
		row, ok := a.mgr.GetAccountRow(id)
		if !ok {
			writeErr(w, http.StatusNotFound, "Không tìm thấy tài khoản")
			return
		}
		writeJSON(w, http.StatusOK, row)
	case http.MethodPut:
		var acc model.Account
		if !decodeJSONBody(w, r, &acc, false) {
			return
		}
		row, err := a.UpdateAccount(id, acc)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, row)
	case http.MethodDelete:
		if err := a.DeleteAccount(id); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "Phương thức không được hỗ trợ")
	}
}

func (a *App) handleSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, a.GetSettings())
	case http.MethodPut:
		var cfg model.Settings
		if !decodeJSONBody(w, r, &cfg, false) {
			return
		}
		saved, err := a.SaveSettings(cfg)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, saved)
	default:
		writeErr(w, http.StatusMethodNotAllowed, "Phương thức không được hỗ trợ")
	}
}

func (a *App) handleServers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, a.GetServers())
	case http.MethodPut:
		var list []model.ServerConfig
		if !decodeJSONBody(w, r, &list, false) {
			return
		}
		if err := a.SaveServers(list); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, a.GetServers())
	default:
		writeErr(w, http.StatusMethodNotAllowed, "Phương thức không được hỗ trợ")
	}
}

func (a *App) handleServersReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "Chỉ hỗ trợ POST")
		return
	}
	defs, err := a.ResetDefaultServers()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, defs)
}

func (a *App) handleTradeStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "Chỉ hỗ trợ GET")
		return
	}
	writeJSON(w, http.StatusOK, a.GetTradeStatus())
}

func (a *App) handleTradeCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "Chỉ hỗ trợ POST")
		return
	}
	var req CancelTradeRequest
	if !decodeJSONBody(w, r, &req, true) {
		return
	}
	a.CancelTrade(req)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleHistory(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		q := r.URL.Query()
		limit, _ := strconv.Atoi(q.Get("limit"))
		writeJSON(w, http.StatusOK, a.GetHistory(q.Get("server"), q.Get("kind"), limit))
	case http.MethodDelete:
		if err := a.ClearHistory(); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "Phương thức không được hỗ trợ")
	}
}

func (a *App) handleProxiesRoot(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, a.GetProxies())
	case http.MethodPost:
		var req AddProxiesRequest
		if !decodeJSONBody(w, r, &req, false) {
			return
		}
		res, err := a.AddProxies(req)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, res)
	default:
		writeErr(w, http.StatusMethodNotAllowed, "Phương thức không được hỗ trợ")
	}
}

func (a *App) handleProxiesCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "Chỉ hỗ trợ POST")
		return
	}
	var req CheckProxiesRequest
	if !decodeJSONBody(w, r, &req, true) {
		return
	}
	res, err := a.CheckProxies(req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *App) handleProxyByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeErr(w, http.StatusMethodNotAllowed, "Chỉ hỗ trợ DELETE")
		return
	}
	id, _ := url.PathUnescape(strings.TrimPrefix(r.URL.Path, "/api/proxies/"))
	if err := a.DeleteProxy(id); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleControlStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "Chỉ hỗ trợ POST")
		return
	}
	var req ControlAccountsRequest
	if !decodeJSONBody(w, r, &req, false) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"started": a.StartControl(req)})
}

func (a *App) handleControlStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "Chỉ hỗ trợ POST")
		return
	}
	var req ControlAccountsRequest
	if !decodeJSONBody(w, r, &req, false) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"stopped": a.StopControl(req)})
}

func (a *App) handleControlStartAllFarmers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "Chỉ hỗ trợ POST")
		return
	}
	var req StartAllFarmersRequest
	if !decodeJSONBody(w, r, &req, true) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"started": a.StartAllFarmers(req.Server, req.Headless)})
}

func (a *App) handleControlStopAll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "Chỉ hỗ trợ POST")
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"stopped": a.StopAll()})
}

func (a *App) handleControlArrange(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "Chỉ hỗ trợ POST")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "count": a.ArrangeWindows()})
}

func (a *App) handleControlFocus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "Chỉ hỗ trợ POST")
		return
	}
	var req ControlAccountsRequest
	if !decodeJSONBody(w, r, &req, false) {
		return
	}
	a.FocusWindow(req.AccountID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleControlCmd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "Chỉ hỗ trợ POST")
		return
	}
	var req HotCmdRequest
	if !decodeJSONBody(w, r, &req, false) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"sent": a.SendHotCmd(req)})
}

func (a *App) handleControlTestTelegram(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "Chỉ hỗ trợ POST")
		return
	}
	var req TestTelegramRequest
	if !decodeJSONBody(w, r, &req, true) {
		return
	}
	if err := a.TestTelegram(req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleLogs(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if limit <= 0 {
			limit = 200
		}
		writeJSON(w, http.StatusOK, a.GetLogs(limit))
	case http.MethodDelete:
		a.ClearLogs()
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "Phương thức không được hỗ trợ")
	}
}
