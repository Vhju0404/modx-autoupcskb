package main

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"auto-up-cskb/internal/model"
	"auto-up-cskb/internal/store"
	"auto-up-cskb/internal/tradehub"
)

func TestRESTAPIEndToEnd(t *testing.T) {
	dir := t.TempDir()

	// Seed settings với cổng socket động để không đụng phiên đang chạy khác.
	stSeed, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	sockPort := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	cfg := stSeed.GetSettings()
	cfg.SocketPort = sockPort
	if _, err := stSeed.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}

	app, err := NewAppWithDataDir(dir)
	if err != nil {
		t.Fatalf("NewAppWithDataDir failed: %v", err)
	}
	defer app.shutdown()
	app.activeWebPort = 20299

	subFS, err := embeddedFrontendFS()
	if err != nil {
		t.Fatalf("embeddedFrontendFS failed: %v", err)
	}
	handler := app.HTTPHandler(subFS, appIconBytes)

	doReq := func(method, path string, body interface{}) *httptest.ResponseRecorder {
		t.Helper()
		var buf bytes.Buffer
		if body != nil {
			if err := json.NewEncoder(&buf).Encode(body); err != nil {
				t.Fatal(err)
			}
		}
		req := httptest.NewRequest(method, path, &buf)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		return rr
	}

	// 1. GET /api/state checks CSKB brand subtitle (no legacy strings!) and integrity OK.
	rr := doReq(http.MethodGet, "/api/state", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /api/state status=%d body=%s", rr.Code, rr.Body.String())
	}
	var snap StateSnapshot
	if err := json.Unmarshal(rr.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	if !snap.Brand.Verified || snap.Brand.Subtitle != "Auto Up CSKB 24/7" {
		t.Fatalf("unexpected brand meta: %+v", snap.Brand)
	}

	// 2. POST /api/accounts/import for 2 farmers on sv1 + POST /api/accounts for 1 supplier with 700 manual stock.
	rr = doReq(http.MethodPost, "/api/accounts/import", ImportAccountsRequest{
		Role: "farmer", Server: "sv1", ProxyID: "home",
		Lines: "up01|pass1\nup02:pass2\n",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("import failed: %d %s", rr.Code, rr.Body.String())
	}
	var impRes ImportAccountsResult
	_ = json.Unmarshal(rr.Body.Bytes(), &impRes)
	if impRes.Imported != 2 {
		t.Fatalf("expected 2 imported farmers, got %+v", impRes)
	}

	rr = doReq(http.MethodPost, "/api/accounts", model.Account{
		Username: "bom01", Password: "pw", Role: "supplier", Server: "sv1", Enabled: true, ManualMaydoStock: 700,
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create supplier failed: %d %s", rr.Code, rr.Body.String())
	}

	// 3. POST /api/accounts/distribute-maydo -> 700 / 2 = 350 per farmer!
	rr = doReq(http.MethodPost, "/api/accounts/distribute-maydo", DistributeMayDoRequest{Server: "sv1"})
	if rr.Code != http.StatusOK {
		t.Fatalf("distribute failed: %d %s", rr.Code, rr.Body.String())
	}
	var distRes tradehub.DistributeMayDoResult
	_ = json.Unmarshal(rr.Body.Bytes(), &distRes)
	if distRes.TotalMaydo != 700 || distRes.FarmerCount != 2 || distRes.QuotaPerFarmer != 350 || len(distRes.UpdatedIDs) != 2 {
		t.Fatalf("unexpected distribute result: %+v", distRes)
	}

	// 4. Create storage, mark full, then POST /api/accounts/{id}/reset-stock -> clears full!
	rr = doReq(http.MethodPost, "/api/accounts", model.Account{
		Username: "kho01", Password: "pw", Role: "storage", Server: "sv1", Enabled: true,
		BagCSKB: 999, BoxCSKB: 999, StorageFull: true, LastInventorySync: 1000,
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create storage failed: %d %s", rr.Code, rr.Body.String())
	}
	var stRow model.AccountRow
	_ = json.Unmarshal(rr.Body.Bytes(), &stRow)

	rr = doReq(http.MethodPost, "/api/accounts/"+stRow.Account.ID+"/reset-stock", map[string]interface{}{})
	if rr.Code != http.StatusOK {
		t.Fatalf("reset-stock failed: %d %s", rr.Code, rr.Body.String())
	}
	var resetRow model.AccountRow
	_ = json.Unmarshal(rr.Body.Bytes(), &resetRow)
	if resetRow.Account.StorageFull || resetRow.Account.BagCSKB != 0 || resetRow.Account.BoxCSKB != 0 {
		t.Fatalf("expected reset storage clear, got %+v", resetRow.Account)
	}

	// 5. GET /api/trade/status & PUT /api/settings & GET / (embedded frontend index.html).
	rr = doReq(http.MethodGet, "/api/trade/status", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("trade status failed: %d", rr.Code)
	}
	rr = doReq(http.MethodGet, "/", nil)
	if rr.Code != http.StatusOK || !bytes.Contains(rr.Body.Bytes(), []byte("Auto Up CSKB")) {
		t.Fatalf("embedded frontend GET / failed: status=%d len=%d", rr.Code, rr.Body.Len())
	}

	// 6. POST /api/captcha/check (offline invalid URL -> status=error) & bulk-proxy / bulk-delete.
	rr = doReq(http.MethodPost, "/api/captcha/check", CheckCaptchaKeyRequest{URL: "bad-url", APIKey: "ab_test"})
	if rr.Code != http.StatusOK || !bytes.Contains(rr.Body.Bytes(), []byte(`"status":"error"`)) {
		t.Fatalf("captcha check unexpected: %d %s", rr.Code, rr.Body.String())
	}
	rr = doReq(http.MethodPost, "/api/accounts/bulk-proxy", BulkProxyRequest{AccountIDs: []string{stRow.Account.ID}, ProxyID: "auto"})
	if rr.Code != http.StatusOK || !bytes.Contains(rr.Body.Bytes(), []byte(`"updated":1`)) {
		t.Fatalf("bulk-proxy failed: %d %s", rr.Code, rr.Body.String())
	}
	rr = doReq(http.MethodPost, "/api/accounts/bulk-delete", BulkAccountIDsRequest{AccountIDs: []string{stRow.Account.ID}})
	if rr.Code != http.StatusOK || !bytes.Contains(rr.Body.Bytes(), []byte(`"deleted":1`)) {
		t.Fatalf("bulk-delete failed: %d %s", rr.Code, rr.Body.String())
	}
}
