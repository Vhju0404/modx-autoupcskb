using System;
using System.Collections.Generic;
using Mod.Core;
using ModKit;

namespace Mod.Cskb
{
    /// <summary>
    /// Bộ xử lý chiến đấu chuẩn TeaMobi v250 (4 chế độ skill, dải đòn an toàn chống hụt, ăn Nho thể lực, mua TĐLT Santa &amp; mua Bùa Bà Hạt Mít).
    /// </summary>
    public static class CskbCombatHelper
    {
        private static readonly int[] PunchSkillIds = { 0, 2, 4 };
        private static readonly int[] MeleeSkillIds = { 17, 0, 2, 4, 9 };
        private static readonly int[] AllSkillPriority = { 17, 0, 2, 4, 1, 3, 5, 9 };

        public static List<int> ParseSkillSlots(string raw)
        {
            var res = new List<int>(4);
            if (string.IsNullOrWhiteSpace(raw)) { res.Add(1); return res; }
            string[] parts = raw.Split(new[] { ',', ';', '|', ' ', '\t' }, StringSplitOptions.RemoveEmptyEntries);
            for (int i = 0; i < parts.Length; i++)
            {
                if (int.TryParse(parts[i].Trim(), out int s) && s >= 1 && s <= 10 && !res.Contains(s))
                    res.Add(s);
            }
            if (res.Count == 0) res.Add(1);
            return res;
        }

        public static bool IsOffensiveSkill(Skill s)
            => s?.template != null && (s.template.type == 1 || s.template.type == 4);

        public static bool IsSkillReady(Char me, Skill s, long gameNow, int staleHits = 0)
        {
            if (me == null || !IsOffensiveSkill(s) || s.paintCanNotUseSkill) return false;
            if (s.template.id == 9 && GameOps.HpPercent <= 35) return false; // Kaioken HP safety guard
            long pad = staleHits >= 2 ? 35L : 5L;
            long cd = System.Math.Max(140L, s.coolDown + pad);
            if (gameNow - s.lastTimeUseThisSkill < cd) return false;
            long needMp = s.template.manaUseType == 2 ? 1L
                : (s.template.manaUseType == 1 ? (me.cMPFull * s.manaUse) / 100L : s.manaUse);
            return me.cMP >= needMp;
        }

        public static (int rx, int ry) GetSkillRange(Skill s)
        {
            if (s == null) return (54, 50);
            int rx = s.dx <= 64 ? System.Math.Clamp(System.Math.Max(s.dx, 52), 50, 58) : System.Math.Clamp(s.dx - 14, 74, 215);
            int ry = s.dy <= 64 ? System.Math.Clamp(System.Math.Max(s.dy, 48), 46, 54) : System.Math.Clamp(s.dy - 12, 48, 84);
            return (rx, ry);
        }

        /// <summary>
        /// Tính tọa độ X đứng ở tâm cụm 2 quái gần nhau cùng tầng (đánh liên hoàn 2-3 con tại chỗ không cần tele).
        /// </summary>
        public static int ComputeClusterStandX(int targetX, int targetY, int rx, int ry, IReadOnlyList<(int x, int y)> otherMobs)
        {
            if (otherMobs == null || otherMobs.Count == 0 || rx < 24) return targetX;
            int maxSpan = System.Math.Max(24, rx * 2 - 8);
            int bestDx = int.MaxValue;
            int bestOx = targetX;
            bool found = false;
            for (int i = 0; i < otherMobs.Count; i++)
            {
                int ox = otherMobs[i].x;
                int oy = otherMobs[i].y;
                if (System.Math.Abs(oy - targetY) > System.Math.Min(32, ry)) continue;
                int d = System.Math.Abs(ox - targetX);
                if (d < 12 || d > maxSpan) continue;
                if (d < bestDx)
                {
                    bestDx = d;
                    bestOx = ox;
                    found = true;
                }
            }
            if (!found) return targetX;
            int mid = (targetX + bestOx) / 2;
            int maxShift = System.Math.Min(System.Math.Max(0, rx - 6), 54);
            return System.Math.Clamp(mid, targetX - maxShift, targetX + maxShift);
        }

        public static Skill ResolveSlotSkill(Char me, int oneBasedSlot)
        {
            int idx = oneBasedSlot - 1;
            if (idx < 0) return null;
            Skill[] ks = GameScr.keySkill;
            if (ks != null && idx < ks.Length && ks[idx]?.template != null)
                return ks[idx];
            if (me?.vSkill != null && idx < me.vSkill.size() && me.vSkill.elementAt(idx) is Skill sk && sk.template != null)
                return sk;
            return null;
        }

        private static Skill FindLearnedById(Char me, int templateId)
        {
            if (me?.vSkill == null) return null;
            for (int i = 0; i < me.vSkill.size(); i++)
            {
                if (me.vSkill.elementAt(i) is Skill s && s.template != null && s.template.id == templateId)
                    return s;
            }
            return null;
        }

        /// <summary>
        /// Chọn đúng skill theo chế độ cài đặt (`punch_only`, `melee_only`, `all`, `slots`).
        /// Trả về `null` nếu skill thuộc chế độ đang hồi chiêu (không tự ý bắn skill ngoài chế độ).
        /// `rangeSkill` luôn là skill đại diện của chế độ để căn tầm đánh chuẩn.
        /// </summary>
        public static Skill ChooseAttackSkill(Char me, CskbRuntimeConfig cfg, long gameNow, int staleHits, out Skill rangeSkill, int currentSelectedId = -1, bool allowSwitch = true)
        {
            rangeSkill = null;
            if (me?.vSkill == null) { rangeSkill = me?.myskill; return null; }
            string mode = (cfg?.AttackSkillMode ?? "melee_only").Trim().ToLowerInvariant();

            if (mode == "slots")
            {
                // Ưu tiên danh sách Skill Template ID người dùng tích chọn trực tiếp theo tên
                if (cfg?.AttackSkillIds != null && cfg.AttackSkillIds.Count > 0)
                {
                    bool anyMatched = false;
                    Skill bestReady = null;
                    Skill currentReady = null;
                    for (int i = 0; i < cfg.AttackSkillIds.Count; i++)
                    {
                        Skill s = FindLearnedById(me, cfg.AttackSkillIds[i]);
                        if (!IsOffensiveSkill(s)) continue;
                        anyMatched = true;
                        if (rangeSkill == null || s.coolDown < rangeSkill.coolDown) rangeSkill = s;
                        if (IsSkillReady(me, s, gameNow, staleHits))
                        {
                            if (s.template.id == currentSelectedId) currentReady = s;
                            // Xoay vòng LRU theo nhịp thực tế để xả đều toàn bộ combo người chơi đã tích
                            if (bestReady == null || s.lastTimeUseThisSkill < bestReady.lastTimeUseThisSkill)
                                bestReady = s;
                        }
                    }
                    if (anyMatched)
                    {
                        // Chống spam gói selectSkill (cmd 34): nếu chưa tới nhịp đổi chiêu (750ms) và chiêu đang cầm vẫn sẵn sàng -> giữ nguyên chiêu đang cầm
                        Skill picked = (!allowSwitch && currentReady != null) ? currentReady : bestReady;
                        if (picked != null) rangeSkill = picked;
                        return picked;
                    }
                }
                List<int> slots = ParseSkillSlots(cfg?.AttackSkillSlots);
                bool anyMatchedOffensive = false;
                for (int i = 0; i < slots.Count; i++)
                {
                    Skill s = ResolveSlotSkill(me, slots[i]);
                    if (!IsOffensiveSkill(s)) continue;
                    anyMatchedOffensive = true;
                    if (rangeSkill == null) rangeSkill = s;
                    if (IsSkillReady(me, s, gameNow, staleHits)) return s;
                }
                if (anyMatchedOffensive) return null;
                mode = "punch_only";
            }

            int[] prio = mode == "melee_only" ? MeleeSkillIds : (mode == "all" ? AllSkillPriority : PunchSkillIds);
            for (int p = 0; p < prio.Length; p++)
            {
                Skill s = FindLearnedById(me, prio[p]);
                if (!IsOffensiveSkill(s)) continue;
                if (rangeSkill == null) rangeSkill = s;
                if (IsSkillReady(me, s, gameNow, staleHits)) return s;
            }

            if (mode == "all")
            {
                for (int i = 0; i < me.vSkill.size(); i++)
                {
                    if (me.vSkill.elementAt(i) is Skill s && IsOffensiveSkill(s))
                    {
                        if (rangeSkill == null) rangeSkill = s;
                        if (IsSkillReady(me, s, gameNow, staleHits)) return s;
                    }
                }
            }
            return null;
        }

        /// <summary>Hàm thuần dùng cho Unit Test kiểm chứng đủ 4 chế độ skill + chọn trực tiếp theo ID.</summary>
        public static int ChooseSkillPure(string mode, string slotsRaw, IReadOnlyList<(int tplId, int type, bool ready)> hotbar, IReadOnlyList<int> customIds = null)
        {
            string m = (mode ?? "melee_only").Trim().ToLowerInvariant();
            if (m == "slots")
            {
                if (customIds != null && customIds.Count > 0)
                {
                    bool anyId = false;
                    for (int c = 0; c < customIds.Count; c++)
                    {
                        int want = customIds[c];
                        for (int i = 0; i < hotbar.Count; i++)
                        {
                            var e = hotbar[i];
                            if (e.tplId == want && (e.type == 1 || e.type == 4))
                            {
                                anyId = true;
                                if (e.ready) return e.tplId;
                            }
                        }
                    }
                    if (anyId) return -1;
                }
                List<int> slots = ParseSkillSlots(slotsRaw);
                bool anyOff = false;
                for (int i = 0; i < slots.Count; i++)
                {
                    int idx = slots[i] - 1;
                    if (idx < 0 || idx >= hotbar.Count) continue;
                    var e = hotbar[idx];
                    if (e.type != 1 && e.type != 4) continue;
                    anyOff = true;
                    if (e.ready) return e.tplId;
                }
                if (anyOff) return -1;
                m = "punch_only";
            }
            int[] prio = m == "melee_only" ? MeleeSkillIds : (m == "all" ? AllSkillPriority : PunchSkillIds);
            for (int p = 0; p < prio.Length; p++)
            {
                for (int i = 0; i < hotbar.Count; i++)
                {
                    var e = hotbar[i];
                    if (e.tplId == prio[p] && (e.type == 1 || e.type == 4) && e.ready) return e.tplId;
                }
            }
            if (m == "all")
            {
                for (int i = 0; i < hotbar.Count; i++)
                    if ((hotbar[i].type == 1 || hotbar[i].type == 4) && hotbar[i].ready) return hotbar[i].tplId;
            }
            return -1;
        }

        public static int PickGrapeSlot(Item[] bag, int staminaPct, string pref)
        {
            if (bag == null) return -1;
            int[] ids = new int[bag.Length];
            for (int i = 0; i < bag.Length; i++) ids[i] = bag[i]?.template?.id ?? -1;
            return PickGrapeSlotPure(ids, staminaPct, pref);
        }

        public static int PickGrapeSlotPure(IReadOnlyList<int> bagTplIds, int staminaPct, string pref)
        {
            if (bagTplIds == null) return -1;
            int greenIdx = -1, purpleIdx = -1;
            for (int i = 0; i < bagTplIds.Count; i++)
            {
                int id = bagTplIds[i];
                if (id == CskbRuntimeConfig.ItemNhoXanh && greenIdx < 0) greenIdx = i;
                else if (id == CskbRuntimeConfig.ItemNhoTim && purpleIdx < 0) purpleIdx = i;
            }
            string p = (pref ?? "auto").Trim().ToLowerInvariant();
            if (p == "green") return greenIdx >= 0 ? greenIdx : purpleIdx;
            if (p == "purple") return purpleIdx >= 0 ? purpleIdx : greenIdx;
            return staminaPct <= 15
                ? (purpleIdx >= 0 ? purpleIdx : greenIdx)
                : (greenIdx >= 0 ? greenIdx : purpleIdx);
        }

        public static sbyte ResolveBuyTypePure(bool isBuySpec, int buySpec, int buyGold, int buyCoin)
        {
            if (isBuySpec || buySpec > 0) return 3;
            if (buyGold > 0) return 1;
            if (buyCoin > 0) return 0;
            return 1;
        }

        public static sbyte GetShopBuyType(Item it)
            => it == null ? (sbyte)1 : ResolveBuyTypePure(it.isBuySpec, it.buySpec, it.buyGold, it.buyCoin);

        public static int ComputeRemainMinutesPure(IReadOnlyList<(int optId, int param)> opts)
        {
            if (opts == null) return 0;
            int mins = 0;
            for (int i = 0; i < opts.Count; i++)
            {
                int id = opts[i].optId;
                int p = opts[i].param;
                if (p <= 0) continue;
                if (id == CskbRuntimeConfig.OptRemainDay) mins += p * 1440;
                else if (id == CskbRuntimeConfig.OptRemainHour) mins += p * 60;
                else if (id == CskbRuntimeConfig.OptRemainMin) mins += p;
            }
            return mins;
        }

        public static int GetItemRemainMinutes(Item it)
        {
            if (it?.itemOption == null) return 0;
            int mins = 0;
            for (int i = 0; i < it.itemOption.Length; i++)
            {
                ItemOption o = it.itemOption[i];
                if (o?.optionTemplate == null || o.param <= 0) continue;
                int id = o.optionTemplate.id;
                if (id == CskbRuntimeConfig.OptRemainDay) mins += o.param * 1440;
                else if (id == CskbRuntimeConfig.OptRemainHour) mins += o.param * 60;
                else if (id == CskbRuntimeConfig.OptRemainMin) mins += o.param;
            }
            return mins;
        }

        public static Item FindItemInShop(Char me, int templateId)
        {
            Item[][] tabs = me?.arrItemShop;
            if (tabs == null) return null;
            for (int t = 0; t < tabs.Length; t++)
            {
                Item[] arr = tabs[t];
                if (arr == null) continue;
                for (int i = 0; i < arr.Length; i++)
                    if (arr[i]?.template != null && arr[i].template.id == templateId)
                        return arr[i];
            }
            return null;
        }

        public static bool ShopHasAnyCharm(Char me, List<int> wantedIds)
        {
            Item[][] tabs = me?.arrItemShop;
            if (tabs == null) return false;
            for (int t = 0; t < tabs.Length; t++)
            {
                Item[] arr = tabs[t];
                if (arr == null) continue;
                for (int i = 0; i < arr.Length; i++)
                {
                    Item it = arr[i];
                    if (it?.template == null) continue;
                    if (it.template.type == 13 || (wantedIds != null && wantedIds.Contains(it.template.id)))
                        return true;
                }
            }
            return false;
        }

        public static bool SelectCharmDurationMenu(string duration)
        {
            Menu menu = GameCanvas.menu;
            if (menu == null || !menu.showMenu || menu.menuItems == null) return false;
            string dur = (duration ?? "1h").Trim().ToLowerInvariant();
            for (int i = 0; i < menu.menuItems.size(); i++)
            {
                Command cmd = menu.menuItems.elementAt(i) as Command;
                string cap = ModConfig.Fold(GameOps.GetCommandText(cmd));
                bool hit = dur == "8h" ? cap.Contains("8gio", StringComparison.Ordinal)
                    : dur == "1m" ? (cap.Contains("1thang", StringComparison.Ordinal) || cap.Contains("thang", StringComparison.Ordinal))
                    : (cap.Contains("1gio", StringComparison.Ordinal) && !cap.Contains("8gio", StringComparison.Ordinal));
                if (hit) return GameOps.SelectMenuIndex(i);
            }
            return false;
        }

        public static bool CanAffordShopItem(Char me, Item it)
        {
            if (me == null || it == null) return false;
            if (it.buyGold > 0 && (me.luong + me.luongKhoa) < it.buyGold) return false;
            if (it.buyCoin > 0 && me.xu < it.buyCoin) return false;
            return true;
        }

        public static void DismissServerAlertPopup()
        {
            if (ChatPopup.serverChatPopUp == null) return;
            ChatPopup.scr = null;
            Char.chatPopup = null;
            ChatPopup.serverChatPopUp = null;
            if (GameScr.info1 != null) GameScr.info1.isUpdate = true;
            Char.isLockKey = false;
        }

        public static int CountOtherPlayers(Char me)
        {
            if (me == null || GameScr.vCharInMap == null) return 0;
            int cnt = 0;
            for (int i = 0; i < GameScr.vCharInMap.size(); i++)
                if (GameScr.vCharInMap.elementAt(i) is Char c && c != me && c.charID > 0 && !c.isDie) cnt++;
            return cnt;
        }

        public static int CountItem(Item[] arr, int tplId)
        {
            if (arr == null) return 0;
            int sum = 0;
            for (int i = 0; i < arr.Length; i++)
                if (arr[i]?.template != null && arr[i].template.id == tplId) sum += System.Math.Max(1, arr[i].quantity);
            return sum;
        }

        public static int CountFreeSlots(Item[] arr)
        {
            if (arr == null) return 0;
            int f = 0;
            for (int i = 0; i < arr.Length; i++) if (arr[i] == null) f++;
            return f;
        }

        public static int FindFirstSlot(Item[] arr, int tplId)
        {
            if (arr == null) return -1;
            for (int i = 0; i < arr.Length; i++)
                if (arr[i]?.template != null && arr[i].template.id == tplId) return i;
            return -1;
        }

        public static void FindItemSlots(Item[] arr, int tplId, List<int> outSlots)
        {
            outSlots.Clear();
            if (arr == null) return;
            for (int i = 0; i < arr.Length; i++)
                if (arr[i]?.template != null && arr[i].template.id == tplId) outSlots.Add(i);
        }

        public static bool HasBuffIcon(short iconId)
        {
            MyVector v = Char.vItemTime;
            if (v == null) return false;
            for (int i = 0; i < v.size(); i++)
                if (v.elementAt(i) is ItemTime it && it.idIcon == iconId && it.second > 0) return true;
            return false;
        }

        public static int FindTdltSlot(Item[] bag)
        {
            if (bag == null) return -1;
            for (int i = 0; i < bag.Length; i++)
            {
                int id = bag[i]?.template?.id ?? -1;
                if (id == CskbRuntimeConfig.ItemTdlt || id == CskbRuntimeConfig.ItemTdltAlt1 || id == CskbRuntimeConfig.ItemTdltAlt2) return i;
            }
            return -1;
        }

        /// <summary>
        /// Hút tức thì mọi CSKB (380) &amp; Vàng (188..190) đã nằm trong tầm 70px mà KHÔNG chặn đánh quái kế tiếp;
        /// chỉ trả `true` nếu có CSKB nằm xa (&gt;70px) cần bước/blink tới lấy (và nhặt ngay cùng tick khi tới nơi).
        /// </summary>
        public static bool TryPickLootNonBlocking(
            Char me,
            long now,
            Dictionary<int, long> itemPickAt,
            Dictionary<int, int> itemPickTries,
            Func<int, int, bool, long, bool, bool> stepMove)
        {
            if (GameScr.vItemMap == null) return false;
            ItemMap farCskb = null;
            int farCskbD = int.MaxValue;
            int pickedNow = 0;

            for (int i = 0; i < GameScr.vItemMap.size(); i++)
            {
                if (GameScr.vItemMap.elementAt(i) is not ItemMap it || it.template == null) continue;
                if (it.playerId != -1 && it.playerId != me.charID) continue;
                if (itemPickTries.TryGetValue(it.itemMapID, out int tries) && tries >= 6
                    && itemPickAt.TryGetValue(it.itemMapID, out long tLast) && now - tLast < 5000L)
                    continue;

                int id = it.template.id;
                bool isCskb = id == CskbRuntimeConfig.ItemCskb;
                bool isGold = id == 188 || id == 189 || id == 190;
                if (!isCskb && !isGold) continue;

                int dx = System.Math.Abs(me.cx - it.xEnd);
                int dy = System.Math.Abs(me.cy - it.yEnd);
                if (dx <= 70 && dy <= 70)
                {
                    if (pickedNow < 4 && (!itemPickAt.TryGetValue(it.itemMapID, out long pAt) || now - pAt >= 150L))
                    {
                        if (me.cx != me.cxSend || me.cy != me.cySend) Service.gI().charMove();
                        itemPickAt[it.itemMapID] = now;
                        itemPickTries[it.itemMapID] = (itemPickTries.TryGetValue(it.itemMapID, out int pt) ? pt : 0) + 1;
                        Service.gI().pickItem(it.itemMapID);
                        pickedNow++;
                    }
                }
                else if (isCskb)
                {
                    int d = dx + dy;
                    if (d < farCskbD) { farCskbD = d; farCskb = it; }
                }
            }

            if (farCskb == null) return false;
            int fx = farCskb.xEnd;
            int fy = farCskb.yEnd;
            stepMove(fx, fy, true, now, true);
            if (System.Math.Abs(me.cx - fx) <= 70 && System.Math.Abs(me.cy - fy) <= 70)
            {
                if (!itemPickAt.TryGetValue(farCskb.itemMapID, out long pAt) || now - pAt >= 150L)
                {
                    if (me.cx != me.cxSend || me.cy != me.cySend) Service.gI().charMove();
                    itemPickAt[farCskb.itemMapID] = now;
                    itemPickTries[farCskb.itemMapID] = (itemPickTries.TryGetValue(farCskb.itemMapID, out int pt) ? pt : 0) + 1;
                    Service.gI().pickItem(farCskb.itemMapID);
                }
                return false;
            }
            return true;
        }
    }
}
