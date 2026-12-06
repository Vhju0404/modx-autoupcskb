package manager

import (
	"net"
	"strings"
	"testing"
	"time"

	"auto-up-cskb/internal/model"
	"auto-up-cskb/internal/store"
)

func TestProbeNROHandshake(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				var req [3]byte
				if _, err := conn.Read(req[:]); err != nil || req[0] != 0xE5 {
					return
				}
				// Phản hồi cmd -27 hợp lệ: header [0xE5, 0x00, 0x05] + keyLen=4 + 4 byte key
				_, _ = conn.Write([]byte{0xE5, 0x00, 0x05, 0x04, 1, 2, 3, 4})
			}(c)
		}
	}()

	if !ProbeNROHandshake(ln.Addr().String(), 2*time.Second) {
		t.Fatal("expected ProbeNROHandshake to succeed against mock NRO server")
	}

	// Đóng listener -> phải trả false.
	_ = ln.Close()
	if ProbeNROHandshake(ln.Addr().String(), 500*time.Millisecond) {
		t.Fatal("expected ProbeNROHandshake to fail on closed port")
	}
}

func TestMaxTabsAndMaintenanceState(t *testing.T) {
	dir := t.TempDir()
	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg := st.GetSettings()
	cfg.MaxTabs = 1
	cfg.GameExePath = "nonexistent_for_unit_test.exe"
	if _, err := st.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveAccounts([]model.Account{
		{ID: "f1", Username: "u1", Password: "p1", Role: model.RoleFarmer, Server: "sv1", Enabled: true},
		{ID: "f2", Username: "u2", Password: "p2", Role: model.RoleFarmer, Server: "sv1", Enabled: true},
	}); err != nil {
		t.Fatal(err)
	}

	mgr := New(st, nil)
	// Giả lập 1 tab farmer đang chạy -> gọi StartOne cho f2 phải bị chặn bởi MaxTabs=1.
	mgr.mu.Lock()
	mgr.runtimes["f1"] = &model.AccountRuntime{AccountID: "f1", Running: true, PID: 999999}
	mgr.mu.Unlock()

	err = mgr.StartOne("f2")
	if err == nil || !strings.Contains(err.Error(), "giới hạn") {
		t.Fatalf("expected MaxTabs error, got %v", err)
	}

	// Bật bảo trì -> GetMaintenanceStatus phải trả true, sau đó StopAllTabs xóa trạng thái bảo trì.
	mgr.handleServerMaintenance("f1", "u1", "sv1", "imminent|Server bảo trì sau 1 phút")
	inMaint, reason := mgr.GetMaintenanceStatus()
	if !inMaint || reason == "" {
		t.Fatalf("expected maintenance active, got (%v, %q)", inMaint, reason)
	}
	if sum := mgr.GetSummary(20299); !sum.InMaintenance {
		t.Fatalf("expected DashboardSummary.InMaintenance=true, got %+v", sum)
	}
}
