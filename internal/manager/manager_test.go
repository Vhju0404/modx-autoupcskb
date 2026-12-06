package manager

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"testing"
	"time"

	"auto-up-cskb/internal/model"
	"auto-up-cskb/internal/socket"
	"auto-up-cskb/internal/store"
)

func TestManagerSocketHandshakeAndLiveTradeFlow(t *testing.T) {
	dir := t.TempDir()
	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}

	// Cấp cổng động tránh đụng tiến trình khác.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	cfg := st.GetSettings()
	cfg.SocketPort = port
	cfg.GameExePath = "nonexistent_for_unit_test.exe"
	cfg.MeetMapID = 5
	cfg.MeetZoneID = -1
	cfg.CombineCskbAndMaydoTrip = false
	if _, err := st.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}

	if err := st.SaveAccounts([]model.Account{
		{ID: "f1", Username: "up01", Password: "p1", Role: model.RoleFarmer, Server: "sv1", Enabled: true, CharID: 1001, CharName: "Up01"},
		{ID: "st1", Username: "kho01", Password: "p2", Role: model.RoleStorage, Server: "sv1", Enabled: true, CharID: 2001, CharName: "Kho01"},
		{ID: "sp1", Username: "bom01", Password: "p3", Role: model.RoleSupplier, Server: "sv1", Enabled: true, ManualMaydoStock: 500},
	}); err != nil {
		t.Fatal(err)
	}

	mgr := New(st, nil)
	if err := mgr.Start(); err != nil {
		t.Fatalf("Manager Start failed: %v", err)
	}
	defer mgr.Stop()

	dial := func(accID, user, role string) (net.Conn, *bufio.Reader) {
		t.Helper()
		c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 2*time.Second)
		if err != nil {
			t.Fatalf("dial %s failed: %v", accID, err)
		}
		sig := store.ComputeSessionSig(accID)
		hello := fmt.Sprintf(`{"type":"hello","account_id":"%s","username":"%s","role":"%s","pid":9999,"sig":"%s"}`+"\n", accID, user, role, sig)
		if _, err := c.Write([]byte(hello)); err != nil {
			t.Fatalf("write hello %s failed: %v", accID, err)
		}
		return c, bufio.NewReader(c)
	}

	readCmd := func(c net.Conn, rd *bufio.Reader) socket.ServerCmd {
		t.Helper()
		_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
		line, err := rd.ReadString('\n')
		if err != nil {
			t.Fatalf("read cmd failed: %v", err)
		}
		var cmd socket.ServerCmd
		if err := json.Unmarshal([]byte(line), &cmd); err != nil {
			t.Fatalf("unmarshal cmd %q failed: %v", line, err)
		}
		return cmd
	}

	// 1. Kết nối cả Farmer và Storage trước (mô phỏng Storage đang thức sẵn).
	fConn, fRd := dial("f1", "up01", "farmer")
	defer fConn.Close()
	if c1 := readCmd(fConn, fRd); c1.Cmd != "session_sync" {
		t.Fatalf("expected session_sync for f1, got %+v", c1)
	}
	if c2 := readCmd(fConn, fRd); c2.Cmd != "config_sync" {
		t.Fatalf("expected config_sync for f1, got %+v", c2)
	}

	sConn, sRd := dial("st1", "kho01", "storage")
	defer sConn.Close()
	if c1 := readCmd(sConn, sRd); c1.Cmd != "session_sync" {
		t.Fatalf("expected session_sync for st1, got %+v", c1)
	}
	if c2 := readCmd(sConn, sRd); c2.Cmd != "config_sync" {
		t.Fatalf("expected config_sync for st1, got %+v", c2)
	}

	// 2. Storage gửi inventory_synced: box=999, bag=320 -> chỉ còn nhận được đúng 679!
	_, _ = sConn.Write([]byte(`{"type":"inventory_synced","account_id":"st1","payload":{"char_id":2001,"char_name":"Kho01","bag_cskb":320,"box_cskb":999,"bag_free":8,"box_free":5}}` + "\n"))
	time.Sleep(80 * time.Millisecond)

	// 3. Farmer gửi trade_request 999 CSKB -> cả 2 phải nhận ngay trade_assign với qty=679!
	_, _ = fConn.Write([]byte(`{"type":"trade_request","account_id":"f1","payload":{"kind":"deposit_cskb","char_id":1001,"char_name":"Up01","bag_cskb":999,"bag_maydo":20,"bag_free":10}}` + "\n"))

	fAssign := readCmd(fConn, fRd)
	sAssign := readCmd(sConn, sRd)
	if fAssign.Cmd != "trade_assign" || sAssign.Cmd != "trade_assign" {
		t.Fatalf("expected trade_assign for both, got f=%s s=%s", fAssign.Cmd, sAssign.Cmd)
	}
	fMap := fAssign.Data.(map[string]interface{})
	if int(fMap["qty"].(float64)) != 679 {
		t.Fatalf("expected exact qty 679, got %v", fMap["qty"])
	}
	sid := fMap["session_id"].(string)

	// 4. Farmer chốt khu vắng K14 -> Storage nhận trade_zone_update K14!
	_, _ = fConn.Write([]byte(fmt.Sprintf(`{"type":"meet_zone_locked","account_id":"f1","payload":{"session_id":"%s","meet_map_id":5,"meet_zone_id":14,"zone_players":1,"zone_max":15}}`+"\n", sid)))
	zCmd := readCmd(sConn, sRd)
	if zCmd.Cmd != "trade_zone_update" {
		t.Fatalf("expected trade_zone_update, got %+v", zCmd)
	}

	// 5. Farmer báo hoàn tất 679 CSKB (Storage thành 999/999 FULL!).
	_, _ = fConn.Write([]byte(fmt.Sprintf(`{"type":"trade_progress","account_id":"f1","payload":{"session_id":"%s","stage":"completed","actual_qty":679,"giver_after_bag":320,"receiver_after_bag":999,"receiver_after_box":999}}`+"\n", sid)))
	time.Sleep(100 * time.Millisecond)

	// Verify persisted storage_full = true và TradeHistory có 1 bản ghi success!
	st1, _ := st.GetAccountByID("st1")
	if !st1.StorageFull || st1.BagCSKB != 999 || st1.BoxCSKB != 999 {
		t.Fatalf("expected st1 persisted full 999/999, got %+v", st1)
	}
	hist := st.GetTradeHistory("sv1", model.TradeKindDepositCSKB, 10)
	if len(hist) != 1 || hist[0].Qty != 679 || hist[0].Status != "success" {
		t.Fatalf("expected 1 success history with qty=679, got %+v", hist)
	}

	// Verify summary counts.
	sum := mgr.GetSummary(20299)
	if sum.TotalFarmers != 1 || sum.TotalStorages != 1 || sum.StorageFullCount != 1 || sum.TotalSuppliers != 1 || sum.TotalMaydoStock != 500 {
		t.Fatalf("unexpected dashboard summary: %+v", sum)
	}
}

func TestSwarmExitIgnoresStaleControlStopAndVisibleMode(t *testing.T) {
	dir := t.TempDir()
	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveAccounts([]model.Account{
		{ID: "f1", Username: "up01", Password: "p1", Role: model.RoleFarmer, Server: "sv1", Enabled: true},
	}); err != nil {
		t.Fatal(err)
	}
	mgr := New(st, nil)

	// 1. Late StoppedByControl while account already switched to Visible mode must not stop it.
	mgr.mu.Lock()
	rt := mgr.getOrCreateRuntimeLocked("f1")
	rt.Running = true
	rt.Headless = false
	rt.StartedAt = model.NowUnixMs() - 10000
	mgr.mu.Unlock()
	mgr.handleSwarmSessionExit("f1", "StoppedByControl")
	mgr.mu.RLock()
	stillVisible := mgr.runtimes["f1"].Running && !mgr.runtimes["f1"].Headless
	mgr.mu.RUnlock()
	if !stillVisible {
		t.Fatalf("stale swarm exit clobbered running Visible tab")
	}

	// 2. Late StoppedByControl right after fresh Headless restart (<3s) must not clobber new session.
	mgr.mu.Lock()
	rt = mgr.getOrCreateRuntimeLocked("f1")
	rt.Running = true
	rt.Headless = true
	rt.StartedAt = model.NowUnixMs()
	mgr.mu.Unlock()
	mgr.handleSwarmSessionExit("f1", "StoppedByControl")
	mgr.mu.RLock()
	stillFreshHeadless := mgr.runtimes["f1"].Running && mgr.runtimes["f1"].Headless
	mgr.mu.RUnlock()
	if !stillFreshHeadless {
		t.Fatalf("stale StoppedByControl clobbered fresh Headless restart")
	}

	// 3. Real crash/disconnect (>3s) properly marks Headless stopped.
	mgr.mu.Lock()
	mgr.runtimes["f1"].StartedAt = model.NowUnixMs() - 10000
	mgr.mu.Unlock()
	mgr.handleSwarmSessionExit("f1", "Error(\"eof\")")
	mgr.mu.RLock()
	stoppedCleanly := !mgr.runtimes["f1"].Running
	mgr.mu.RUnlock()
	if !stoppedCleanly {
		t.Fatalf("expected real headless exit to mark runtime stopped")
	}
}
