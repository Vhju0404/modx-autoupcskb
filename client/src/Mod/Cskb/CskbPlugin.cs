using System;
using ModKit;

namespace Mod.Cskb
{
    public sealed class CskbPlugin : ModPluginBase
    {
        private readonly CskbBridge _bridge;
        private readonly CskbEngine _engine;
        private int _capSeq;

        public override string Name => "AutoUpCSKB";

        public CskbPlugin()
        {
            _bridge = new CskbBridge();
            _engine = new CskbEngine(_bridge);
        }

        public override void OnInit(Win32Host host)
        {
            string pf = ModConfig.GetExtra("profileFile");
            if (!string.IsNullOrEmpty(pf)) _engine.Config = CskbRuntimeConfig.FromFile(pf);
            string role = ModConfig.GetExtra("role");
            if (!string.IsNullOrEmpty(role)) _engine.Config.Role = role.Trim().ToLowerInvariant();
            _bridge.Start(_engine.Config.Role);
        }

        public override void OnTick(int frameTick, long nowMs)
        {
            _bridge.PumpCommands(_engine);
            if (frameTick % 2 == 0) _engine.Tick(nowMs);
            _bridge.MaybeSendTelemetry(_engine, nowMs);
        }

        public override bool OnTradeInviteFilter(int playerId)
        {
            if (_engine.Trade.ShouldAcceptIncomingTrade(playerId))
            {
                Service.gI().giaodich(1, playerId, -1, -1);
                return true;
            }
            // Reject stranger invites silently
            return true;
        }

        public override void OnTradeEvent(sbyte action, int playerId, int friendMoney)
        {
            _engine.Trade.OnTradeEvent(action, playerId, friendMoney);
        }

        public override bool OnTeleportShipIntercept(int charId, sbyte shipType)
        {
            // Skip teleport ship animation delay for fast Future/Meet travel
            return shipType > 0;
        }

        public override void OnTransportReceived(short maxTime, sbyte transportType)
        {
            try { Service.gI().transportNow(); } catch { }
        }

        public override void OnZoneListReceived() => _engine.OnZoneListReceived();

        public override void OnDialog(string text)
        {
            string f = ModConfig.Fold(text ?? "");
            if (f.Contains("saitaikhoan", StringComparison.Ordinal) || f.Contains("saimatkhau", StringComparison.Ordinal) || f.Contains("bikhoa", StringComparison.Ordinal))
                _bridge.SendEvent("fatal_error", text);
            else if (f.Contains("baotri", StringComparison.Ordinal))
                _bridge.SendEvent("server_maintenance", text);
        }

        public override void OnCaptchaImage(byte[] pngBytes, string challenge)
        {
            _bridge.SendCaptcha("cap_" + (++_capSeq) + "_" + Environment.TickCount64, pngBytes, challenge ?? "");
        }

        public override void OnShutdown() => _bridge.Stop();
    }
}
