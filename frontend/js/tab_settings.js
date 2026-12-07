/* MOD X · H TEAM — Auto Up CSKB 24/7 | Tab Cài Đặt Riêng (5 Nhóm Rõ Ràng) */
(function () {
  'use strict';

  const S = window.CskbState;
  const esc = S.escapeHtml;
  let initialized = false;
  let isDirty = false;

  function toggleHtml(id, label, desc) {
    return '<div class="toggle-row">' +
      '<div class="toggle-info">' +
        '<span class="toggle-label">' + label + '</span>' +
        (desc ? '<span class="toggle-desc">' + desc + '</span>' : '') +
      '</div>' +
      '<label class="switch"><input type="checkbox" id="' + id + '"><span class="switch-slider"></span></label>' +
    '</div>';
  }

  function mount() {
    const container = document.getElementById('tab-settings');
    if (!container || initialized) return;
    initialized = true;

    const futureMapOpts = S.FUTURE_MAPS.map((m) =>
      '<option value="' + m.id + '">' + m.id + ' · ' + esc(m.name) + '</option>'
    ).join('');

    const meetMapOpts = S.MEET_MAPS.map((m) =>
      '<option value="' + m.id + '">' + esc(m.name) + ' (' + m.id + ')</option>'
    ).join('');

    container.innerHTML =
      '<div class="settings-bar">' +
        '<div>' +
          '<b>⚙️ Cài Đặt Hệ Thống Auto Up CSKB 24/7</b>' +
          '<span class="text-dim" id="settingsDirtyNote" style="margin-left:10px;font-size:12px">Đã đồng bộ mới nhất</span>' +
        '</div>' +
        '<div class="cell-inline">' +
          '<button class="btn btn-secondary" id="btnResetSettings" type="button">↩️ Hủy sửa</button>' +
          '<button class="btn btn-emerald" id="btnSaveSettings" type="button">💾 Lưu &amp; Áp Dụng Ngay</button>' +
        '</div>' +
      '</div>' +

      '<div class="settings-grid" id="settingsForm">' +
        // Nhóm 1: Farm Tương Lai & Máy Dò
        '<div class="card">' +
          '<div class="card-title">' +
            '<span>1. ⚔️ Farm Tương Lai, Phân Khu &amp; TĐLT</span>' +
            '<button class="btn btn-xs btn-sky" id="btnQuickSplitZones" type="button">🔀 Chia khu Acc Up</button>' +
          '</div>' +
          '<div class="form-grid">' +
            '<div class="field">' +
              '<label for="setFarmMap">Map Tương Lai mặc định</label>' +
              '<select class="select" id="setFarmMap">' + futureMapOpts + '</select>' +
            '</div>' +
            '<div class="field">' +
              '<label for="setFarmZoneMode">Phân khu nhiều Acc Up</label>' +
              '<select class="select" id="setFarmZoneMode">' +
                '<option value="auto_split">Tự tách khu vắng — không trùng nhau (Khuyên dùng)</option>' +
                '<option value="fixed">Khu cố định / cho phép chung 1 khu</option>' +
              '</select>' +
            '</div>' +
            '<div class="field field-full" id="farmFixedZoneWrap" style="display:none">' +
              '<label for="setFarmZone">Số khu cố định chung (nhập -1 nếu đặt riêng từng acc)</label>' +
              '<input class="input" id="setFarmZone" type="number" min="-1" max="99">' +
            '</div>' +
            '<div class="field">' +
              '<label for="setMaydoInterval">Chu kỳ bật Máy Dò dự phòng (phút)</label>' +
              '<input class="input" id="setMaydoInterval" type="number" min="5" max="120">' +
            '</div>' +
            '<div class="field">' +
              '<label for="setCheckLag">Tự đăng nhập lại nếu đơ/lag (giây)</label>' +
              '<input class="input" id="setCheckLag" type="number" min="15" max="300">' +
            '</div>' +
            '<div class="field">' +
              '<label for="setEatHp">Ăn đậu khi HP dưới (%)</label>' +
              '<input class="input" id="setEatHp" type="number" min="5" max="95">' +
            '</div>' +
            '<div class="field">' +
              '<label for="setEatMp">Ăn đậu khi MP dưới (%)</label>' +
              '<input class="input" id="setEatMp" type="number" min="5" max="95">' +
            '</div>' +
            '<div class="field field-full">' +
              toggleHtml('setAutoBuyTdlt', 'Tự động mua TĐLT tại Santa (Đảo Kame Map 5)', 'Hết TĐLT tự bay Đảo Kame mua bằng ngọc; thiếu ngọc tự quay về chạy bộ BFS không kẹt') +
            '</div>' +
            '<div class="field" id="tdltTypeWrap">' +
              '<label for="setTdltItemId">Loại TĐLT mua ở Santa</label>' +
              '<select class="select" id="setTdltItemId">' +
                '<option value="521">TĐLT 30 phút (ID 521 · 1 ngọc)</option>' +
                '<option value="1523">TĐLT 5 giờ (ID 1523 · 9 ngọc)</option>' +
                '<option value="1524">TĐLT 1 ngày (ID 1524 · 22 ngọc)</option>' +
              '</select>' +
            '</div>' +
            '<div class="field" id="tdltQtyWrap">' +
              '<label for="setTdltBuyQty">Số lượng TĐLT mua mỗi chuyến</label>' +
              '<input class="input" id="setTdltBuyQty" type="number" min="1" max="50">' +
            '</div>' +
            '<div class="field field-full">' +
              toggleHtml('setUseTdlt', 'Tự bật TĐLT nếu trong túi có', 'Có TĐLT → ẩn animation siêu nhẹ; không có → tự chạy bộ vượt địa hình') +
            '</div>' +
            '<div class="field field-full">' +
              toggleHtml('setLockZone', 'Khóa khu đang đứng', 'Giữ nguyên khu cài đặt, không tự nhảy khu khác') +
            '</div>' +
            '<div class="field field-full">' +
              toggleHtml('setChangeZoneNoMob', 'Tự đổi khu khi hết quái', 'Nhảy khu vắng khác nếu bản đồ không còn quái sống') +
            '</div>' +
            '<div class="field field-full">' +
              toggleHtml('setSkipSuperMob', 'Bỏ qua siêu quái', 'Tránh đánh siêu quái để không tốn đậu & thời gian') +
            '</div>' +
            '<div class="field field-full">' +
              toggleHtml('setAutoGoback', 'Tự quay lại map/khu cũ (Goback)', 'Chết hoặc rớt mạng tự về đúng map Tương Lai') +
            '</div>' +
            (window.CskbSettingsExtra ? window.CskbSettingsExtra.combatSafetyFieldsHtml() : '') +
          '</div>' +
        '</div>' +

        // Nhóm 2 + Nhóm 3 ghép cột phải gọn mắt
        '<div style="display:flex;flex-direction:column;gap:12px">' +
          '<div class="card">' +
            '<div class="card-title"><span>2. 📦 Giao CSKB &amp; Xoay Vòng Acc Chứa</span></div>' +
            '<div class="form-grid">' +
              '<div class="field">' +
                '<label for="setMaxStack">Giới hạn tối đa 1 ô (mặc định 999)</label>' +
                '<input class="input" id="setMaxStack" type="number" min="1" max="9999">' +
                '<span class="field-hint">Tự tính sức chứa Acc Chứa = 2 × số này (Túi + Rương)</span>' +
              '</div>' +
              '<div class="field">' +
                '<label for="setDepositTrigger">Mốc gọi giao CSKB</label>' +
                '<input class="input" id="setDepositTrigger" type="number" min="1" max="9999">' +
                '<span class="field-hint">Acc Up đủ mốc này sẽ gọi Acc Chứa dậy nhận</span>' +
              '</div>' +
              '<div class="field field-full">' +
                toggleHtml('setDepositClean', 'Giao sạch phần dư rồi mới quay về up', 'Nếu Acc Chứa #1 vừa đầy mà Acc Up vẫn còn dư CSKB → gọi tiếp Acc Chứa #2') +
              '</div>' +
            '</div>' +
          '</div>' +

          '<div class="card">' +
            '<div class="card-title">' +
              '<span>3. 🔋 Bơm Máy Dò &amp; Phân Phối</span>' +
              '<button class="btn btn-xs btn-gold" id="btnQuickDistribute" type="button">⚖️ Chia đều Máy Dò</button>' +
            '</div>' +
            '<div class="form-grid">' +
              '<div class="field">' +
                '<label for="setRefillTrigger">Mốc gọi bơm (khi Máy Dò &lt;= X)</label>' +
                '<input class="input" id="setRefillTrigger" type="number" min="0" max="999">' +
                '<span class="field-hint">Mặc định 1: gần cạn sẽ tự gọi Acc Bơm</span>' +
              '</div>' +
              '<div class="field">' +
                '<label for="setDefaultQuota">SL bơm mặc định (nếu acc chưa nhập riêng)</label>' +
                '<input class="input" id="setDefaultQuota" type="number" min="1" max="999">' +
                '<span class="field-hint">Hoặc dùng nút Chia đều để chia theo từng Server</span>' +
              '</div>' +
            '</div>' +
          '</div>' +
        '</div>' +

        // Nhóm 4: Điểm Hẹn Giao Dịch
        '<div class="card">' +
          '<div class="card-title"><span>4. 🤝 Điểm Hẹn Giao Dịch (Tự Tìm Khu Vắng)</span></div>' +
          '<div class="form-grid">' +
            '<div class="field">' +
              '<label for="setMeetMap">Map điểm hẹn</label>' +
              '<select class="select" id="setMeetMap">' + meetMapOpts + '</select>' +
            '</div>' +
            '<div class="field">' +
              '<label for="setMeetZoneMode">Cách chọn khu điểm hẹn</label>' +
              '<select class="select" id="setMeetZoneMode">' +
                '<option value="auto">Tự tìm khu vắng chung (-1)</option>' +
                '<option value="fixed">Chọn khu cố định</option>' +
              '</select>' +
            '</div>' +
            '<div class="field" id="meetFixedZoneWrap" style="display:none">' +
              '<label for="setMeetZoneFixed">Số khu cố định</label>' +
              '<input class="input" id="setMeetZoneFixed" type="number" min="0" max="99" value="0">' +
            '</div>' +
            '<div class="field">' +
              '<label for="setTradeTimeout">Giới hạn chống kẹt phiên GD (giây)</label>' +
              '<input class="input" id="setTradeTimeout" type="number" min="30" max="300">' +
            '</div>' +
            '<div class="field field-full">' +
              toggleHtml('setBatchQueue', 'Gom hàng đợi giao dịch (Batching)', 'Acc Chứa/Bơm xử lý xong hết các Acc Up đang chờ mới cất rương ngủ đông') +
            '</div>' +
            '<div class="field field-full">' +
              toggleHtml('setCombineTrip', 'Gộp chuyến giao CSKB + bơm Máy Dò', 'Làm luôn cả 2 việc trong 1 lần bay ra điểm hẹn, đỡ mất thời gian đi lại') +
            '</div>' +
          '</div>' +
        '</div>' +

        // Nhóm 5: Tối Ưu VPS, Anti-AFK & Telegram
        '<div class="card">' +
          '<div class="card-title"><span>5. 🖥️ Tối Ưu VPS, Anti-AFK &amp; Telegram</span></div>' +
          '<div class="form-grid">' +
            '<div class="field">' +
              '<label for="setAntiAfk">Chống mất kết nối (Anti-AFK)</label>' +
              '<select class="select" id="setAntiAfk">' +
                '<option value="nudge">Nhích nhẹ 1px (Khuyên dùng)</option>' +
                '<option value="jump">Nhảy tại chỗ</option>' +
                '<option value="off">Tắt</option>' +
              '</select>' +
            '</div>' +
            '<div class="field">' +
              '<label for="setFpsLimit">Khóa FPS cửa sổ nền</label>' +
              '<input class="input" id="setFpsLimit" type="number" min="5" max="60">' +
            '</div>' +
            '<div class="field">' +
              '<label for="setStaggerMs">Giãn nhịp mở tab (mili-giây)</label>' +
              '<input class="input" id="setStaggerMs" type="number" min="200" max="15000">' +
            '</div>' +
            '<div class="field">' +
              '<label for="setMaxTabs">Số tab chạy tối đa</label>' +
              '<input class="input" id="setMaxTabs" type="number" min="1" max="100">' +
            '</div>' +
            '<div class="field">' +
              '<label for="setWinW">Rộng cửa sổ (120 – 1600 px)</label>' +
              '<input class="input" id="setWinW" type="number" min="120" max="1600">' +
            '</div>' +
            '<div class="field">' +
              '<label for="setWinH">Cao cửa sổ (90 – 1000 px)</label>' +
              '<input class="input" id="setWinH" type="number" min="90" max="1000">' +
            '</div>' +
            '<div class="field field-full">' +
              '<label>Chọn nhanh kích thước cửa sổ</label>' +
              '<div style="display:flex;flex-wrap:wrap;gap:6px">' +
                (S.SIZE_PRESETS || []).map((p) =>
                  '<button class="btn btn-xs btn-secondary set-size-preset" type="button" data-w="' + p.w + '" data-h="' + p.h + '">📐 ' + esc(p.label) + '</button>'
                ).join('') +
              '</div>' +
            '</div>' +
            '<div class="field field-full">' +
              toggleHtml('setAutoArrange', '🧩 Tự động sắp xếp cửa sổ dạng lưới', 'Khi mở tab, tắt tab hoặc đổi kích thước sẽ tự xếp gọn các cửa sổ game') +
            '</div>' +
            '<div class="field field-full">' +
              '<label for="setEcoMode">Chế độ đồ họa tab hiện (.NET 10 Win32)</label>' +
              '<select class="select" id="setEcoMode">' +
                '<option value="maponly">Chỉ vẽ Map + Quái/Nhân vật (Siêu nhẹ ~13MB · Mặc định)</option>' +
                '<option value="lite">Nhẹ (Ẩn hiệu ứng thừa &amp; tắt âm thanh)</option>' +
                '<option value="full">Đầy đủ đồ họa gốc</option>' +
                '<option value="blackout">Màn hình đen (chỉ vẽ HUD trạng thái)</option>' +
              '</select>' +
            '</div>' +
            '<div class="field field-full">' +
              '<label for="setGameExe">Đường dẫn file game</label>' +
              '<input class="input" id="setGameExe" type="text">' +
            '</div>' +
            '<div class="field field-full">' +
              toggleHtml('setHeadless', 'Chạy ẩn 0% GPU (Headless)', 'Tắt đồ họa hoàn toàn cho VPS không card rời') +
            '</div>' +
            '<div class="field field-full">' +
              toggleHtml('setBlackScreen', 'Bật màn hình đen tiết kiệm CPU', 'Giảm tải vẽ hình cho các tab đang mở cửa sổ') +
            '</div>' +
            '<div class="field field-full">' +
              toggleHtml('setTgEnabled', 'Bật thông báo qua Telegram', 'Báo khi đầy Acc Chứa, cạn Acc Bơm hoặc gặp sự cố') +
            '</div>' +
            '<div class="field">' +
              '<label for="setTgToken">Mã Bot Telegram (Token)</label>' +
              '<input class="input" id="setTgToken" type="password" placeholder="123456:ABC-DEF...">' +
            '</div>' +
            '<div class="field">' +
              '<label for="setTgChatId">ID Chat / Nhóm nhận tin</label>' +
              '<input class="input" id="setTgChatId" type="text" placeholder="-100123456789">' +
            '</div>' +
            '<div class="field field-full" style="align-items:flex-end">' +
              '<button class="btn btn-sky" id="btnTestTelegram" type="button">📨 Gửi tin thử Telegram</button>' +
            '</div>' +
          '</div>' +
        '</div>' +
        (window.CskbSettingsExtra ? window.CskbSettingsExtra.captchaCardHtml() : '') +
      '</div>';

    document.getElementById('settingsForm').addEventListener('input', markDirty);
    document.getElementById('settingsForm').addEventListener('change', (e) => {
      if (e.target.id === 'setMeetZoneMode') syncMeetZoneUI();
      if (e.target.id === 'setFarmZoneMode') syncFarmZoneUI();
      if (e.target.id === 'setAutoBuyTdlt') syncTdltBuyUI();
      if (e.target.id === 'setBlackScreen') {
        const ecoEl = document.getElementById('setEcoMode');
        if (ecoEl) ecoEl.value = e.target.checked ? 'blackout' : (ecoEl.value === 'blackout' ? 'maponly' : ecoEl.value);
      }
      if (e.target.id === 'setEcoMode') {
        const bsEl = document.getElementById('setBlackScreen');
        if (bsEl) bsEl.checked = e.target.value === 'blackout';
      }
      if ((e.target.id === 'setAttackSkillMode' || e.target.id === 'setAutoEatGrape' || e.target.id === 'setAutoBuyCharm') && window.CskbSettingsExtra) window.CskbSettingsExtra.syncExtraUI();
      markDirty();
    });
    container.querySelectorAll('.set-size-preset').forEach((btn) => {
      btn.addEventListener('click', () => {
        const wEl = document.getElementById('setWinW');
        const hEl = document.getElementById('setWinH');
        if (wEl) wEl.value = btn.dataset.w;
        if (hEl) hEl.value = btn.dataset.h;
        markDirty();
      });
    });
    if (window.CskbSettingsExtra) window.CskbSettingsExtra.bindExtraEvents();

    document.getElementById('btnQuickSplitZones').addEventListener('click', () => {
      window.CskbModals.openDistributeZonesModal('all');
    });
    document.getElementById('btnQuickDistribute').addEventListener('click', () => {
      window.CskbModals.openDistributeModal();
    });
    document.getElementById('btnResetSettings').addEventListener('click', () => {
      isDirty = false;
      fillForm(S.data.settings);
      updateDirtyLabel();
    });
    document.getElementById('btnSaveSettings').addEventListener('click', saveForm);
    document.getElementById('btnTestTelegram').addEventListener('click', testTelegram);
  }

  function syncMeetZoneUI() {
    const mode = document.getElementById('setMeetZoneMode').value;
    document.getElementById('meetFixedZoneWrap').style.display = mode === 'fixed' ? 'flex' : 'none';
  }

  function syncFarmZoneUI() {
    const mode = document.getElementById('setFarmZoneMode').value;
    document.getElementById('farmFixedZoneWrap').style.display = mode === 'fixed' ? 'flex' : 'none';
  }

  function syncTdltBuyUI() {
    const on = document.getElementById('setAutoBuyTdlt').checked;
    document.getElementById('tdltTypeWrap').style.opacity = on ? '1' : '0.55';
    document.getElementById('tdltQtyWrap').style.opacity = on ? '1' : '0.55';
  }

  function markDirty() {
    isDirty = true;
    updateDirtyLabel();
  }

  function updateDirtyLabel() {
    const el = document.getElementById('settingsDirtyNote');
    if (!el) return;
    el.innerHTML = isDirty
      ? '<span class="text-gold">● Có thay đổi chưa lưu</span>'
      : '<span class="text-green">✓ Đã lưu &amp; áp dụng</span>';
  }

  function fillForm(cfg) {
    const c = Object.assign({}, S.DEFAULT_SETTINGS, cfg || {});
    const val = (id, v) => { const el = document.getElementById(id); if (el) el.value = v; };
    const chk = (id, v) => { const el = document.getElementById(id); if (el) el.checked = Boolean(v); };

    val('setFarmMap', c.farm_map_id);
    val('setFarmZoneMode', c.farm_zone_mode === 'fixed' ? 'fixed' : 'auto_split');
    val('setFarmZone', c.farm_zone_id);
    syncFarmZoneUI();
    val('setMaydoInterval', c.maydo_interval_min);
    val('setCheckLag', c.check_lag_sec);
    val('setEatHp', c.eat_bean_hp_pct);
    val('setEatMp', c.eat_bean_mp_pct);
    chk('setAutoBuyTdlt', c.auto_buy_tdlt);
    val('setTdltItemId', c.tdlt_item_id || 521);
    val('setTdltBuyQty', c.tdlt_buy_qty || 1);
    syncTdltBuyUI();
    chk('setLockZone', c.lock_zone);
    chk('setChangeZoneNoMob', c.change_zone_no_mob);
    chk('setSkipSuperMob', c.skip_super_mob);
    chk('setAutoGoback', c.auto_goback);
    chk('setUseTdlt', c.use_tdlt_if_have);

    val('setMaxStack', c.max_stack);
    val('setDepositTrigger', c.cskb_deposit_trigger);
    chk('setDepositClean', c.deposit_clean_remainder);
    val('setRefillTrigger', c.maydo_refill_trigger);
    val('setDefaultQuota', c.maydo_default_quota);

    val('setMeetMap', c.meet_map_id);
    if (Number(c.meet_zone_id) >= 0) {
      val('setMeetZoneMode', 'fixed');
      val('setMeetZoneFixed', c.meet_zone_id);
    } else {
      val('setMeetZoneMode', 'auto');
      val('setMeetZoneFixed', 0);
    }
    syncMeetZoneUI();
    val('setTradeTimeout', c.trade_timeout_sec);
    chk('setBatchQueue', c.batch_trade_queue);
    chk('setCombineTrip', c.combine_cskb_and_maydo_trip);

    val('setAntiAfk', c.anti_afk_mode || 'nudge');
    val('setFpsLimit', c.fps_limit);
    val('setStaggerMs', c.stagger_ms);
    val('setMaxTabs', c.max_tabs || 20);
    val('setWinW', c.window_width || 380);
    val('setWinH', c.window_height || 240);
    chk('setAutoArrange', c.auto_arrange_windows !== false);
    val('setEcoMode', c.black_screen ? 'blackout' : (c.eco_mode || 'maponly'));
    val('setGameExe', c.game_exe_path || 'game\\NroClient250.exe');
    chk('setHeadless', c.headless);
    chk('setBlackScreen', c.black_screen);
    chk('setTgEnabled', c.telegram_enabled);
    val('setTgToken', c.telegram_token || '');
    val('setTgChatId', c.telegram_chat_id || '');
    if (window.CskbSettingsExtra) window.CskbSettingsExtra.fillExtra(c);
  }

  function collectForm() {
    const num = (id, fb) => {
      const n = parseInt(document.getElementById(id).value, 10);
      return isNaN(n) ? fb : n;
    };
    const chk = (id) => Boolean(document.getElementById(id).checked);
    const meetMode = document.getElementById('setMeetZoneMode').value;
    const farmZoneMode = document.getElementById('setFarmZoneMode').value;

    return Object.assign({}, S.data.settings, {
      farm_map_id: num('setFarmMap', 92),
      farm_zone_mode: farmZoneMode === 'fixed' ? 'fixed' : 'auto_split',
      farm_zone_id: farmZoneMode === 'fixed' ? num('setFarmZone', -1) : -1,
      maydo_interval_min: Math.max(5, num('setMaydoInterval', 35)),
      check_lag_sec: Math.max(15, num('setCheckLag', 45)),
      eat_bean_hp_pct: Math.min(95, Math.max(5, num('setEatHp', 25))),
      eat_bean_mp_pct: Math.min(95, Math.max(5, num('setEatMp', 20))),
      auto_buy_tdlt: chk('setAutoBuyTdlt'),
      tdlt_item_id: num('setTdltItemId', 521),
      tdlt_buy_qty: Math.min(50, Math.max(1, num('setTdltBuyQty', 1))),
      lock_zone: chk('setLockZone'),
      change_zone_no_mob: chk('setChangeZoneNoMob'),
      skip_super_mob: chk('setSkipSuperMob'),
      auto_goback: chk('setAutoGoback'),
      use_tdlt_if_have: chk('setUseTdlt'),
      max_stack: Math.max(1, num('setMaxStack', 999)),
      cskb_deposit_trigger: Math.max(1, num('setDepositTrigger', 999)),
      deposit_clean_remainder: chk('setDepositClean'),
      maydo_refill_trigger: Math.max(0, num('setRefillTrigger', 1)),
      maydo_default_quota: Math.max(1, num('setDefaultQuota', 200)),
      meet_map_id: num('setMeetMap', 5),
      meet_zone_id: meetMode === 'fixed' ? Math.max(0, num('setMeetZoneFixed', 0)) : -1,
      trade_timeout_sec: Math.max(30, num('setTradeTimeout', 100)),
      batch_trade_queue: chk('setBatchQueue'),
      combine_cskb_and_maydo_trip: chk('setCombineTrip'),
      anti_afk_mode: document.getElementById('setAntiAfk').value,
      fps_limit: Math.max(5, num('setFpsLimit', 20)),
      stagger_ms: Math.max(200, num('setStaggerMs', 1500)),
      max_tabs: Math.max(1, num('setMaxTabs', 20)),
      window_width: Math.min(1600, Math.max(120, num('setWinW', 380))),
      window_height: Math.min(1000, Math.max(90, num('setWinH', 240))),
      auto_arrange_windows: chk('setAutoArrange'),
      eco_mode: document.getElementById('setEcoMode') ? document.getElementById('setEcoMode').value : 'maponly',
      game_exe_path: document.getElementById('setGameExe').value.trim() || 'game\\NroClient250.exe',
      headless: chk('setHeadless'),
      black_screen: chk('setBlackScreen') || (document.getElementById('setEcoMode') && document.getElementById('setEcoMode').value === 'blackout'),
      telegram_enabled: chk('setTgEnabled'),
      telegram_token: document.getElementById('setTgToken').value.trim(),
      telegram_chat_id: document.getElementById('setTgChatId').value.trim()
    }, window.CskbSettingsExtra ? window.CskbSettingsExtra.collectExtra() : {});
  }

  async function saveForm() {
    const btn = document.getElementById('btnSaveSettings');
    btn.disabled = true;
    try {
      const saved = await window.CskbApi.saveSettings(collectForm());
      S.data.settings = Object.assign({}, S.DEFAULT_SETTINGS, saved || {});
      isDirty = false;
      fillForm(S.data.settings);
      updateDirtyLabel();
      window.CskbToast('Đã lưu cài đặt và đồng bộ xuống các tab đang chạy!', 'success');
      if (window.CskbApp) window.CskbApp.renderAll();
    } catch (err) {
      window.CskbToast(err.message || 'Lỗi lưu cài đặt', 'error');
    } finally {
      btn.disabled = false;
    }
  }

  async function testTelegram() {
    const btn = document.getElementById('btnTestTelegram');
    btn.disabled = true;
    try {
      await window.CskbApi.testTelegram({
        telegram_token: document.getElementById('setTgToken').value.trim(),
        telegram_chat_id: document.getElementById('setTgChatId').value.trim()
      });
      window.CskbToast('Đã gửi tin nhắn thử tới Telegram!', 'success');
    } catch (err) {
      window.CskbToast(err.message || 'Gửi Telegram thất bại', 'error');
    } finally {
      btn.disabled = false;
    }
  }

  function render(forceReload) {
    mount();
    if (!isDirty || forceReload) {
      fillForm(S.data.settings);
      isDirty = false;
      updateDirtyLabel();
    }
  }

  window.CskbTabSettings = { render, markDirty, saveNow: saveForm };
})();
