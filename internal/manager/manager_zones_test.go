package manager

import (
	"testing"

	"auto-up-cskb/internal/model"
	"auto-up-cskb/internal/store"
)

func TestPlanFarmerZoneSplit_NoDuplicatePerServerAndMap(t *testing.T) {
	cfg := model.DefaultSettings()
	cfg.FarmMapID = 92
	accs := []model.Account{
		{ID: "f1", Username: "u1", Role: model.RoleFarmer, Server: "sv1", FarmMapID: -1, FarmZoneID: -1},
		{ID: "f2", Username: "u2", Role: model.RoleFarmer, Server: "sv1", FarmMapID: -1, FarmZoneID: -1},
		{ID: "f3", Username: "u3", Role: model.RoleFarmer, Server: "sv1", FarmMapID: 97, FarmZoneID: -1},
		{ID: "f4", Username: "u4", Role: model.RoleFarmer, Server: "sv2", FarmMapID: -1, FarmZoneID: -1},
		{ID: "s1", Username: "k1", Role: model.RoleStorage, Server: "sv1", FarmMapID: -1, FarmZoneID: -1},
	}

	res := PlanFarmerZoneSplit(accs, cfg, "all", "sequential", 2)
	if res.FarmerCount != 4 {
		t.Fatalf("expected 4 farmers, got %d", res.FarmerCount)
	}
	if res.Zones["f1"] != 2 || res.Zones["f2"] != 3 {
		t.Fatalf("expected sv1 map 92 farmers to get distinct K2/K3, got f1=%d f2=%d", res.Zones["f1"], res.Zones["f2"])
	}
	if res.Zones["f3"] != 2 {
		t.Fatalf("expected sv1 map 97 farmer to start fresh at K2, got %d", res.Zones["f3"])
	}
	if res.Zones["f4"] != 2 {
		t.Fatalf("expected sv2 map 92 farmer to start fresh at K2, got %d", res.Zones["f4"])
	}

	autoRes := PlanFarmerZoneSplit(accs, cfg, "sv1", "auto_split", 2)
	if autoRes.FarmerCount != 3 {
		t.Fatalf("expected 3 sv1 farmers, got %d", autoRes.FarmerCount)
	}
	for id, z := range autoRes.Zones {
		if z != -1 {
			t.Fatalf("auto_split should reset %s to -1, got %d", id, z)
		}
	}
}

func TestAvoidFarmZonesFor_CollectsOtherFarmersZones(t *testing.T) {
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatalf("store.New failed: %v", err)
	}
	_ = st.SaveAccounts([]model.Account{
		{ID: "f1", Username: "u1", Password: "p", Role: model.RoleFarmer, Server: "sv1", FarmMapID: 92, FarmZoneID: -1, Enabled: true},
		{ID: "f2", Username: "u2", Password: "p", Role: model.RoleFarmer, Server: "sv1", FarmMapID: 92, FarmZoneID: 5, Enabled: true},
		{ID: "f3", Username: "u3", Password: "p", Role: model.RoleFarmer, Server: "sv1", FarmMapID: 92, FarmZoneID: -1, Enabled: true},
		{ID: "f4", Username: "u4", Password: "p", Role: model.RoleFarmer, Server: "sv2", FarmMapID: 92, FarmZoneID: 9, Enabled: true},
	})
	m := New(st, nil)
	defer m.Stop()

	m.mu.Lock()
	m.runtimes["f3"] = &model.AccountRuntime{AccountID: "f3", Connected: true, MapID: 92, ZoneID: 11, FSMState: "FARM_GRIND"}
	m.mu.Unlock()

	avoid := m.AvoidFarmZonesFor("f1")
	if len(avoid) != 2 || avoid[0] != 5 || avoid[1] != 11 {
		t.Fatalf("expected avoid=[5 11] for f1, got %v", avoid)
	}
}

func TestBossRadar_SharedPerServerBlacklist(t *testing.T) {
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatalf("store.New failed: %v", err)
	}
	_ = st.SaveAccounts([]model.Account{
		{ID: "f1", Username: "u1", Password: "p", Role: model.RoleFarmer, Server: "sv4", FarmMapID: 92, FarmZoneID: -1, Enabled: true},
		{ID: "f2", Username: "u2", Password: "p", Role: model.RoleFarmer, Server: "sv4", FarmMapID: 92, FarmZoneID: -1, Enabled: true},
		{ID: "f3", Username: "u3", Password: "p", Role: model.RoleFarmer, Server: "sv5", FarmMapID: 92, FarmZoneID: -1, Enabled: true},
	})
	m := New(st, nil)
	defer m.Stop()

	m.RecordBossSpotted("f1", 92, 4, "Black Goku 0")

	avoidSv4 := m.AvoidFarmZonesFor("f2")
	if len(avoidSv4) != 1 || avoidSv4[0] != 4 {
		t.Fatalf("expected sv4 peer f2 to avoid boss zone 4, got %v", avoidSv4)
	}
	avoidSv5 := m.AvoidFarmZonesFor("f3")
	if len(avoidSv5) != 0 {
		t.Fatalf("expected different server sv5 f3 unaffected, got %v", avoidSv5)
	}
}
