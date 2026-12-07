using System;
using System.Collections.Generic;
using Mod.Core;

namespace Mod.Cskb
{
    /// <summary>
    /// Thực thi toàn bộ skill hỗ trợ/buff/gồng của 3 hành tinh trong combo người chơi tự chọn:
    /// Trị thương (7), Tái tạo năng lượng (8), Khiên năng lượng (19), Biến hình (13),
    /// Huýt sáo (21), Đẻ trứng (12), Thái Dương Hạ San (6), Tự phát nổ (14).
    /// </summary>
    public sealed class CskbComboRunner
    {
        private long _lastSupportCastAt;
        private long _chargeStartAt;
        private long _chargeTickAt;
        private bool _chargingRegen;
        private readonly MyVector _emptyMobs = new MyVector();
        private readonly MyVector _selfChar = new MyVector();

        public static bool IsSupportSkillId(int tplId)
            => tplId == 6 || tplId == 7 || tplId == 8 || tplId == 12
            || tplId == 13 || tplId == 14 || tplId == 19 || tplId == 21;

        /// <summary>Hàm thuần quyết định skill hỗ trợ nào nên xả ngay (dùng cho Unit Test).</summary>
        public static int PickSupportSkillPure(
            IReadOnlyList<int> selectedIds,
            IReadOnlyList<(int tplId, bool ready)> learned,
            int hpPct,
            int mpPct,
            bool hasShield,
            bool isMonkey,
            bool hasEggMinion,
            bool mobNear250)
        {
            if (selectedIds == null || learned == null) return -1;
            int[] order = { 7, 19, 13, 21, 12, 6, 8, 14 };
            for (int o = 0; o < order.Length; o++)
            {
                int id = order[o];
                bool wanted = false;
                for (int i = 0; i < selectedIds.Count; i++)
                    if (selectedIds[i] == id) { wanted = true; break; }
                if (!wanted) continue;

                bool ready = false;
                for (int i = 0; i < learned.Count; i++)
                    if (learned[i].tplId == id && learned[i].ready) { ready = true; break; }
                if (!ready) continue;

                bool shouldCast = id switch
                {
                    7 => hpPct <= 85 || mpPct <= 80,
                    19 => !hasShield,
                    13 => !isMonkey,
                    21 => true,
                    12 => !hasEggMinion,
                    6 => mobNear250,
                    8 => hpPct <= 60 || mpPct <= 35,
                    14 => hpPct >= 70 && mobNear250,
                    _ => false
                };
                if (shouldCast) return id;
            }
            return -1;
        }

        public void ResetOnMapChange()
        {
            _chargingRegen = false;
            _chargeStartAt = 0;
            _chargeTickAt = 0;
        }

        /// <summary>
        /// Trả `true` nếu vừa xả 1 skill hỗ trợ/buff (hoặc đang gồng Tái tạo năng lượng) trong tick này.
        /// </summary>
        public bool TryTickSupportCombo(
            Char me,
            CskbRuntimeConfig cfg,
            bool hasMobWithin250,
            long nowMs,
            long gameNow,
            ref int lastSelectedSkillId)
        {
            if (me == null || me.vSkill == null || cfg == null) return false;
            if (!string.Equals(cfg.AttackSkillMode, "slots", StringComparison.OrdinalIgnoreCase)) return false;
            if (cfg.AttackSkillIds == null || cfg.AttackSkillIds.Count == 0) return false;

            int hpPct = GameOps.HpPercent;
            int mpPct = GameOps.MpPercent;

            // Đang gồng Tái tạo năng lượng (ID 8): giữ nhịp skill_not_focus(2) cho tới khi đầy hoặc quá 5s
            if (_chargingRegen)
            {
                if ((hpPct >= 92 && mpPct >= 90) || nowMs - _chargeStartAt >= 5000L || !cfg.AttackSkillIds.Contains(8))
                {
                    Service.gI().skill_not_focus(3);
                    me.isCharge = false;
                    _chargingRegen = false;
                    lastSelectedSkillId = -1;
                    return false;
                }
                if (nowMs - _chargeTickAt >= 600L)
                {
                    _chargeTickAt = nowMs;
                    Service.gI().skill_not_focus(2);
                }
                return true;
            }

            if (nowMs - _lastSupportCastAt < 900L) return false;
            if (me.isFreez || me.blindEff || me.sleepEff || me.stone || me.holdEffID > 0 || me.statusMe == 16)
                return false;

            int[] priority = { 7, 19, 13, 21, 12, 6, 8, 14 };
            for (int p = 0; p < priority.Length; p++)
            {
                int id = priority[p];
                if (!cfg.AttackSkillIds.Contains(id)) continue;
                Skill s = FindLearned(me, id);
                if (!IsSupportReady(me, s, gameNow)) continue;

                bool trigger = id switch
                {
                    7 => hpPct <= 85 || mpPct <= 80,
                    19 => !me.protectEff,
                    13 => me.isMonkey == 0,
                    21 => true,
                    12 => me.mobMe == null || me.mobMe.isDie || me.mobMe.hp <= 0,
                    6 => hasMobWithin250,
                    8 => hpPct <= 60 || mpPct <= 35,
                    14 => hpPct >= 70 && hasMobWithin250,
                    _ => false
                };
                if (!trigger) continue;

                CastSupport(me, s, id, nowMs, gameNow);
                lastSelectedSkillId = -1; // ép chọn lại skill đánh ở tick tiếp theo
                return true;
            }
            return false;
        }

        private void CastSupport(Char me, Skill s, int id, long nowMs, long gameNow)
        {
            _lastSupportCastAt = nowMs;
            me.myskill = s;
            Service.gI().selectSkill(id);
            s.lastTimeUseThisSkill = gameNow;

            switch (id)
            {
                case 7: // Trị thương -> cmd -60 [me.charID]
                    _emptyMobs.removeAllElements();
                    _selfChar.removeAllElements();
                    _selfChar.addElement(me);
                    Service.gI().sendPlayerAttack(_emptyMobs, _selfChar, 2);
                    break;
                case 6: // Thái Dương Hạ San
                    Service.gI().skill_not_focus(0);
                    break;
                case 8: // Tái tạo năng lượng
                    Service.gI().skill_not_focus(1);
                    me.isCharge = true;
                    _chargingRegen = true;
                    _chargeStartAt = nowMs;
                    _chargeTickAt = nowMs;
                    break;
                case 12: // Đẻ trứng
                    Service.gI().skill_not_focus(8);
                    break;
                case 13: // Biến hình (Khỉ)
                    Service.gI().skill_not_focus(6);
                    break;
                case 14: // Tự phát nổ
                    Service.gI().skill_not_focus(7);
                    break;
                case 19: // Khiên năng lượng
                    Service.gI().skill_not_focus(9);
                    break;
                case 21: // Huýt sáo
                    Service.gI().skill_not_focus(10);
                    break;
            }
        }

        private static Skill FindLearned(Char me, int tplId)
        {
            for (int i = 0; i < me.vSkill.size(); i++)
                if (me.vSkill.elementAt(i) is Skill s && s.template != null && s.template.id == tplId)
                    return s;
            return null;
        }

        private static bool IsSupportReady(Char me, Skill s, long gameNow)
        {
            if (s?.template == null || s.paintCanNotUseSkill) return false;
            long cd = System.Math.Max(1500L, s.coolDown + 80L);
            if (gameNow - s.lastTimeUseThisSkill < cd) return false;
            long needMp = s.template.manaUseType == 2 ? 1L
                : (s.template.manaUseType == 1 ? (me.cMPFull * s.manaUse) / 100L : s.manaUse);
            return me.cMP >= needMp;
        }
    }
}
