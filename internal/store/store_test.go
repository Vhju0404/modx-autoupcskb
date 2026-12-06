package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"auto-up-cskb/internal/model"
)

func TestStoreVaultEncryptionAndReload(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatalf("New store failed: %v", err)
	}

	if len(st.GetServers()) < 15 {
		t.Fatalf("expected official servers seeded, got %d", len(st.GetServers()))
	}
	cfg := st.GetSettings()
	if cfg.SocketPort != model.DefaultSocketPort || cfg.WebPort != model.DefaultWebPort || cfg.MaxStack != 999 {
		t.Fatalf("unexpected default settings: %+v", cfg)
	}

	acc := model.Account{
		ID:               "acc_1",
		Username:         "farmer01",
		Password:         "SuperSecret#2026",
		Role:             model.RoleFarmer,
		Server:           "sv1",
		Enabled:          true,
		MaydoQuota:       250,
		FarmMapID:        92,
		FarmZoneID:       -1,
		ManualMaydoStock: -1,
	}
	if _, err := st.UpdateAccount(acc); err != nil {
		t.Fatalf("UpdateAccount failed: %v", err)
	}

	rawDisk, err := os.ReadFile(filepath.Join(dir, "accounts.json"))
	if err != nil {
		t.Fatalf("read accounts.json failed: %v", err)
	}
	if strings.Contains(string(rawDisk), "SuperSecret#2026") {
		t.Fatalf("plaintext password leaked to accounts.json!")
	}
	if !strings.Contains(string(rawDisk), `"password_enc"`) {
		t.Fatalf("expected password_enc in accounts.json")
	}

	// Update without password must keep existing password intact.
	accNoPass := acc
	accNoPass.Password = ""
	accNoPass.MaydoQuota = 300
	if _, err := st.UpdateAccount(accNoPass); err != nil {
		t.Fatalf("UpdateAccount keep-pass failed: %v", err)
	}

	// Reload from disk with same .vault.key.
	st2, err := New(dir)
	if err != nil {
		t.Fatalf("reload store failed: %v", err)
	}
	got, ok := st2.GetAccountByID("acc_1")
	if !ok {
		t.Fatal("account missing after reload")
	}
	if got.Password != "SuperSecret#2026" {
		t.Fatalf("expected decrypted password, got %q", got.Password)
	}
	if got.MaydoQuota != 300 {
		t.Fatalf("expected quota 300, got %d", got.MaydoQuota)
	}
}

func TestStoreInventoryPersistenceAndReset(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}

	_, err = st.UpdateAccount(model.Account{
		ID:       "st_1",
		Username: "kho01",
		Password: "pw",
		Role:     model.RoleStorage,
		Server:   "sv1",
		Enabled:  true,
	})
	if err != nil {
		t.Fatal(err)
	}

	full := true
	updated, ok, err := st.UpdateAccountInventory("st_1", InventoryUpdate{
		CharID:      778899,
		CharName:    "KhoVip01",
		BagCSKB:     999,
		BoxCSKB:     999,
		BagMaydo:    0,
		BoxMaydo:    0,
		BagFree:     5,
		BoxFree:     10,
		StorageFull: &full,
		SyncedAt:    1700000000000,
	})
	if err != nil || !ok {
		t.Fatalf("UpdateAccountInventory failed: ok=%v err=%v", ok, err)
	}
	if !updated.StorageFull || updated.BagCSKB != 999 || updated.BoxCSKB != 999 {
		t.Fatalf("unexpected updated storage: %+v", updated)
	}

	// Reload to verify sleeping storage keeps exact counts.
	st2, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := st2.GetAccountByID("st_1")
	if !got.StorageFull || got.BagCSKB != 999 || got.BoxCSKB != 999 || got.CharName != "KhoVip01" {
		t.Fatalf("inventory lost on reload: %+v", got)
	}

	// Reset stock flag + optional manual count.
	reset, ok, err := st2.ResetAccountStock("st_1", nil, true)
	if err != nil || !ok {
		t.Fatalf("ResetAccountStock failed: %v", err)
	}
	if reset.StorageFull || reset.BagCSKB != 0 || reset.BoxCSKB != 0 || reset.LastInventorySync != 0 {
		t.Fatalf("unexpected reset state: %+v", reset)
	}
}

func TestStoreHistoryAndMaydoQuotas(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}

	if err := st.SaveAccounts([]model.Account{
		{ID: "f1", Username: "u1", Role: model.RoleFarmer, Server: "sv1", Enabled: true},
		{ID: "f2", Username: "u2", Role: model.RoleFarmer, Server: "sv1", Enabled: true},
	}); err != nil {
		t.Fatal(err)
	}

	ids, err := st.ApplyMaydoQuotas(map[string]int{"f1": 180, "f2": 180})
	if err != nil || len(ids) != 2 {
		t.Fatalf("ApplyMaydoQuotas failed: ids=%v err=%v", ids, err)
	}
	f1, _ := st.GetAccountByID("f1")
	if f1.MaydoQuota != 180 {
		t.Fatalf("expected 180, got %d", f1.MaydoQuota)
	}

	_ = st.AppendTradeHistory(model.TradeHistoryRecord{ID: "h1", Server: "sv1", Kind: model.TradeKindDepositCSKB, Qty: 999, Status: "success"})
	_ = st.AppendTradeHistory(model.TradeHistoryRecord{ID: "h2", Server: "sv2", Kind: model.TradeKindRefillMayDo, Qty: 200, Status: "success"})

	sv1Hist := st.GetTradeHistory("sv1", "", 10)
	if len(sv1Hist) != 1 || sv1Hist[0].ID != "h1" {
		t.Fatalf("unexpected sv1 history: %+v", sv1Hist)
	}
	if err := st.ClearTradeHistory(); err != nil {
		t.Fatal(err)
	}
	if len(st.GetTradeHistory("", "", 10)) != 0 {
		t.Fatal("expected empty history after clear")
	}
}
