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
            };
        }
    }
}
