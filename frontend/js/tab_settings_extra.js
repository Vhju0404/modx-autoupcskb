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

  function combatSafetyFieldsHtml() {
    return '<div class="field">' +
        '<label for="setAttackSkillMode">Chế độ Skill đánh quái</label>' +
        '<select class="select" id="setAttackSkillMode">' +
          '<option value="punch_only">Chỉ Đấm (ID 0/2/4 · siêu tiết kiệm MP)</option>' +
          '<option value="melee_only">Đấm + Liên hoàn (0/2/4/9/17)</option>' +
          '<option value="all">Tự động Đấm + Chưởng</option>' +
          '<option value="slots">Theo Ô Skill tự chọn bên cạnh</option>' +
        '</select>' +
      '</div>' +
      '<div class="field" id="attackSlotsWrap">' +
        '<label for="setAttackSkillSlots">Ô Skill đánh (vd: 1 hoặc 1,2)</label>' +
        '<input class="input" id="setAttackSkillSlots" type="text" placeholder="1,2">' +
      '</div>' +
      '<div class="field">' +
        '<label for="setGameSpeed">Tốc độ game (1.0 – 5.0)</label>' +
        '<input class="input" id="setGameSpeed" type="number" step="0.1" min="1" max="5">' +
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

  function syncExtraUI() {
    const modeEl = document.getElementById('setAttackSkillMode');
    const slotsWrap = document.getElementById('attackSlotsWrap');
    if (modeEl && slotsWrap) {
      slotsWrap.style.opacity = modeEl.value === 'slots' ? '1' : '0.55';
    }
    const keyEl = document.getElementById('setCaptchaKey');
    if (keyEl && window.CskbState) {
      keyEl.type = window.CskbState.data.settings.privacy_mode ? 'password' : 'text';
    }
  }

  function fillExtra(c) {
    const val = (id, v) => { const el = document.getElementById(id); if (el) el.value = v; };
    const chk = (id, v) => { const el = document.getElementById(id); if (el) el.checked = Boolean(v); };

    val('setAttackSkillMode', c.attack_skill_mode || 'punch_only');
    val('setAttackSkillSlots', c.attack_skill_slots || '1');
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

    return {
      attack_skill_mode: txt('setAttackSkillMode') || 'punch_only',
      attack_skill_slots: txt('setAttackSkillSlots') || '1',
      game_speed: Math.min(5, Math.max(1, flt('setGameSpeed', 1.0))),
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
  }

  window.CskbSettingsExtra = {
    combatSafetyFieldsHtml,
    captchaCardHtml,
    syncExtraUI,
    fillExtra,
    collectExtra,
    bindExtraEvents
  };
})();
