using System;
using System.Collections.Generic;
using System.IO;
using System.Text.Json;

namespace Mod.Cskb
{
    public sealed class CskbRuntimeConfig
    {
        public const int ItemMayDo = 379;
        public const short IconMayDoBuff = 2758;
        public const int ItemCskb = 380;
        public const int ItemTdlt = 521;
        public const int ItemTdltAlt1 = 1523;
        public const int ItemTdltAlt2 = 1524;
        public const short IconTdltBuff = 4387;
        public const int ItemNhoTim = 211;
        public const int ItemNhoXanh = 212;
        public const int OptRemainDay = 63;
        public const int OptRemainHour = 64;
        public const int OptRemainMin = 65;
        public const int MapDaoKame = 5;
        public const int MapSieuThi = 84;
        public const short NpcBaHatMit = 21;
        public const short NpcSanta = 39;

        public static readonly int[] FutureMaps = { 92, 93, 94, 96, 97, 98, 99, 100, 102, 103 };

        public bool Enabled = true;
        public bool Paused;
        public string Role = "farmer"; // farmer | storage | supplier
        public int MaydoQuota;
        public int AccountFarmMapId = -1;
        public int AccountFarmZoneId = -1;
        public int FarmMapId = 92;
        public int FarmZoneId = -1;
        public string FarmZoneMode = "auto_split";
        public bool LockZone;
        public bool ChangeZoneNoMob;
        public bool SkipSuperMob = true;
        public bool AutoGoback = true;
        public int MaydoIntervalMin = 35;
        public bool UseTdltIfHave = true;
        public bool AutoBuyTdlt;
        public int TdltItemId = ItemTdlt;
        public int TdltBuyQty = 1;
        public int EatBeanHpPct = 25;
        public int EatBeanMpPct = 20;
        public bool AutoEatGrape = true;
        public int EatGrapeStaminaPct = 20;
        public string GrapePreference = "auto"; // auto | green | purple
        public bool AutoBuyCharm;
        public string CharmDuration = "1h"; // 1h | 8h | 1m
        public List<int> CharmItemIds = new List<int> { 213, 214, 219 };
        public string AttackSkillMode = "melee_only"; // punch_only | melee_only | all | slots
        public string AttackSkillSlots = "1";
        public List<int> AttackSkillIds = new List<int> { 0, 2, 4, 17 };
        public bool DodgeBossPk = true;
        public bool PauseWhenNoMaydo = true;
        public bool AutoAskClanBean;
        public double GameSpeed = 1.0;
        public int CharSpeed = 9;
        public int MaxStack = 999;
        public int CskbDepositTrigger = 999;
        public bool DepositCleanRemainder;
        public int MaydoRefillTrigger = 1;
        public int MaydoDefaultQuota = 200;
        public int MeetMapId = MapDaoKame;
        public int MeetZoneId = -1;
        public int TradeTimeoutSec = 100;
        public string AntiAfkMode = "nudge";
        public string EcoModeName = "maponly";
        public int WindowWidth = 380;
        public int WindowHeight = 240;
        public int FpsLimit = 20;
        public bool BlackScreen;
        public int CheckLagSec = 45;
        public readonly HashSet<int> AvoidFarmZones = new HashSet<int>();

        public static bool IsFutureMap(int mapId)
        {
            for (int i = 0; i < FutureMaps.Length; i++)
                if (FutureMaps[i] == mapId) return true;
            return false;
        }

        public int EffectiveFarmMapId() => AccountFarmMapId >= 0 ? AccountFarmMapId : (FarmMapId >= 0 ? FarmMapId : 92);
        public int EffectiveFarmZoneId() => AccountFarmZoneId >= 0 ? AccountFarmZoneId : FarmZoneId;

        public static CskbRuntimeConfig FromFile(string path)
        {
            var c = new CskbRuntimeConfig();
            if (string.IsNullOrEmpty(path) || !File.Exists(path)) return c;
            try
            {
                using var doc = JsonDocument.Parse(File.ReadAllText(path));
                c.ApplyJson(doc.RootElement);
            }
            catch { }
            return c;
        }

        public void ApplyJson(JsonElement root)
        {
            if (root.ValueKind != JsonValueKind.Object) return;
            bool hasNested = root.TryGetProperty("settings", out var nested) && nested.ValueKind == JsonValueKind.Object;
            JsonElement s = hasNested ? nested : root;

            string role = Str(root, "role", Role).Trim().ToLowerInvariant();
            if (role == "farmer" || role == "storage" || role == "supplier") Role = role;

            MaydoQuota = Int(root, "maydo_quota", MaydoQuota);
            if (hasNested)
            {
                AccountFarmMapId = Int(root, "farm_map_id", -1);
                AccountFarmZoneId = Int(root, "farm_zone_id", -1);
            }
            FarmMapId = Int(s, "farm_map_id", FarmMapId);
            FarmZoneId = Int(s, "farm_zone_id", FarmZoneId);
            string zm = Str(s, "farm_zone_mode", FarmZoneMode);
            FarmZoneMode = string.Equals(zm, "fixed", StringComparison.OrdinalIgnoreCase) ? "fixed" : "auto_split";
            LockZone = Bool(s, "lock_zone", LockZone);
            ChangeZoneNoMob = Bool(s, "change_zone_no_mob", ChangeZoneNoMob);
            SkipSuperMob = Bool(s, "skip_super_mob", SkipSuperMob);
            AutoGoback = Bool(s, "auto_goback", AutoGoback);
            MaydoIntervalMin = System.Math.Max(5, Int(s, "maydo_interval_min", MaydoIntervalMin));
            UseTdltIfHave = Bool(s, "use_tdlt_if_have", UseTdltIfHave);
            AutoBuyTdlt = Bool(s, "auto_buy_tdlt", AutoBuyTdlt);
            int tid = Int(s, "tdlt_item_id", TdltItemId);
            TdltItemId = (tid == ItemTdlt || tid == ItemTdltAlt1 || tid == ItemTdltAlt2) ? tid : ItemTdlt;
            TdltBuyQty = System.Math.Clamp(Int(s, "tdlt_buy_qty", TdltBuyQty), 1, 50);
            EatBeanHpPct = System.Math.Clamp(Int(s, "eat_bean_hp_pct", EatBeanHpPct), 0, 95);
            EatBeanMpPct = System.Math.Clamp(Int(s, "eat_bean_mp_pct", EatBeanMpPct), 0, 95);
            AutoEatGrape = Bool(s, "auto_eat_grape", AutoEatGrape);
            EatGrapeStaminaPct = System.Math.Clamp(Int(s, "eat_grape_stamina_pct", EatGrapeStaminaPct), 1, 95);
            string gp = Str(s, "grape_preference", GrapePreference).Trim().ToLowerInvariant();
            GrapePreference = (gp == "green" || gp == "purple") ? gp : "auto";
            AutoBuyCharm = Bool(s, "auto_buy_charm", AutoBuyCharm);
            string cd = Str(s, "charm_duration", CharmDuration).Trim().ToLowerInvariant();
            CharmDuration = (cd == "8h" || cd == "1m") ? cd : "1h";
            if (s.ValueKind == JsonValueKind.Object && s.TryGetProperty("charm_item_ids", out var cids) && cids.ValueKind == JsonValueKind.Array)
            {
                CharmItemIds.Clear();
                foreach (var it in cids.EnumerateArray())
                    if (it.TryGetInt32(out int cid) && cid > 0 && !CharmItemIds.Contains(cid)) CharmItemIds.Add(cid);
            }
            string sm = Str(s, "attack_skill_mode", AttackSkillMode).Trim().ToLowerInvariant();
            AttackSkillMode = (sm == "punch_only" || sm == "melee_only" || sm == "all" || sm == "slots") ? sm : "melee_only";
            AttackSkillSlots = Str(s, "attack_skill_slots", AttackSkillSlots).Trim();
            if (string.IsNullOrEmpty(AttackSkillSlots)) AttackSkillSlots = "1";
            if (s.ValueKind == JsonValueKind.Object && s.TryGetProperty("attack_skill_ids", out var sids) && sids.ValueKind == JsonValueKind.Array)
            {
                AttackSkillIds.Clear();
                foreach (var it in sids.EnumerateArray())
                    if (it.TryGetInt32(out int sid) && sid >= 0 && !AttackSkillIds.Contains(sid)) AttackSkillIds.Add(sid);
            }
            DodgeBossPk = Bool(s, "dodge_boss_pk", DodgeBossPk);
            PauseWhenNoMaydo = Bool(s, "pause_when_no_maydo", PauseWhenNoMaydo);
            AutoAskClanBean = Bool(s, "auto_ask_clan_bean", AutoAskClanBean);
            GameSpeed = System.Math.Clamp(Dbl(s, "game_speed", GameSpeed), 1.0, 2.0);
            CharSpeed = System.Math.Clamp(Int(s, "char_speed", CharSpeed), 4, 15);
            MaxStack = System.Math.Max(1, Int(s, "max_stack", MaxStack));
            CskbDepositTrigger = System.Math.Max(1, Int(s, "cskb_deposit_trigger", CskbDepositTrigger));
            DepositCleanRemainder = Bool(s, "deposit_clean_remainder", DepositCleanRemainder);
            MaydoRefillTrigger = System.Math.Max(0, Int(s, "maydo_refill_trigger", MaydoRefillTrigger));
            MaydoDefaultQuota = System.Math.Max(1, Int(s, "maydo_default_quota", MaydoDefaultQuota));
            int mm = Int(s, "meet_map_id", MeetMapId);
            MeetMapId = (mm == MapDaoKame || mm == MapSieuThi) ? mm : MapDaoKame;
            MeetZoneId = Int(s, "meet_zone_id", MeetZoneId);
            TradeTimeoutSec = System.Math.Max(30, Int(s, "trade_timeout_sec", TradeTimeoutSec));
            AntiAfkMode = Str(s, "anti_afk_mode", AntiAfkMode).Trim().ToLowerInvariant();
            string eco = Str(s, "eco_mode", EcoModeName).Trim().ToLowerInvariant();
            if (eco == "maponly" || eco == "lite" || eco == "full" || eco == "blackout") EcoModeName = eco;
            WindowWidth = System.Math.Clamp(Int(s, "window_width", WindowWidth), 120, 1600);
            WindowHeight = System.Math.Clamp(Int(s, "window_height", WindowHeight), 90, 1000);
            FpsLimit = System.Math.Clamp(Int(s, "fps_limit", FpsLimit), 8, 60);
            BlackScreen = Bool(s, "black_screen", BlackScreen);
            CheckLagSec = System.Math.Max(15, Int(s, "check_lag_sec", CheckLagSec));

            if (root.TryGetProperty("avoid_farm_zones", out var az) && az.ValueKind == JsonValueKind.Array)
            {
                AvoidFarmZones.Clear();
                foreach (var it in az.EnumerateArray())
                    if (it.TryGetInt32(out int z) && z >= 0) AvoidFarmZones.Add(z);
            }
        }

        internal static string Str(JsonElement e, string k, string def)
            => e.ValueKind == JsonValueKind.Object && e.TryGetProperty(k, out var v) && v.ValueKind == JsonValueKind.String ? (v.GetString() ?? def) : def;
        internal static int Int(JsonElement e, string k, int def)
            => e.ValueKind == JsonValueKind.Object && e.TryGetProperty(k, out var v) && v.TryGetInt32(out int n) ? n : def;
        internal static double Dbl(JsonElement e, string k, double def)
            => e.ValueKind == JsonValueKind.Object && e.TryGetProperty(k, out var v) && v.TryGetDouble(out double d) ? d : def;
        internal static bool Bool(JsonElement e, string k, bool def)
            => e.ValueKind == JsonValueKind.Object && e.TryGetProperty(k, out var v) && (v.ValueKind == JsonValueKind.True || v.ValueKind == JsonValueKind.False) ? v.GetBoolean() : def;
    }

    public sealed class TradeAssignment
    {
        public string SessionId = "";
        public string Kind = "deposit_cskb";
        public int ItemId = CskbRuntimeConfig.ItemCskb;
        public string Side = "giver";
        public string PartnerAccountId = "";
        public int PartnerCharId;
        public string PartnerCharName = "";
        public int TargetQty;
        public int MaxStack = 999;
        public int MeetMapId = CskbRuntimeConfig.MapDaoKame;
        public int MeetZoneId = -1;
        public bool IsZonePicker;
        public int TimeoutSec = 100;
        public string PreAction = "none";
        public long AssignedAtMs;

        public bool IsGiver => string.Equals(Side, "giver", StringComparison.OrdinalIgnoreCase);

        public static TradeAssignment FromJson(JsonElement d, CskbRuntimeConfig cfg)
        {
            if (d.ValueKind != JsonValueKind.Object) return null;
            string sid = CskbRuntimeConfig.Str(d, "session_id", "");
            if (string.IsNullOrEmpty(sid)) return null;
            string kind = CskbRuntimeConfig.Str(d, "kind", "deposit_cskb").Trim().ToLowerInvariant();
            int qty = CskbRuntimeConfig.Int(d, "qty", -1);
            if (qty < 0) qty = CskbRuntimeConfig.Int(d, "target_qty", -1);
            if (qty < 0) qty = CskbRuntimeConfig.Int(d, "planned_qty", 0);
            int mm = CskbRuntimeConfig.Int(d, "meet_map_id", cfg.MeetMapId);
            return new TradeAssignment
            {
                SessionId = sid,
                Kind = kind,
                ItemId = CskbRuntimeConfig.Int(d, "item_id", kind == "refill_maydo" ? CskbRuntimeConfig.ItemMayDo : CskbRuntimeConfig.ItemCskb),
                Side = CskbRuntimeConfig.Str(d, "side", "giver").Trim().ToLowerInvariant(),
                PartnerAccountId = CskbRuntimeConfig.Str(d, "partner_account_id", ""),
                PartnerCharId = CskbRuntimeConfig.Int(d, "partner_char_id", 0),
                PartnerCharName = CskbRuntimeConfig.Str(d, "partner_char_name", ""),
                TargetQty = System.Math.Max(0, qty),
                MaxStack = System.Math.Max(1, CskbRuntimeConfig.Int(d, "max_stack", cfg.MaxStack)),
                MeetMapId = (mm == CskbRuntimeConfig.MapDaoKame || mm == CskbRuntimeConfig.MapSieuThi) ? mm : CskbRuntimeConfig.MapDaoKame,
                MeetZoneId = CskbRuntimeConfig.Int(d, "meet_zone_id", -1),
                IsZonePicker = CskbRuntimeConfig.Bool(d, "is_zone_picker", false),
                TimeoutSec = System.Math.Max(30, CskbRuntimeConfig.Int(d, "timeout_sec", cfg.TradeTimeoutSec)),
                PreAction = CskbRuntimeConfig.Str(d, "pre_action", "none").Trim().ToLowerInvariant(),
                AssignedAtMs = Environment.TickCount64,
            };
        }
    }
}
