using System;
using System.Collections.Concurrent;
using System.Diagnostics;
using System.IO;
using System.Net.Sockets;
using System.Text;
using System.Text.Json;
using System.Threading;
using Mod.Core;
using ModKit;

namespace Mod.Cskb
{
    /// <summary>
    /// Cầu nối TCP NDJSON 1-1 với Go Hub CSKB (127.0.0.1:20298) bằng Utf8JsonWriter (0 cảnh báo trim).
    /// </summary>
    public sealed class CskbBridge
    {
        private const string BrandTitle = "MOD X";
        private const string BrandTeam = "H TEAM";
        private const string BrandKey = "HX9#2026!HTEAM@MODX";

        private readonly object _writeLock = new object();
        private readonly ConcurrentQueue<string> _incoming = new ConcurrentQueue<string>();

        private volatile bool _running;
        private volatile bool _connected;
        private TcpClient _client;
        private StreamWriter _writer;
        private Thread _worker;
        private long _lastTelemMs;
        private long _lastHbMs;
        private string _lastSig = "";

        public bool IsConnected => _connected;

        public static string ComputeSessionSig(string accountId)
        {
            string s = BrandTitle + ":" + BrandTeam + ":" + BrandKey + ":C:" + (accountId ?? "").Trim();
            ulong h = 14695981039346656037UL;
            for (int i = 0; i < s.Length; i++)
            {
                h ^= (byte)s[i];
                h *= 1099511628211UL;
            }
            return h.ToString("x16");
        }

        public void Start(string role)
        {
            if (_running || ModConfig.IpcPort <= 0) return;
            _running = true;
            _worker = new Thread(() => NetLoop(role)) { IsBackground = true, Name = "CskbBridge" };
            _worker.Start();
        }

        public void Stop()
        {
            _running = false;
            CloseConn();
        }

        private void CloseConn()
        {
            _connected = false;
            lock (_writeLock)
            {
                try { _writer?.Dispose(); } catch { }
                _writer = null;
                try { _client?.Close(); } catch { }
                _client = null;
            }
        }

        private void NetLoop(string role)
        {
            while (_running)
            {
                try
                {
                    var cli = new TcpClient { NoDelay = true };
                    cli.Connect("127.0.0.1", ModConfig.IpcPort);
                    var ns = cli.GetStream();
                    var w = new StreamWriter(ns, new UTF8Encoding(false)) { AutoFlush = true };
                    var r = new StreamReader(ns, Encoding.UTF8);

                    lock (_writeLock) { _client = cli; _writer = w; _connected = true; }
                    SendHello(role);

                    while (_running && cli.Connected)
                    {
                        string line = r.ReadLine();
                        if (line == null) break;
                        if (line.Length > 0) _incoming.Enqueue(line);
                    }
                }
                catch { }
                finally { CloseConn(); }

                for (int i = 0; i < 20 && _running; i++) Thread.Sleep(100);
            }
        }

        private void SendLine(string json)
        {
            if (!_connected || string.IsNullOrEmpty(json)) return;
            lock (_writeLock)
            {
                if (!_connected || _writer == null) return;
                try { _writer.WriteLine(json); }
                catch { _connected = false; }
            }
        }

        private void SendHello(string role)
        {
            string accId = ModConfig.AccountId ?? "";
            using var ms = new MemoryStream();
            using (var w = new Utf8JsonWriter(ms))
            {
                w.WriteStartObject();
                w.WriteString("type", "hello");
                w.WriteString("account_id", accId);
                w.WriteString("username", ModConfig.Username ?? "");
                w.WriteString("role", role ?? "farmer");
                w.WriteNumber("pid", Process.GetCurrentProcess().Id);
                w.WriteString("sig", ComputeSessionSig(accId));
                w.WriteEndObject();
            }
            SendLine(Encoding.UTF8.GetString(ms.ToArray()));
        }

        public void SendEvent(string kind, string message)
        {
            using var ms = new MemoryStream();
            using (var w = new Utf8JsonWriter(ms))
            {
                w.WriteStartObject();
                w.WriteString("type", "event");
                w.WriteString("account_id", ModConfig.AccountId ?? "");
                w.WriteString("username", ModConfig.Username ?? "");
                w.WriteStartObject("payload");
                w.WriteString("kind", kind ?? "log");
                w.WriteString("message", message ?? "");
                w.WriteEndObject();
                w.WriteEndObject();
            }
            SendLine(Encoding.UTF8.GetString(ms.ToArray()));
        }

        public void SendTradeRequest(string kind, bool needDeposit, bool needRefill, int charId, string charName, int bagCskb, int bagMaydo, int bagFree)
        {
            using var ms = new MemoryStream();
            using (var w = new Utf8JsonWriter(ms))
            {
                w.WriteStartObject();
                w.WriteString("type", "trade_request");
                w.WriteString("account_id", ModConfig.AccountId ?? "");
                w.WriteString("username", ModConfig.Username ?? "");
                w.WriteStartObject("payload");
                w.WriteString("kind", kind);
                w.WriteBoolean("need_deposit_cskb", needDeposit);
                w.WriteBoolean("need_refill_maydo", needRefill);
                w.WriteNumber("char_id", charId);
                w.WriteString("char_name", charName ?? "");
                w.WriteNumber("bag_cskb", bagCskb);
                w.WriteNumber("bag_maydo", bagMaydo);
                w.WriteNumber("bag_free", bagFree);
                w.WriteEndObject();
                w.WriteEndObject();
            }
            SendLine(Encoding.UTF8.GetString(ms.ToArray()));
        }

        public void SendMeetZoneLocked(string sid, int mapId, int zoneId, int players, int maxP)
        {
            using var ms = new MemoryStream();
            using (var w = new Utf8JsonWriter(ms))
            {
                w.WriteStartObject();
                w.WriteString("type", "meet_zone_locked");
                w.WriteString("account_id", ModConfig.AccountId ?? "");
                w.WriteString("username", ModConfig.Username ?? "");
                w.WriteStartObject("payload");
                w.WriteString("session_id", sid ?? "");
                w.WriteNumber("meet_map_id", mapId);
                w.WriteNumber("meet_zone_id", zoneId);
                w.WriteNumber("zone_players", players);
                w.WriteNumber("zone_max", maxP);
                w.WriteEndObject();
                w.WriteEndObject();
            }
            SendLine(Encoding.UTF8.GetString(ms.ToArray()));
        }

        public void SendMeetZoneFailed(string sid, int mapId, int zoneId, string reason)
        {
            using var ms = new MemoryStream();
            using (var w = new Utf8JsonWriter(ms))
            {
                w.WriteStartObject();
                w.WriteString("type", "meet_zone_failed");
                w.WriteString("account_id", ModConfig.AccountId ?? "");
                w.WriteString("username", ModConfig.Username ?? "");
                w.WriteStartObject("payload");
                w.WriteString("session_id", sid ?? "");
                w.WriteNumber("meet_map_id", mapId);
                w.WriteNumber("meet_zone_id", zoneId);
                w.WriteString("reason", reason ?? "");
                w.WriteEndObject();
                w.WriteEndObject();
            }
            SendLine(Encoding.UTF8.GetString(ms.ToArray()));
        }

        public void SendTradeProgress(string sid, string stage, int actualQty, int gBag, int rBag, int rBox, string reason)
        {
            using var ms = new MemoryStream();
            using (var w = new Utf8JsonWriter(ms))
            {
                w.WriteStartObject();
                w.WriteString("type", "trade_progress");
                w.WriteString("account_id", ModConfig.AccountId ?? "");
                w.WriteString("username", ModConfig.Username ?? "");
                w.WriteStartObject("payload");
                w.WriteString("session_id", sid ?? "");
                w.WriteString("stage", stage ?? "");
                w.WriteNumber("actual_qty", actualQty);
                w.WriteNumber("giver_after_bag", gBag);
                w.WriteNumber("receiver_after_bag", rBag);
                w.WriteNumber("receiver_after_box", rBox);
                w.WriteString("reason", reason ?? "");
                w.WriteEndObject();
                w.WriteEndObject();
            }
            SendLine(Encoding.UTF8.GetString(ms.ToArray()));
        }

        public void SendInventorySynced(bool readyToSleep, string reason, CskbRuntimeConfig cfg)
        {
            Char me = GameOps.Me;
            if (me == null) return;
            int bagCskb = CskbEngine.CountItem(me.arrItemBag, CskbRuntimeConfig.ItemCskb);
            int boxCskb = CskbEngine.CountItem(me.arrItemBox, CskbRuntimeConfig.ItemCskb);
            int bagMd = CskbEngine.CountItem(me.arrItemBag, CskbRuntimeConfig.ItemMayDo);
            int boxMd = CskbEngine.CountItem(me.arrItemBox, CskbRuntimeConfig.ItemMayDo);
            int bagFree = CskbEngine.CountFreeSlots(me.arrItemBag);
            int boxFree = CskbEngine.CountFreeSlots(me.arrItemBox);
            bool storageFull = cfg.Role == "storage" && (bagCskb + boxCskb >= cfg.MaxStack * 2 || (boxCskb >= cfg.MaxStack && bagFree == 0 && bagCskb >= cfg.MaxStack));
            bool supplierEmpty = cfg.Role == "supplier" && bagMd == 0 && boxMd == 0;

            using var ms = new MemoryStream();
            using (var w = new Utf8JsonWriter(ms))
            {
                w.WriteStartObject();
                w.WriteString("type", "inventory_synced");
                w.WriteString("account_id", ModConfig.AccountId ?? "");
                w.WriteString("username", ModConfig.Username ?? "");
                w.WriteStartObject("payload");
                w.WriteNumber("char_id", me.charID);
                w.WriteString("char_name", me.cName ?? "");
                w.WriteNumber("bag_cskb", bagCskb);
                w.WriteNumber("box_cskb", boxCskb);
                w.WriteNumber("bag_maydo", bagMd);
                w.WriteNumber("box_maydo", boxMd);
                w.WriteNumber("bag_free", bagFree);
                w.WriteNumber("box_free", boxFree);
                w.WriteBoolean("storage_full", storageFull);
                w.WriteBoolean("supplier_empty", supplierEmpty);
                w.WriteBoolean("ready_to_sleep", readyToSleep);
                w.WriteString("reason", reason ?? "");
                w.WriteEndObject();
                w.WriteEndObject();
            }
            SendLine(Encoding.UTF8.GetString(ms.ToArray()));
        }

        public void SendCaptcha(string reqId, byte[] pngBytes, string hint)
        {
            if (pngBytes == null || pngBytes.Length == 0) return;
            using var ms = new MemoryStream();
            using (var w = new Utf8JsonWriter(ms))
            {
                w.WriteStartObject();
                w.WriteString("type", "captcha");
                w.WriteString("account_id", ModConfig.AccountId ?? "");
                w.WriteString("username", ModConfig.Username ?? "");
                w.WriteStartObject("payload");
                w.WriteString("request_id", reqId ?? "");
                w.WriteString("image_b64", Convert.ToBase64String(pngBytes));
                w.WriteString("hint", hint ?? "");
                w.WriteEndObject();
                w.WriteEndObject();
            }
            SendLine(Encoding.UTF8.GetString(ms.ToArray()));
        }

        public void PumpCommands(CskbEngine engine)
        {
            while (_incoming.TryDequeue(out string line))
            {
                try
                {
                    using var doc = JsonDocument.Parse(line);
                    var root = doc.RootElement;
                    if (!root.TryGetProperty("cmd", out var cEl) || cEl.ValueKind != JsonValueKind.String) continue;
                    string cmd = cEl.GetString() ?? "";
                    JsonElement data = root.TryGetProperty("data", out var d) ? d : default;
                    engine.HandleCommand(cmd, data);
                }
                catch { }
            }
        }

        public void MaybeSendTelemetry(CskbEngine engine, long nowMs, bool force = false)
        {
            if (!_connected) return;
            Char me = GameOps.Me;
            if (!GameOps.InGame || me == null)
            {
                if (nowMs - _lastHbMs >= 3000)
                {
                    _lastHbMs = nowMs;
                    SendEvent("login_heartbeat", ModHost.HudStatus ?? "Đang kết nối...");
                }
                return;
            }
            int bagCskb = CskbEngine.CountItem(me.arrItemBag, CskbRuntimeConfig.ItemCskb);
            int boxCskb = CskbEngine.CountItem(me.arrItemBox, CskbRuntimeConfig.ItemCskb);
            int bagMd = CskbEngine.CountItem(me.arrItemBag, CskbRuntimeConfig.ItemMayDo);
            int boxMd = CskbEngine.CountItem(me.arrItemBox, CskbRuntimeConfig.ItemMayDo);
            int bagFree = CskbEngine.CountFreeSlots(me.arrItemBag);
            int boxFree = CskbEngine.CountFreeSlots(me.arrItemBox);
            int bagMax = me.arrItemBag?.Length ?? 0;
            int boxMax = me.arrItemBox?.Length ?? 0;
            bool hasMdBuff = CskbEngine.HasBuffIcon(CskbRuntimeConfig.IconMayDoBuff);
            bool hasTdltBuff = CskbEngine.HasBuffIcon(CskbRuntimeConfig.IconTdltBuff);

            string sig = $"{me.charID}|{TileMap.mapID}|{TileMap.zoneID}|{bagCskb}|{boxCskb}|{bagMd}|{boxMd}|{hasMdBuff}|{hasTdltBuff}|{engine.FsmState}|{engine.StatusText}";
            if (!force && sig == _lastSig && nowMs - _lastTelemMs < 2200) return;
            _lastSig = sig;
            _lastTelemMs = nowMs;

            using var ms = new MemoryStream();
            using (var w = new Utf8JsonWriter(ms))
            {
                w.WriteStartObject();
                w.WriteString("type", "telemetry");
                w.WriteString("account_id", ModConfig.AccountId ?? "");
                w.WriteString("username", ModConfig.Username ?? "");
                w.WriteStartObject("payload");
                w.WriteNumber("char_id", me.charID);
                w.WriteString("char_name", me.cName ?? "");
                w.WriteNumber("gender", me.cgender);
                w.WriteString("role", engine.Config.Role);
                w.WriteNumber("map_id", TileMap.mapID);
                w.WriteString("map_name", TileMap.mapName ?? ("Map " + TileMap.mapID));
                w.WriteNumber("zone_id", TileMap.zoneID);
                w.WriteNumber("zone_players", GameScr.vCharInMap != null ? GameScr.vCharInMap.size() + 1 : 1);
                w.WriteNumber("zone_max", 15);
                w.WriteNumber("cx", me.cx);
                w.WriteNumber("cy", me.cy);
                w.WriteNumber("hp", me.cHP);
                w.WriteNumber("hp_max", me.cHPFull);
                w.WriteNumber("mp", me.cMP);
                w.WriteNumber("mp_max", me.cMPFull);
                w.WriteNumber("power", me.cPower);
                w.WriteNumber("gold", me.xu);
                w.WriteNumber("gem", me.luong);
                w.WriteNumber("gem_lock", me.luongKhoa);
                w.WriteNumber("bag_used", System.Math.Max(0, bagMax - bagFree));
                w.WriteNumber("bag_max", bagMax);
                w.WriteNumber("bag_free", bagFree);
                w.WriteNumber("box_used", System.Math.Max(0, boxMax - boxFree));
                w.WriteNumber("box_max", boxMax);
                w.WriteNumber("box_free", boxFree);
                w.WriteNumber("bag_cskb", bagCskb);
                w.WriteNumber("box_cskb", boxCskb);
                w.WriteNumber("bag_maydo", bagMd);
                w.WriteNumber("box_maydo", boxMd);
                w.WriteBoolean("maydo_buff_active", hasMdBuff);
                w.WriteBoolean("tdlt_active", hasTdltBuff);
                w.WriteString("fsm_state", engine.FsmState);
                w.WriteString("status_text", engine.StatusText);
                w.WriteBoolean("paused", ModConfig.Paused);
                w.WriteBoolean("black_screen", EcoRender.Mode == EcoMode.Blackout);
                WriteLearnedSkills(w, me);
                w.WriteEndObject();
                w.WriteEndObject();
            }
            SendLine(Encoding.UTF8.GetString(ms.ToArray()));
        }

        private static void WriteLearnedSkills(Utf8JsonWriter w, Char me)
        {
            if (me?.vSkill == null) return;
            w.WriteStartArray("learned_skills");
            Skill[] ks = GameScr.keySkill;
            for (int i = 0; i < me.vSkill.size(); i++)
            {
                if (me.vSkill.elementAt(i) is not Skill s || s.template == null) continue;
                int slot = 0;
                if (ks != null)
                {
                    for (int k = 0; k < ks.Length; k++)
                        if (ks[k]?.template != null && ks[k].template.id == s.template.id) { slot = k + 1; break; }
                }
                w.WriteStartObject();
                w.WriteNumber("id", s.template.id);
                w.WriteString("name", s.template.name ?? ("Skill " + s.template.id));
                w.WriteNumber("slot", slot);
                w.WriteNumber("point", s.point);
                w.WriteNumber("type", s.template.type);
                w.WriteNumber("cooldown", s.coolDown);
                w.WriteEndObject();
            }
            w.WriteEndArray();
        }
    }
}
