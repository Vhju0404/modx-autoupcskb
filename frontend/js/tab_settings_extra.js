/* MOD X · H TEAM — Auto Up CSKB 24/7 | Settings Extra (Skill/Tốc độ/An toàn & Auto Captcha) */
(function () {
  'use strict';

  function toggleHtml(id, label, desc) {
    return '<div class="toggle-row">' +
      '<div class="toggle-info">' +
        '<span class="toggle-label">' + label + '</span>' +
        (desc ? '<span class="toggle-desc">' + desc + '</span>' : '') +
      '</div>' +
      '<label class="switch"><input type="checkbox" id="' + id + '"><span class="switch-slider"></span></label>' +
    '</div>';
  }

  const selectedSkillIds = new Set();
  let lastLiveSkillsSig = '';

  function isSelectableLiveSkill(s) {
    return Boolean(s && typeof s.id === 'number' && s.id >= 0 && s.id <= 30 && s.id !== 15 && s.id !== 16);
  }

  function roleBadgeHtml(role) {
    if (role === 'buff') return '<span class="sk-tag sk-tag-buff">Buff</span>';
    if (role === 'spec') return '<span class="sk-tag sk-tag-spec">Nộ/TK</span>';
    return '<span class="sk-tag sk-tag-atk">Đánh</span>';
  }

  function planetSkillsHtml() {
    const groups = (window.CskbState && window.CskbState.SKILL_GROUPS) || [];
    const presets = (window.CskbState && window.CskbState.COMBO_PRESETS) || [];
    const esc = (window.CskbState && window.CskbState.escapeHtml) || ((v) => String(v == null ? '' : v));
    const presetsHtml = '<div class="skill-preset-row">' +
      presets.map((p, idx) =>
        '<button type="button" class="btn btn-xs btn-secondary skill-preset-btn" data-preset-idx="' + idx + '">' + esc(p.label) + '</button>'
      ).join('') +
      '<button type="button" class="btn btn-xs btn-ghost skill-preset-clear">🧹 Bỏ chọn hết</button>' +
    '</div>';
    return presetsHtml +
      '<div class="skill-planets-grid" id="skillCatalogChecklist">' +
        groups.map((g) =>
          '<div class="skill-planet-col">' +
            '<div class="skill-planet-head" style="color:' + esc(g.accent || '#e6ecf5') + '">' +
              '<span>' + esc(g.icon) + ' ' + esc(g.planet) + ' (' + g.skills.length + ' skill)</span>' +
            '</div>' +
            g.skills.map((sk) =>
              '<button type="button" class="skill-opt" data-skill-id="' + sk.id + '">' +
                '<span class="sk-box">✓</span>' +
                '<span class="sk-meta">' +
                  '<span class="sk-top"><span class="sk-name">' + esc(sk.name) + '</span>' + roleBadgeHtml(sk.role) + '</span>' +
                  '<span class="sk-sub">ID ' + sk.id + ' · ' + esc(sk.hint) + '</span>' +
                '</span>' +
              '</button>'
            ).join('') +
          '</div>'
        ).join('') +
      '</div>';
  }

  function combatSafetyFieldsHtml() {
    return '<div class="field field-full">' +
        '<label for="setAttackSkillMode">Chế độ Skill đánh quái</label>' +
        '<select class="select" id="setAttackSkillMode">' +
          '<option value="punch_only">Chỉ Đấm (Dragon / Demon / Galick · siêu tiết kiệm MP)</option>' +
          '<option value="melee_only">Đấm + Liên hoàn (Đấm + Liên hoàn 17 + Kaioken 9 · xả như máy)</option>' +
          '<option value="all">Tự động Đấm + Liên hoàn + Chưởng</option>' +
          '<option value="slots">Tự chọn theo tên Skill bên dưới (tích chọn trực tiếp)</option>' +
        '</select>' +
      '</div>' +
      '<div class="field field-full" id="attackSlotsWrap">' +
        '<div style="display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap">' +
          '<label style="margin:0">🎯 Tự kết hợp Combo đủ 27 Skill 3 Hành Tinh (Đánh + Buff/Hồi máu/Khiên/Biến hình)</label>' +
          '<button type="button" class="btn btn-xs btn-emerald" id="btnApplySkillsNow">⚡ Lưu &amp; Áp dụng Combo ngay</button>' +
        '</div>' +
        '<div id="skillSelectedSummary" class="field-hint" style="margin:2px 0 4px"></div>' +
        '<div id="liveLearnedSkillsBox" style="margin-bottom:6px"></div>' +
        planetSkillsHtml() +
        '<div style="display:flex;align-items:center;gap:8px;margin-top:6px">' +
          '<span class="field-hint" style="margin:0">Ô phím dự phòng (nếu bỏ chọn hết bên trên):</span>' +
          '<input class="input" id="setAttackSkillSlots" type="text" placeholder="1,2" style="width:96px;padding:4px 8px;height:28px">' +
        '</div>' +
      '</div>' +
      '<div class="field field-full">' +
        toggleHtml('setAutoEatGrape', '🍇 Tự ăn Nho khi hết thể lực', 'Tự ăn Nho xanh (212 · +20% TL) hoặc Nho tím (211 · +100% TL) trong túi khi thể lực xuống thấp') +
      '</div>' +
      '<div class="field" id="grapePctWrap">' +
        '<label for="setEatGrapePct">Ăn Nho khi thể lực dưới (%)</label>' +
        '<input class="input" id="setEatGrapePct" type="number" min="1" max="95">' +
      '</div>' +
      '<div class="field" id="grapePrefWrap">' +
        '<label for="setGrapePref">Ưu tiên loại Nho trong túi</label>' +
        '<select class="select" id="setGrapePref">' +
          '<option value="auto">Tự động (TL ≤15% ưu tiên Nho tím 211, còn lại Nho xanh 212)</option>' +
          '<option value="green">Ưu tiên Nho xanh (ID 212 · +20% TL)</option>' +
          '<option value="purple">Ưu tiên Nho tím (ID 211 · +100% TL)</option>' +
        '</select>' +
      '</div>' +
      '<div class="field field-full">' +
        toggleHtml('setAutoBuyCharm', '🧿 Auto mua Bùa tự chọn (Bà Hạt Mít · Vách núi)', 'Tự về Vách núi quê hương (Map 42/43/44) kiểm tra bùa đã hết hạn và chỉ mua đúng các bùa tích bên dưới nếu đủ ngọc') +
      '</div>' +
      '<div class="field field-full" id="charmConfigWrap">' +
        '<label for="setCharmDuration">Gói thời hạn Bùa mua tại Bà Hạt Mít</label>' +
        '<select class="select" id="setCharmDuration">' +
          '<option value="1h">Bùa 1 giờ</option>' +
          '<option value="8h">Bùa 8 giờ</option>' +
          '<option value="1m">Bùa 1 tháng</option>' +
        '</select>' +
        '<div id="charmChecklist" style="display:grid;grid-template-columns:repeat(auto-fill,minmax(145px,1fr));gap:6px;margin-top:8px">' +
          ((window.CskbState && window.CskbState.CHARM_ITEMS) || []).map((ch) =>
            '<label style="display:flex;align-items:center;gap:6px;padding:5px 8px;border:1px solid rgba(148,163,184,0.22);border-radius:6px;cursor:pointer;font-size:12px">' +
              '<input type="checkbox" class="charm-item-chk" value="' + ch.id + '">' +
              '<span><b>' + ch.name + '</b> <span class="text-dim" style="font-size:11px">(' + ch.desc + ')</span></span>' +
            '</label>'
          ).join('') +
        '</div>' +
      '</div>' +
      '<div class="field">' +
        '<label for="setGameSpeed">Tốc độ game (1.0 – 2.0 · an toàn chống văng sv)</label>' +
        '<input class="input" id="setGameSpeed" type="number" step="0.1" min="1" max="2">' +
      '</div>' +
      '<div class="field">' +
        '<label for="setCharSpeed">Tốc độ chạy nhân vật (4 – 15)</label>' +
        '<input class="input" id="setCharSpeed" type="number" min="4" max="15">' +
      '</div>' +
      '<div class="field field-full">' +
        toggleHtml('setDodgeBossPk', 'Tự né Boss & PK / chống chết lặp cùng khu', 'Gặp Boss Tương Lai, người PK hoặc chết lặp >= 2 lần sẽ tự đổi khu vắng mới') +
      '</div>' +
      '<div class="field field-full">' +
        toggleHtml('setPauseWhenNoMaydo', 'Dừng đánh chờ Acc Bơm khi cạn sạch Máy Dò', 'Hết Máy Dò & hết buff 2758 sẽ giữ Anti-AFK chờ bơm, không đánh chay tốn đậu/TĐLT') +
      '</div>' +
      '<div class="field field-full">' +
        toggleHtml('setAutoAskClanBean', 'Tự xin đậu thần bang hội định kỳ', 'Tự gửi xin đậu bang mỗi 5 phút nếu tài khoản đã vào bang') +
      '</div>';
  }

  function captchaCardHtml() {
    return '<div class="card">' +
      '<div class="card-title">' +
        '<span>6. 🤖 Tự Giải Captcha (Auto Captcha 24/7)</span>' +
        '<button class="btn btn-xs btn-gold" id="btnCheckCaptchaKey" type="button">🔍 Kiểm Tra Key</button>' +
      '</div>' +
      '<div class="form-grid">' +
        '<div class="field field-full">' +
          toggleHtml('setCaptchaAuto', 'Bật tự động giải quái Captcha', 'Tự chụp ảnh captcha từ game, gửi qua QLTK giải bằng HTTPS hiện đại rồi tự gõ đáp án') +
        '</div>' +
        '<div class="field field-full">' +
          '<label for="setCaptchaKey">API Key Captcha (ab_...)</label>' +
          '<input class="input" id="setCaptchaKey" type="text" placeholder="Nhập API Key do Admin cấp (vd: ab_...)">' +
        '</div>' +
        '<div class="field field-full">' +
          '<label for="setCaptchaUrl">Link API tùy chỉnh (để trống = dùng mặc định antibug.online)</label>' +
          '<input class="input" id="setCaptchaUrl" type="text" placeholder="Mặc định: https://antibug.online/api/solve-text">' +
          '<span class="field-hint">Hỗ trợ server mặc định antibug.online hoặc mọi server API chuẩn /api/solve-text, 2Captcha, AntiCaptcha</span>' +
        '</div>' +
        '<div class="field field-full" id="captchaCheckBox" style="display:none"></div>' +
      '</div>' +
    '</div>';
  }

  function collectLiveAttackSkills() {
    const seen = new Map();
    const accs = (window.CskbState && window.CskbState.data && window.CskbState.data.accounts) || [];
    for (let i = 0; i < accs.length; i++) {
      const rt = accs[i].runtime || {};
      const list = Array.isArray(rt.learned_skills) ? rt.learned_skills : [];
      for (let j = 0; j < list.length; j++) {
        const s = list[j];
        if (!isSelectableLiveSkill(s)) continue;
        if (!seen.has(s.id)) seen.set(s.id, s);
      }
    }
    return Array.from(seen.values());
  }

  function skillNameById(id) {
    const cat = (window.CskbState && window.CskbState.SKILL_CATALOG) || [];
    for (let i = 0; i < cat.length; i++) {
      if (cat[i].id === id) return cat[i].name;
    }
    const live = collectLiveAttackSkills();
    for (let i = 0; i < live.length; i++) {
      if (live[i].id === id && live[i].name) return live[i].name;
    }
    return 'Skill ' + id;
  }

  function syncSkillButtonsVisual() {
    document.querySelectorAll('#skillCatalogChecklist .skill-opt').forEach((btn) => {
      const sid = parseInt(btn.dataset.skillId, 10);
      const on = selectedSkillIds.has(sid);
      btn.classList.toggle('active', on);
      btn.setAttribute('aria-pressed', on ? 'true' : 'false');
    });
    const sumEl = document.getElementById('skillSelectedSummary');
    if (sumEl) {
      const ids = Array.from(selectedSkillIds).sort((a, b) => a - b);
      if (ids.length === 0) {
        sumEl.innerHTML = '<span class="text-gold">Chưa chọn skill nào — sẽ dùng Ô phím dự phòng bên dưới.</span>';
      } else {
        const esc = window.CskbState.escapeHtml;
        sumEl.innerHTML = 'Đang chọn (<b class="text-green">' + ids.length + '</b>): ' +
          ids.map((id) => '<b style="color:#a7f3d0">' + esc(skillNameById(id)) + '</b> <span class="text-muted">(#' + id + ')</span>').join(' · ');
      }
    }
  }

  function renderLiveLearnedSkills() {
    const box = document.getElementById('liveLearnedSkillsBox');
    if (!box || !window.CskbState) return;
    const esc = window.CskbState.escapeHtml;
    const items = collectLiveAttackSkills();
    const sig = items.map((s) => s.id + ':' + s.slot + ':' + s.point + ':' + s.cooldown).join('|') + '||' + Array.from(selectedSkillIds).sort((a, b) => a - b).join(',');
    lastLiveSkillsSig = sig;
    if (items.length === 0) {
      box.innerHTML = '<span class="field-hint">Mở 1 Acc bất kỳ để hiện thêm Skill đánh thật + cấp chiêu + thời gian hồi từ trong game.</span>';
      return;
    }
    box.innerHTML =
      '<div style="font-size:11px;color:#34d399;margin-bottom:4px">⚡ Toàn bộ Skill thật đọc từ Acc đang chạy (bấm để ghép/bỏ khỏi Combo):</div>' +
      '<div style="display:flex;flex-wrap:wrap;gap:6px">' +
        items.map((s) => {
          const on = selectedSkillIds.has(Number(s.id));
          const slotTag = s.slot > 0 ? ('[Ô ' + s.slot + '] ') : '';
          const lvTag = s.point > 0 ? (' Lv.' + s.point) : '';
          const cdTag = s.cooldown > 0 ? (' · ' + s.cooldown + 'ms') : '';
          return '<button type="button" class="btn btn-xs ' + (on ? 'btn-emerald' : 'btn-secondary') + ' live-skill-pill" data-skill-id="' + s.id + '">' +
            (on ? '✓ ' : '+ ') + esc(slotTag + (s.name || ('Skill ' + s.id)) + lvTag + cdTag) +
          '</button>';
        }).join('') +
      '</div>';
  }

  function refreshLiveSkillsOnly() {
    const box = document.getElementById('liveLearnedSkillsBox');
    if (!box) return;
    const items = collectLiveAttackSkills();
    const sig = items.map((s) => s.id + ':' + s.slot + ':' + s.point + ':' + s.cooldown).join('|') + '||' + Array.from(selectedSkillIds).sort((a, b) => a - b).join(',');
    if (sig !== lastLiveSkillsSig) renderLiveLearnedSkills();
  }

  function toggleSkillId(sid) {
    if (isNaN(sid) || sid < 0) return;
    if (selectedSkillIds.has(sid)) selectedSkillIds.delete(sid);
    else selectedSkillIds.add(sid);
    const modeEl = document.getElementById('setAttackSkillMode');
    if (modeEl && modeEl.value !== 'slots') {
      modeEl.value = 'slots';
      syncExtraUI();
    }
    syncSkillButtonsVisual();
    renderLiveLearnedSkills();
    if (window.CskbTabSettings && window.CskbTabSettings.markDirty) {
      window.CskbTabSettings.markDirty();
    }
  }

  function syncExtraUI() {
    const modeEl = document.getElementById('setAttackSkillMode');
    const slotsWrap = document.getElementById('attackSlotsWrap');
    if (modeEl && slotsWrap) {
      slotsWrap.style.opacity = modeEl.value === 'slots' ? '1' : '0.55';
    }
    const grapeOn = Boolean(document.getElementById('setAutoEatGrape') && document.getElementById('setAutoEatGrape').checked);
    const gp1 = document.getElementById('grapePctWrap');
    const gp2 = document.getElementById('grapePrefWrap');
    if (gp1) gp1.style.opacity = grapeOn ? '1' : '0.55';
    if (gp2) gp2.style.opacity = grapeOn ? '1' : '0.55';
    const charmOn = Boolean(document.getElementById('setAutoBuyCharm') && document.getElementById('setAutoBuyCharm').checked);
    const cw = document.getElementById('charmConfigWrap');
    if (cw) cw.style.opacity = charmOn ? '1' : '0.55';
    const keyEl = document.getElementById('setCaptchaKey');
    if (keyEl && window.CskbState) {
      keyEl.type = window.CskbState.data.settings.privacy_mode ? 'password' : 'text';
    }
  }

  function fillExtra(c) {
    const val = (id, v) => { const el = document.getElementById(id); if (el) el.value = v; };
    const chk = (id, v) => { const el = document.getElementById(id); if (el) el.checked = Boolean(v); };

    val('setAttackSkillMode', c.attack_skill_mode || 'melee_only');
    val('setAttackSkillSlots', c.attack_skill_slots || '1');
    selectedSkillIds.clear();
    const rawIds = Array.isArray(c.attack_skill_ids) ? c.attack_skill_ids : [0, 2, 4, 17];
    for (let i = 0; i < rawIds.length; i++) {
      const id = Number(rawIds[i]);
      if (!isNaN(id) && id >= 0) selectedSkillIds.add(id);
    }
    syncSkillButtonsVisual();
    renderLiveLearnedSkills();
    chk('setAutoEatGrape', c.auto_eat_grape !== false);
    val('setEatGrapePct', Number(c.eat_grape_stamina_pct) > 0 ? Number(c.eat_grape_stamina_pct) : 20);
    val('setGrapePref', c.grape_preference || 'auto');
    chk('setAutoBuyCharm', Boolean(c.auto_buy_charm));
    val('setCharmDuration', c.charm_duration || '1h');
    const selectedCharms = new Set(Array.isArray(c.charm_item_ids) ? c.charm_item_ids.map(Number) : [213, 214, 219]);
    document.querySelectorAll('.charm-item-chk').forEach((el) => {
      el.checked = selectedCharms.has(parseInt(el.value, 10));
    });
    val('setGameSpeed', Number(c.game_speed) >= 1 ? Number(c.game_speed) : 1.0);
    val('setCharSpeed', Number(c.char_speed) >= 4 ? Number(c.char_speed) : 9);
    chk('setDodgeBossPk', c.dodge_boss_pk !== false);
    chk('setPauseWhenNoMaydo', c.pause_when_no_maydo !== false);
    chk('setAutoAskClanBean', Boolean(c.auto_ask_clan_bean));
    chk('setCaptchaAuto', c.captcha_auto_solve !== false);
    val('setCaptchaKey', c.captcha_api_key || '');
    val('setCaptchaUrl', c.captcha_url || '');
    syncExtraUI();
  }

  function collectExtra() {
    const num = (id, fb) => {
      const el = document.getElementById(id);
      if (!el) return fb;
      const n = parseInt(el.value, 10);
      return isNaN(n) ? fb : n;
    };
    const flt = (id, fb) => {
      const el = document.getElementById(id);
      if (!el) return fb;
      const n = parseFloat(el.value);
      return isNaN(n) ? fb : n;
    };
    const chk = (id) => Boolean(document.getElementById(id) && document.getElementById(id).checked);
    const txt = (id) => (document.getElementById(id) ? document.getElementById(id).value.trim() : '');

    const skillIds = Array.from(selectedSkillIds).filter((id) => !isNaN(id) && id >= 0).sort((a, b) => a - b);
    const charmIds = [];
    document.querySelectorAll('.charm-item-chk:checked').forEach((el) => {
      const id = parseInt(el.value, 10);
      if (!isNaN(id)) charmIds.push(id);
    });

    return {
      attack_skill_mode: txt('setAttackSkillMode') || 'melee_only',
      attack_skill_slots: txt('setAttackSkillSlots') || '1',
      attack_skill_ids: skillIds,
      auto_eat_grape: chk('setAutoEatGrape'),
      eat_grape_stamina_pct: Math.min(95, Math.max(1, num('setEatGrapePct', 20))),
      grape_preference: txt('setGrapePref') || 'auto',
      auto_buy_charm: chk('setAutoBuyCharm'),
      charm_duration: txt('setCharmDuration') || '1h',
      charm_item_ids: charmIds,
      game_speed: Math.min(2, Math.max(1, flt('setGameSpeed', 1.0))),
      char_speed: Math.min(15, Math.max(4, num('setCharSpeed', 9))),
      dodge_boss_pk: chk('setDodgeBossPk'),
      pause_when_no_maydo: chk('setPauseWhenNoMaydo'),
      auto_ask_clan_bean: chk('setAutoAskClanBean'),
      captcha_auto_solve: chk('setCaptchaAuto'),
      captcha_api_key: txt('setCaptchaKey'),
      captcha_url: txt('setCaptchaUrl')
    };
  }

  async function checkCaptchaKey() {
    const btn = document.getElementById('btnCheckCaptchaKey');
    const box = document.getElementById('captchaCheckBox');
    if (!btn || !box) return;

    const apiKey = (document.getElementById('setCaptchaKey').value || '').trim();
    const url = (document.getElementById('setCaptchaUrl').value || '').trim();
    btn.disabled = true;
    box.style.display = 'block';
    box.innerHTML = '<div class="captcha-status captcha-checking">⏳ Đang kiểm tra API Key (không tốn lượt giải)...</div>';

    try {
      const res = await window.CskbApi.checkCaptchaKey({ url, api_key: apiKey });
      const esc = window.CskbState.escapeHtml;
      const cls = res.alive ? 'captcha-alive' : (res.status === 'dead' ? 'captcha-dead' : 'captcha-err');
      const icon = res.alive ? '✅' : (res.status === 'dead' ? '❌' : '⚠️');
      const detail = res.detail ? (' · ' + esc(res.detail)) : '';
      box.innerHTML = '<div class="captcha-status ' + cls + '">' + icon + ' <b>' + esc(res.message || 'Đã kiểm tra') + '</b>' + detail + '</div>';
    } catch (err) {
      const esc = window.CskbState.escapeHtml;
      box.innerHTML = '<div class="captcha-status captcha-err">⚠️ ' + esc(err.message || 'Lỗi kiểm tra Key') + '</div>';
    } finally {
      btn.disabled = false;
    }
  }

  function bindExtraEvents() {
    const btn = document.getElementById('btnCheckCaptchaKey');
    if (btn) btn.addEventListener('click', checkCaptchaKey);
    const wrap = document.getElementById('attackSlotsWrap');
    if (wrap) {
      wrap.addEventListener('click', (e) => {
        const skBtn = e.target.closest('.skill-opt, .live-skill-pill');
        if (skBtn && skBtn.dataset.skillId != null) {
          e.preventDefault();
          toggleSkillId(parseInt(skBtn.dataset.skillId, 10));
          return;
        }
        const preBtn = e.target.closest('.skill-preset-btn');
        if (preBtn && window.CskbState && Array.isArray(window.CskbState.COMBO_PRESETS)) {
          e.preventDefault();
          const p = window.CskbState.COMBO_PRESETS[parseInt(preBtn.dataset.presetIdx, 10)];
          if (p && Array.isArray(p.ids)) {
            selectedSkillIds.clear();
            p.ids.forEach((id) => selectedSkillIds.add(Number(id)));
            const modeEl = document.getElementById('setAttackSkillMode');
            if (modeEl && modeEl.value !== 'slots') { modeEl.value = 'slots'; syncExtraUI(); }
            syncSkillButtonsVisual();
            renderLiveLearnedSkills();
            if (window.CskbTabSettings && window.CskbTabSettings.markDirty) window.CskbTabSettings.markDirty();
          }
          return;
        }
        if (e.target.closest('.skill-preset-clear')) {
          e.preventDefault();
          selectedSkillIds.clear();
          syncSkillButtonsVisual();
          renderLiveLearnedSkills();
          if (window.CskbTabSettings && window.CskbTabSettings.markDirty) window.CskbTabSettings.markDirty();
          return;
        }
        if (e.target.closest('#btnApplySkillsNow')) {
          e.preventDefault();
          if (window.CskbTabSettings && window.CskbTabSettings.saveNow) {
            window.CskbTabSettings.saveNow();
          }
        }
      });
    }
  }

  window.CskbSettingsExtra = {
    combatSafetyFieldsHtml,
    captchaCardHtml,
    syncExtraUI,
    fillExtra,
    collectExtra,
    bindExtraEvents,
    refreshLiveSkillsOnly
  };
})();
