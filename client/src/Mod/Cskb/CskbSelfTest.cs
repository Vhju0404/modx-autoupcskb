using ModKit;

namespace Mod.Cskb
{
    public static class CskbSelfTest
    {
        public static void Register()
        {
            ModSelfTest.ExtraPluginTests += check =>
            {
                // 1. Strict 1-1 Partner Lock rejects stranger and accepts assigned partner
                var bridge = new CskbBridge();
                var te = new CskbTradeEngine(bridge);
                check("Cskb.TradeRejectsWhenIdle", !te.ShouldAcceptIncomingTrade(1001));
                te.Assign(new TradeAssignment { SessionId = "s1", PartnerCharId = 7777, ItemId = 380, Side = "receiver", MaxStack = 999 });
                check("Cskb.TradePartnerLockStrict", te.ShouldAcceptIncomingTrade(7777) && !te.ShouldAcceptIncomingTrade(8888));

                // 2. Offer verification rejects wrong item, empty offer, or stack overflow
                bool okValid = CskbTradeEngine.VerifyOfferPure(380, 100, 999, new[] { (380, 500) }, out int qty, out _);
                bool badItem = CskbTradeEngine.VerifyOfferPure(380, 100, 999, new[] { (379, 10) }, out _, out _);
                bool overflow = CskbTradeEngine.VerifyOfferPure(380, 600, 999, new[] { (380, 500) }, out _, out _);
                check("Cskb.VerifyPartnerOfferGuards", okValid && qty == 500 && !badItem && !overflow);

                // 3. Future map set + handshake signature + action=0 auto-accept + flying mob no floor snap
                string sig = CskbBridge.ComputeSessionSig("acc_cskb_1");
                bool acceptPartner = te.TryDecideAcceptInvite(7777, out int accId) && accId == 7777;
                bool rejectStranger = !te.TryDecideAcceptInvite(9999, out _);
                bool snapOk = !CskbEngine.ShouldSnapFloor(120, 360) && CskbEngine.ShouldSnapFloor(350, 360);
                check("Cskb.FutureMapsSigAcceptAndSnap",
                    CskbRuntimeConfig.IsFutureMap(92) && !CskbRuntimeConfig.IsFutureMap(5) &&
                    sig.Length == 16 && CskbBridge.ComputeSessionSig("acc_cskb_1") == sig &&
                    acceptPartner && rejectStranger && snapOk);

                // 4. All 4 attack skill modes (punch_only, melee_only, all, slots) strictly honored
                var hotbar = new (int tplId, int type, bool ready)[]
                {
                    (0, 1, false), // slot 1: Dragon punch cooling down
                    (1, 1, true),  // slot 2: Kame blast ready
                    (17, 1, true), // slot 3: Lien hoan ready
                    (6, 2, true),  // slot 4: Self-buff (non-offensive)
                };
                int mPunch = CskbCombatHelper.ChooseSkillPure("punch_only", "1", hotbar);
                int mMelee = CskbCombatHelper.ChooseSkillPure("melee_only", "1", hotbar);
                int mAll = CskbCombatHelper.ChooseSkillPure("all", "1", hotbar);
                int mSlot2 = CskbCombatHelper.ChooseSkillPure("slots", "2", hotbar);
                int mSlot1Wait = CskbCombatHelper.ChooseSkillPure("slots", "1", hotbar);
                int mCustomId = CskbCombatHelper.ChooseSkillPure("slots", "1", hotbar, new[] { 17 });
                var (rxDemon, ryDemon) = CskbCombatHelper.GetSkillRange(new Skill { dx = 24, dy = 24 });
                var (rxKame, ryKame) = CskbCombatHelper.GetSkillRange(new Skill { dx = 160, dy = 160 });
                check("Cskb.SkillModesStrict",
                    mPunch == -1 && mMelee == 17 && mAll == 17 && mSlot2 == 1 && mSlot1Wait == -1 && mCustomId == 17 &&
                    rxDemon == 52 && ryDemon == 48 && rxKame == 146 && ryKame == 84);

                // 6. Boss Radar (Black Goku red/spawning, red PK, cuu sat, ignores pets, death memory, safe fallback)
                bool bgRed = CskbBossRadar.IsHostileBossOrPkPure(100, 99999, "Black Goku 0", 5, -9999, false, 5_000_000);
                bool bgSpawn = CskbBossRadar.IsHostileBossOrPkPure(100, -15, "Black Goku 0", 0, -9999, false, 5_000_000);
                bool pkRed = CskbBossRadar.IsHostileBossOrPkPure(100, 555, "Killer", 3, -9999, false, 100_000);
                bool cuuSat = CskbBossRadar.IsHostileBossOrPkPure(100, 777, "Enemy", 0, 100, false, 100_000);
                bool petIgnore = !CskbBossRadar.IsHostileBossOrPkPure(100, -100, "$De tu", 0, -9999, false, 100_000)
                    && !CskbBossRadar.IsHostileBossOrPkPure(100, -100, "Đệ tử", 0, -9999, false, 100_000);
                var radar = new CskbBossRadar();
                bool death1 = !radar.RecordDeathAt(92, 4, 10_000);
                bool death2 = radar.RecordDeathAt(92, 4, 50_000) && radar.IsZoneBlocked(92, 4, 60_000);
                int fbZ = radar.PickFallbackSafeZone(92, 4, new System.Collections.Generic.HashSet<int> { 7 }, 60_000);
                int midX = CskbCombatHelper.ComputeClusterStandX(400, 360, 52, 48, new[] { (470, 360), (900, 360) });
                check("Cskb.BossRadarAndClusterStand",
                    bgRed && bgSpawn && pkRed && cuuSat && petIgnore && death1 && death2 && fbZ >= 2 && fbZ != 4 && fbZ != 7 && midX == 435);

                // 5. Grape preference (212 green / 211 purple) + Charm remain minutes (OPT 63/64/65) + buyType
                var bag = new[] { 380, 212, 211 };
                int gAutoLow = CskbCombatHelper.PickGrapeSlotPure(bag, 10, "auto");
                int gAutoMid = CskbCombatHelper.PickGrapeSlotPure(bag, 19, "auto");
                int gGreen = CskbCombatHelper.PickGrapeSlotPure(bag, 5, "green");
                int gPurple = CskbCombatHelper.PickGrapeSlotPure(bag, 19, "purple");
                int remMin = CskbCombatHelper.ComputeRemainMinutesPure(new[] { (63, 1), (64, 2), (65, 30) });
                sbyte btSpec = CskbCombatHelper.ResolveBuyTypePure(true, 10, 0, 0);
                sbyte btGold = CskbCombatHelper.ResolveBuyTypePure(false, 0, 5, 0);
                sbyte btCoin = CskbCombatHelper.ResolveBuyTypePure(false, 0, 0, 5000);
                check("Cskb.GrapeAndCharmHelpers",
                    gAutoLow == 2 && gAutoMid == 1 && gGreen == 1 && gPurple == 2 &&
                    remMin == 1590 && btSpec == 3 && btGold == 1 && btCoin == 0);

                // 7. Full 27-skill 3-planet combo runner: type=4 special attack + support skills (7/19/13/21/12/6/8/14)
                var hotbar27 = new (int tplId, int type, bool ready)[]
                {
                    (12, 3, true), // Đẻ trứng (type=3 buff -> excluded from attack)
                    (24, 4, true), // Super Kamejoko (type=4 special attack -> included!)
                    (17, 1, true), // Liên hoàn
                };
                int atkSpec = CskbCombatHelper.ChooseSkillPure("slots", "1", hotbar27, new[] { 12, 24 });
                var learnedSup = new (int tplId, bool ready)[]
                {
                    (7, true), (19, true), (13, true), (21, true), (12, true), (6, true), (8, true), (14, true),
                };
                int pickHeal = CskbComboRunner.PickSupportSkillPure(new[] { 17, 7, 12, 19 }, learnedSup, 75, 90, false, false, false, true);
                int pickShield = CskbComboRunner.PickSupportSkillPure(new[] { 17, 7, 12, 19 }, learnedSup, 95, 95, false, false, false, true);
                int pickEgg = CskbComboRunner.PickSupportSkillPure(new[] { 17, 7, 12, 19 }, learnedSup, 95, 95, true, false, false, true);
                int pickNoneEggUp = CskbComboRunner.PickSupportSkillPure(new[] { 17, 12 }, learnedSup, 95, 95, true, false, true, true);
                int pickMonkey = CskbComboRunner.PickSupportSkillPure(new[] { 4, 13, 21 }, learnedSup, 95, 95, true, false, true, true);
                int pickTdhs = CskbComboRunner.PickSupportSkillPure(new[] { 0, 6 }, learnedSup, 95, 95, true, true, true, true);
                int pickRegen = CskbComboRunner.PickSupportSkillPure(new[] { 4, 8 }, learnedSup, 50, 90, true, true, true, false);
                int pickBoom = CskbComboRunner.PickSupportSkillPure(new[] { 4, 14 }, learnedSup, 80, 90, true, true, true, true);
                check("Cskb.FullPlanetComboRunner",
                    atkSpec == 24 && pickHeal == 7 && pickShield == 19 && pickEgg == 12 &&
                    pickNoneEggUp == -1 && pickMonkey == 13 && pickTdhs == 6 && pickRegen == 8 && pickBoom == 14);

                // 8. Audit regressions: MapOnly->Blackout->Full restores lowGraphic=false; ModConfig allows 120x90 mini sizes
                EcoRender.Apply(EcoMode.MapOnly);
                EcoRender.Apply(EcoMode.Blackout);
                EcoRender.Apply(EcoMode.Full);
                bool ecoRestored = !ModConfig.LowGraphic && !GameCanvas.lowGraphic && EcoRender.Mode == EcoMode.Full;
                ModConfig.ApplyPatch(new System.Collections.Generic.Dictionary<string, string> { { "windowW", "160" }, { "windowH", "110" } });
                bool miniOk = ModConfig.WindowWidth == 160 && ModConfig.WindowHeight == 110;
                check("Cskb.EcoRestoreAndMiniClamp", ecoRestored && miniOk);

                // 9. Responsive HUD layouts across Micro / Compact / Wide / Blackout + HideWorldChat flush-right & R-clearance
                var lMicro = ModHudRenderer.ComputeLayout(300, 195, 160, 110, false, true);
                var lCompact = ModHudRenderer.ComputeLayout(300, 195, 300, 195, false, true);
                var lCompactChat = ModHudRenderer.ComputeLayout(300, 195, 300, 195, false, false);
                var lWide = ModHudRenderer.ComputeLayout(720, 450, 720, 450, false, true);
                var lBlack = ModHudRenderer.ComputeLayout(300, 195, 300, 195, true, true);
                bool hudOk = EcoRender.HideWorldChat
                    && lMicro.Tier == HudTier.Micro && lMicro.X >= 145 && lMicro.X + lMicro.W <= 300 - 2
                    && lCompact.Tier == HudTier.Compact && lCompact.X >= 145 && lCompact.X + lCompact.W <= 300 - 2 && lCompact.W >= 148
                    && lCompactChat.Tier == HudTier.Compact && lCompactChat.X + lCompactChat.W <= 300 - 40
                    && lWide.Tier == HudTier.Wide && lWide.X >= 145 && lWide.X + lWide.W <= 720 - 2
                    && lBlack.X > 0 && lBlack.Y > 0 && lBlack.X + lBlack.W < 300;
                check("Cskb.ResponsiveHudLayouts", hudOk);
            };
        }
    }
}
