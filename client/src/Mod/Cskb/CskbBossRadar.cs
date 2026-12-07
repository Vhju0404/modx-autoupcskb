using System;
using System.Collections.Generic;
using ModKit;

namespace Mod.Cskb
{
    /// <summary>
    /// Radar Boss &amp; PK đồng bộ toàn đội: phát hiện Boss tên đỏ (cTypePk 3/5), Boss đang spawn theo tên,
    /// cừu sát, nhớ khu chết lặp (&gt;=2 lần/5p), chặn vào lại trong 10 phút và báo toàn bộ acc cùng server né.
    /// </summary>
    public sealed class CskbBossRadar
    {
        public const long DefaultBlacklistMs = 600_000L; // 10 phút
        private const long ReportDedupeMs = 25_000L;
        private const long DeathWindowMs = 300_000L;     // 5 phút

        private static readonly string[] KnownBossTokens =
        {
            "blackgoku", "superblack", "zamas", "bohung", "sieuxen", "xenbohung",
            "android", "drkore", "drgero", "kingkong", "fide", "cooler", "broly",
            "kuku", "mapdaudinh", "rambo", "tieudoi", "so1", "so2", "so3", "so4",
            "hirudegarn", "cumber", "chilled", "xinho", "cell"
        };

        private readonly Dictionary<(int mapId, int zoneId), long> _blockedUntil = new Dictionary<(int, int), long>(16);
        private readonly Dictionary<(int mapId, int zoneId), long> _reportedAt = new Dictionary<(int, int), long>(16);
        private readonly Dictionary<(int mapId, int zoneId), List<long>> _deathTimes = new Dictionary<(int, int), List<long>>(8);

        public static bool IsKnownBossName(string rawName)
        {
            if (string.IsNullOrWhiteSpace(rawName)) return false;
            string trim = rawName.Trim();
            if (trim.StartsWith("$", StringComparison.Ordinal) || trim.StartsWith("#", StringComparison.Ordinal))
                return false;
            string f = ModConfig.Fold(trim);
            if (f.Length == 0 || f.Contains("detu", StringComparison.Ordinal)) return false;
            if (f == "pic" || f == "poc") return true;
            for (int i = 0; i < KnownBossTokens.Length; i++)
            {
                if (f.Contains(KnownBossTokens[i], StringComparison.Ordinal))
                    return true;
            }
            return false;
        }

        public static bool IsHostileBossOrPkPure(
            int myCharId,
            int otherCharId,
            string otherName,
            int otherTypePk,
            int otherKillCharId,
            bool otherIsDie,
            long otherHp)
        {
            if (otherIsDie || otherHp <= 0 || otherCharId == myCharId) return false;
            if (otherTypePk == 5 || otherTypePk == 3) return true;
            if (otherKillCharId >= 0 && otherKillCharId == myCharId) return true;
            if (otherCharId < 0 && IsKnownBossName(otherName)) return true;
            return false;
        }

        public bool DetectHostileInZone(Char me, out string threatName)
        {
            threatName = "";
            if (me == null || GameScr.vCharInMap == null) return false;
            for (int i = 0; i < GameScr.vCharInMap.size(); i++)
            {
                if (GameScr.vCharInMap.elementAt(i) is not Char c || c == me) continue;
                if (IsHostileBossOrPkPure(me.charID, c.charID, c.cName, c.cTypePk, c.killCharId, c.isDie, c.cHP))
                {
                    threatName = string.IsNullOrWhiteSpace(c.cName) ? "Boss/PK" : c.cName.Trim();
                    return true;
                }
            }
            return false;
        }

        public void MarkZoneBlocked(int mapId, int zoneId, long ttlMs, long nowMs)
        {
            if (mapId < 0 || zoneId < 0) return;
            long until = nowMs + System.Math.Max(30_000L, ttlMs);
            var key = (mapId, zoneId);
            if (!_blockedUntil.TryGetValue(key, out long prev) || until > prev)
                _blockedUntil[key] = until;
        }

        public bool IsZoneBlocked(int mapId, int zoneId, long nowMs)
        {
            var key = (mapId, zoneId);
            if (_blockedUntil.TryGetValue(key, out long until))
            {
                if (until > nowMs) return true;
                _blockedUntil.Remove(key);
            }
            return false;
        }

        public bool ShouldReportToHub(int mapId, int zoneId, long nowMs)
        {
            var key = (mapId, zoneId);
            if (_reportedAt.TryGetValue(key, out long prev) && nowMs - prev < ReportDedupeMs)
                return false;
            _reportedAt[key] = nowMs;
            return true;
        }

        /// <summary>Ghi nhận 1 lần chết tại khu (mapId, zoneId). Nếu chết &gt;= 2 lần trong 5 phút -&gt; khóa khu 10 phút và trả true.</summary>
        public bool RecordDeathAt(int mapId, int zoneId, long nowMs)
        {
            if (mapId < 0 || zoneId < 0) return false;
            var key = (mapId, zoneId);
            if (!_deathTimes.TryGetValue(key, out var list))
            {
                list = new List<long>(4);
                _deathTimes[key] = list;
            }
            list.RemoveAll(t => nowMs - t > DeathWindowMs);
            list.Add(nowMs);
            if (list.Count >= 2)
            {
                MarkZoneBlocked(mapId, zoneId, DefaultBlacklistMs, nowMs);
                list.Clear();
                return true;
            }
            return false;
        }

        public int PickFallbackSafeZone(int mapId, int currentZone, HashSet<int> avoidZones, long nowMs)
        {
            int start = currentZone >= 2 ? ((currentZone - 2 + 3) % 13) + 2 : 2;
            for (int off = 0; off < 13; off++)
            {
                int z = ((start - 2 + off) % 13) + 2;
                if (z == currentZone) continue;
                if (IsZoneBlocked(mapId, z, nowMs)) continue;
                if (avoidZones != null && avoidZones.Contains(z)) continue;
                return z;
            }
            for (int z = 2; z <= 14; z++)
            {
                if (z != currentZone && !IsZoneBlocked(mapId, z, nowMs))
                    return z;
            }
            return currentZone == 2 ? 3 : 2;
        }
    }
}
