package tradehub

import (
	"sort"
	"strings"

	"auto-up-cskb/internal/model"
)

const (
	DefaultMaxStack   = 999
	DefaultMayDoQuota = 200
)

// CskbPlan kết quả tính sức chứa nhận CSKB (380) chính xác, cam kết không vượt max_stack.
type CskbPlan struct {
	ReceiverCanTake int
	TradeQty        int
	StorageFull     bool
	NeedPrepHome    bool
	NeedPostStore   bool
	PreAction       string // "none" | "store_cskb"
}

// IsStorageFull trả về true khi Acc Chứa đã đầy cứng 2 x maxStack (cả Rương lẫn Hành trang).
func IsStorageFull(boxCskb, bagCskb, maxStack int) bool {
	if maxStack <= 0 {
		maxStack = DefaultMaxStack
	}
	return boxCskb >= maxStack && bagCskb >= maxStack
}

// StorageRemainingCapacity trả về tổng số CSKB Acc Chứa còn nhận được (Rương + Hành trang).
func StorageRemainingCapacity(boxCskb, bagCskb, maxStack int) int {
	if maxStack <= 0 {
		maxStack = DefaultMaxStack
	}
	if boxCskb < 0 {
		boxCskb = 0
	}
	if bagCskb < 0 {
		bagCskb = 0
	}
	capBox := maxStack - boxCskb
	if capBox < 0 {
		capBox = 0
	}
	capBag := maxStack - bagCskb
	if capBag < 0 {
		capBag = 0
	}
	return capBox + capBag
}

// CalcCskbTradeQty tính chính xác số CSKB có thể giao trong phiên hiện tại mà không vượt maxStack.
func CalcCskbTradeQty(farmerBagCskb, storageBagCskb, storageBoxCskb, storageBagFreeSlots, maxStack int) CskbPlan {
	if maxStack <= 0 {
		maxStack = DefaultMaxStack
	}
	if farmerBagCskb < 0 {
		farmerBagCskb = 0
	}
	if storageBagCskb < 0 {
		storageBagCskb = 0
	}
	if storageBoxCskb < 0 {
		storageBoxCskb = 0
	}

	full := IsStorageFull(storageBoxCskb, storageBagCskb, maxStack)
	needPrepHome := storageBagCskb > 0 && storageBoxCskb < maxStack
	preAction := "none"
	if needPrepHome {
		preAction = "store_cskb"
	}

	var receiverCanTake int
	switch {
	case storageBagCskb >= maxStack:
		receiverCanTake = 0
	case storageBagCskb == 0 && storageBagFreeSlots <= 0:
		receiverCanTake = 0
	default:
		receiverCanTake = maxStack - storageBagCskb
		if receiverCanTake < 0 {
			receiverCanTake = 0
		}
	}

	tradeQty := farmerBagCskb
	if tradeQty > receiverCanTake {
		tradeQty = receiverCanTake
	}
	if tradeQty < 0 {
		tradeQty = 0
	}

	needPostStore := storageBoxCskb < maxStack && (storageBagCskb+tradeQty) > 0

	return CskbPlan{
		ReceiverCanTake: receiverCanTake,
		TradeQty:        tradeQty,
		StorageFull:     full,
		NeedPrepHome:    needPrepHome,
		NeedPostStore:   needPostStore,
		PreAction:       preAction,
	}
}

// EffectiveCskbCapacityAfterPrep ước lượng sức chứa 1 lần giao sau khi Acc Chứa hoàn thành PREP_HOME (cất túi vào rương).
func EffectiveCskbCapacityAfterPrep(storageBagCskb, storageBoxCskb, storageBagFreeSlots, maxStack int) int {
	if maxStack <= 0 {
		maxStack = DefaultMaxStack
	}
	if storageBagCskb < 0 {
		storageBagCskb = 0
	}
	if storageBoxCskb < 0 {
		storageBoxCskb = 0
	}
	if IsStorageFull(storageBoxCskb, storageBagCskb, maxStack) {
		return 0
	}
	projBag := storageBagCskb
	projBox := storageBoxCskb
	projFree := storageBagFreeSlots
	if projBag > 0 && projBox < maxStack {
		move := maxStack - projBox
		if move > projBag {
			move = projBag
		}
		projBox += move
		projBag -= move
		if projBag == 0 && projFree <= 0 {
			projFree = 1
		}
	}
	return CalcCskbTradeQty(maxStack, projBag, projBox, projFree, maxStack).ReceiverCanTake
}

// EffectiveMayDoQuota trả về định mức Máy Dò của 1 Acc Up (dùng mặc định nếu <= 0, kẹp trong [1, maxStack]).
func EffectiveMayDoQuota(accQuota, defaultQuota, maxStack int) int {
	if maxStack <= 0 {
		maxStack = DefaultMaxStack
	}
	q := accQuota
	if q <= 0 {
		q = defaultQuota
	}
	if q <= 0 {
		q = DefaultMayDoQuota
	}
	if q > maxStack {
		q = maxStack
	}
	return q
}

// CalcMayDoTradeQty tính chính xác số Máy Dò (379) bơm sang Acc Up:
// min(quota, supplierAvail, max(0, maxStack - farmerBagMayDo)).
func CalcMayDoTradeQty(quota, supplierAvail, farmerBagMayDo, maxStack int) int {
	if maxStack <= 0 {
		maxStack = DefaultMaxStack
	}
	if quota <= 0 || supplierAvail <= 0 {
		return 0
	}
	if farmerBagMayDo < 0 {
		farmerBagMayDo = 0
	}
	farmerCanTake := maxStack - farmerBagMayDo
	if farmerCanTake <= 0 {
		return 0
	}
	qty := quota
	if supplierAvail < qty {
		qty = supplierAvail
	}
	if farmerCanTake < qty {
		qty = farmerCanTake
	}
	if qty < 0 {
		return 0
	}
	return qty
}

// SupplierAvailableMayDo trả tồn Máy Dò khả dụng của 1 Acc Bơm.
// Nếu đã đồng bộ thật (LastInventorySync > 0) dùng bag + box; nếu chưa đồng bộ dùng manual_maydo_stock.
// Trả (-1, false) nếu chưa sync và user chưa nhập tồn dự kiến (sẽ đánh thức để kiểm thật).
func SupplierAvailableMayDo(acc model.Account) (int, bool) {
	if acc.LastInventorySync > 0 {
		total := acc.BagMaydo + acc.BoxMaydo
		if total < 0 {
			total = 0
		}
		return total, true
	}
	if acc.ManualMaydoStock >= 0 {
		return acc.ManualMaydoStock, false
	}
	return -1, false
}

// DistributeMayDoResult kết quả chia đều Máy Dò cho các Acc Up cùng Server.
type DistributeMayDoResult struct {
	Server         string                  `json:"server"`
	TotalMaydo     int                     `json:"total_maydo"`
	TotalStock     int                     `json:"total_stock"`
	FarmerCount    int                     `json:"farmer_count"`
	QuotaPerFarmer int                     `json:"quota_per_farmer"`
	PerFarmerQty   int                     `json:"per_farmer_qty"`
	Remainder      int                     `json:"remainder"`
	UpdatedIDs     []string                `json:"updated_ids"`
	Quotas         map[string]int          `json:"quotas"`
	PerServer      []DistributeMayDoResult `json:"per_server,omitempty"`
}

// DistributeMayDoEvenly chia đều tổng Máy Dò của 1 Server (từ tổng ghi đè hoặc tự cộng Acc Bơm cùng server)
// cho các Acc Up thuộc server đó, kẹp trần [1, maxStack].
func DistributeMayDoEvenly(server string, totalOverride int, accounts []model.Account, filterFarmerIDs []string, maxStack int) DistributeMayDoResult {
	if maxStack <= 0 {
		maxStack = DefaultMaxStack
	}
	server = strings.TrimSpace(server)
	if server == "" || strings.EqualFold(server, "all") {
		return distributeMayDoAllServers(totalOverride, accounts, filterFarmerIDs, maxStack)
	}

	filterSet := make(map[string]bool, len(filterFarmerIDs))
	for _, id := range filterFarmerIDs {
		if strings.TrimSpace(id) != "" {
			filterSet[id] = true
		}
	}

	farmers := make([]model.Account, 0)
	supplierTotal := 0
	for _, acc := range accounts {
		if !strings.EqualFold(acc.Server, server) {
			continue
		}
		switch acc.Role {
		case model.RoleFarmer:
			if len(filterSet) > 0 && !filterSet[acc.ID] {
				continue
			}
			farmers = append(farmers, acc)
		case model.RoleSupplier:
			if acc.SupplierEmpty {
				continue
			}
			if avail, synced := SupplierAvailableMayDo(acc); synced && avail > 0 {
				supplierTotal += avail
			} else if !synced && avail > 0 {
				supplierTotal += avail
			}
		}
	}

	totalStock := supplierTotal
	if totalOverride > 0 {
		totalStock = totalOverride
	}

	res := DistributeMayDoResult{
		Server:      server,
		TotalMaydo:  totalStock,
		TotalStock:  totalStock,
		FarmerCount: len(farmers),
		UpdatedIDs:  make([]string, 0, len(farmers)),
		Quotas:      make(map[string]int, len(farmers)),
	}
	if len(farmers) == 0 || totalStock <= 0 {
		res.Remainder = totalStock
		return res
	}

	per := totalStock / len(farmers)
	if per < 1 {
		per = 1
	}
	if per > maxStack {
		per = maxStack
	}
	rem := totalStock - per*len(farmers)
	if rem < 0 {
		rem = 0
	}

	res.QuotaPerFarmer = per
	res.PerFarmerQty = per
	res.Remainder = rem
	for _, f := range farmers {
		res.Quotas[f.ID] = per
		res.UpdatedIDs = append(res.UpdatedIDs, f.ID)
	}
	return res
}

func distributeMayDoAllServers(totalOverride int, accounts []model.Account, filterFarmerIDs []string, maxStack int) DistributeMayDoResult {
	serverSet := make(map[string]bool)
	for _, acc := range accounts {
		if acc.Role == model.RoleFarmer && strings.TrimSpace(acc.Server) != "" {
			serverSet[acc.Server] = true
		}
	}
	servers := make([]string, 0, len(serverSet))
	for sv := range serverSet {
		servers = append(servers, sv)
	}
	sort.Strings(servers)

	agg := DistributeMayDoResult{
		Server:     "all",
		UpdatedIDs: []string{},
		Quotas:     make(map[string]int),
		PerServer:  make([]DistributeMayDoResult, 0, len(servers)),
	}
	for _, sv := range servers {
		sub := DistributeMayDoEvenly(sv, totalOverride, accounts, filterFarmerIDs, maxStack)
		agg.PerServer = append(agg.PerServer, sub)
		agg.TotalMaydo += sub.TotalMaydo
		agg.TotalStock += sub.TotalStock
		agg.FarmerCount += sub.FarmerCount
		agg.Remainder += sub.Remainder
		agg.UpdatedIDs = append(agg.UpdatedIDs, sub.UpdatedIDs...)
		for id, q := range sub.Quotas {
			agg.Quotas[id] = q
		}
	}
	if agg.FarmerCount > 0 && agg.TotalStock > 0 {
		avg := agg.TotalStock / agg.FarmerCount
		if avg < 1 {
			avg = 1
		}
		if avg > maxStack {
			avg = maxStack
		}
		agg.QuotaPerFarmer = avg
		agg.PerFarmerQty = avg
	}
	return agg
}
