package manager

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"auto-up-cskb/internal/model"
	"auto-up-cskb/internal/socket"
	"auto-up-cskb/internal/store"
)

func TestPendingCaptchaAutoSolvesAfterKeySaved(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "ab_live_ok" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte("false|Sai key"))
			return
		}
		_, _ = w.Write([]byte("true|79135"))
	}))
	defer srv.Close()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg := st.GetSettings()
	cfg.SocketPort = port
	cfg.CaptchaAutoSolve = true
	cfg.CaptchaAPIKey = ""
	cfg.CaptchaURL = "" // mặc định -> đòi API Key trước
	if _, err := st.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveAccounts([]model.Account{
		{ID: "cap1", Username: "farmer1", Password: "p1", Role: model.RoleFarmer, Server: "sv4", Enabled: true},
	}); err != nil {
		t.Fatal(err)
	}

	mgr := New(st, nil)
	if err := mgr.Start(); err != nil {
		t.Fatal(err)
	}
	defer mgr.Stop()

	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	rd := bufio.NewReader(c)
	sig := store.ComputeSessionSig("cap1")
	_, _ = c.Write([]byte(fmt.Sprintf(`{"type":"hello","account_id":"cap1","username":"farmer1","role":"farmer","pid":8888,"sig":"%s"}`+"\n", sig)))

	readCmd := func() socket.ServerCmd {
		t.Helper()
		_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
		line, err := rd.ReadString('\n')
		if err != nil {
			t.Fatalf("read cmd failed: %v", err)
		}
		var cmd socket.ServerCmd
		if err := json.Unmarshal([]byte(line), &cmd); err != nil {
			t.Fatalf("unmarshal cmd failed: %v", err)
		}
		return cmd
	}
	_ = readCmd() // session_sync
	_ = readCmd() // config_sync

	// 1. Client gặp captcha TRƯỚC khi người dùng nhập API Key -> trả lỗi thiếu key & cache ảnh pending
	_, _ = c.Write([]byte(`{"type":"captcha","account_id":"cap1","payload":{"request_id":"req1","image_b64":"iVBORw0KGgo=","hint":"13579"}}` + "\n"))
	cErr := readCmd()
	if cErr.Cmd != "captcha_answer" {
		t.Fatalf("expected captcha_answer error, got %+v", cErr)
	}
	mErr := cErr.Data.(map[string]interface{})
	if mErr["error"] == "" {
		t.Fatalf("expected missing key error, got %+v", mErr)
	}

	// 2. Người dùng dán API Key + Lưu cài đặt -> RetryPendingCaptchas phải tự giải ngay ảnh đang treo!
	cfg.CaptchaAPIKey = "ab_live_ok"
	cfg.CaptchaURL = srv.URL + "/api/solve-text"
	if _, err := st.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}
	mgr.RetryPendingCaptchas()

	cAns := readCmd()
	if cAns.Cmd != "captcha_answer" {
		t.Fatalf("expected solved captcha_answer, got %+v", cAns)
	}
	mAns := cAns.Data.(map[string]interface{})
	if mAns["answer"] != "79135" {
		t.Fatalf("expected answer 79135, got %+v", mAns)
	}
}
