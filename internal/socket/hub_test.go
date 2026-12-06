package socket

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"
)

func TestHubCSKBMessagesAndConcurrency(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var mu sync.Mutex
	telemetryCnt := make(map[string]int)
	var gotTradeReq TradeRequestPayload
	var gotZoneLock MeetZoneLockedPayload
	var gotInvSync InventorySyncedPayload

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	hub := NewHub(port, Handlers{
		OnTelemetry: func(accountID string, tp TelemetryPayload) {
			mu.Lock()
			telemetryCnt[accountID]++
			mu.Unlock()
		},
		OnTradeRequest: func(accountID string, req TradeRequestPayload) {
			mu.Lock()
			gotTradeReq = req
			mu.Unlock()
		},
		OnMeetZoneLocked: func(accountID string, z MeetZoneLockedPayload) {
			mu.Lock()
			gotZoneLock = z
			mu.Unlock()
		},
		OnInventorySynced: func(accountID string, inv InventorySyncedPayload) {
			mu.Lock()
			gotInvSync = inv
			mu.Unlock()
		},
	})
	if err := hub.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer hub.Close()

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			accID := fmt.Sprintf("acc_%d", idx)
			conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
			if err != nil {
				t.Errorf("dial failed: %v", err)
				return
			}
			defer conn.Close()

			hello := fmt.Sprintf(`{"type":"hello","account_id":"%s","username":"u%d","role":"farmer","pid":%d}`+"\n", accID, idx, 2000+idx)
			_, _ = conn.Write([]byte(hello))

			for j := 0; j < 15; j++ {
				line := fmt.Sprintf(`{"type":"telemetry","account_id":"%s","payload":{"map_id":92,"zone_id":%d,"bag_cskb":500,"fsm_state":"FARM_GRIND"}}`+"\n", accID, j)
				_, _ = conn.Write([]byte(line))
			}

			if idx == 0 {
				_, _ = conn.Write([]byte(`{"type":"trade_request","account_id":"acc_0","payload":{"kind":"deposit_cskb","char_id":12345,"char_name":"Farmer1","bag_cskb":999,"bag_maydo":10}}` + "\n"))
				_, _ = conn.Write([]byte(`{"type":"meet_zone_locked","account_id":"acc_0","payload":{"session_id":"s1","meet_map_id":5,"meet_zone_id":7,"zone_players":1,"zone_max":15}}` + "\n"))
				_, _ = conn.Write([]byte(`{"type":"inventory_synced","account_id":"acc_0","payload":{"char_id":12345,"bag_cskb":0,"box_cskb":999,"bag_maydo":12,"box_maydo":0,"ready_to_sleep":true}}` + "\n"))
			}

			time.Sleep(80 * time.Millisecond)
			_ = hub.SendTo(accID, ServerCmd{Cmd: "trade_zone_update", Data: map[string]int{"meet_map_id": 5, "meet_zone_id": 7}})
			_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
			rd := bufio.NewReader(conn)
			cmdLine, err := rd.ReadString('\n')
			if err != nil {
				t.Errorf("read cmd failed: %v", err)
				return
			}
			var got ServerCmd
			if err := json.Unmarshal([]byte(cmdLine), &got); err != nil || got.Cmd != "trade_zone_update" {
				t.Errorf("unexpected cmd: %q err=%v", cmdLine, err)
			}
		}(i)
	}
	wg.Wait()
	time.Sleep(100 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	for i := 0; i < 8; i++ {
		accID := fmt.Sprintf("acc_%d", i)
		if telemetryCnt[accID] != 15 {
			t.Fatalf("acc %s expected 15 telemetry packets, got %d", accID, telemetryCnt[accID])
		}
	}
	if gotTradeReq.Kind != "deposit_cskb" || gotTradeReq.BagCSKB != 999 {
		t.Fatalf("unexpected trade_request: %+v", gotTradeReq)
	}
	if gotZoneLock.SessionID != "s1" || gotZoneLock.MeetZoneID != 7 {
		t.Fatalf("unexpected meet_zone_locked: %+v", gotZoneLock)
	}
	if gotInvSync.BoxCSKB != 999 || !gotInvSync.ReadyToSleep {
		t.Fatalf("unexpected inventory_synced: %+v", gotInvSync)
	}
}
