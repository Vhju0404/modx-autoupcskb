/* MOD X · H TEAM — Auto Up CSKB 24/7 | Quick Window Size & EcoMode Modal */
(function () {
  'use strict';

  const S = window.CskbState;
  const esc = S.escapeHtml;

  function openWindowSizeModal() {
    if (!window.CskbModals || !window.CskbModals.renderModal) return;
    const cfg = Object.assign({}, S.DEFAULT_SETTINGS, S.data.settings || {});
    const curW = Math.max(120, Number(cfg.window_width) || 380);
    const curH = Math.max(90, Number(cfg.window_height) || 240);
    const curEco = cfg.eco_mode || (cfg.black_screen ? 'blackout' : 'maponly');
    const curAutoArrange = cfg.auto_arrange_windows !== false;

    const presetsHtml = (S.SIZE_PRESETS || []).map((p) => {
      const active = p.w === curW && p.h === curH;
      return '<button class="btn ' + (active ? 'btn-emerald' : 'btn-secondary') + ' size-preset-btn" type="button" data-w="' + p.w + '" data-h="' + p.h + '" style="display:flex;flex-direction:column;align-items:flex-start;gap:2px;padding:8px 10px;height:auto;text-align:left">' +
        '<b>' + esc(p.label) + '</b>' +
        '<span style="font-size:11px;font-weight:400;opacity:0.85">' + esc(p.hint) + '</span>' +
      '</button>';
    }).join('');

    const bodyHtml =
      '<div style="display:grid;grid-template-columns:repeat(auto-fill,minmax(135px,1fr));gap:7px;margin-bottom:12px">' + presetsHtml + '</div>' +
      '<div class="form-grid">' +
        '<div class="field">' +
          '<label for="modalWinW">Rộng cửa sổ (120 – 1600 px)</label>' +
          '<input class="input" id="modalWinW" type="number" min="120" max="1600" value="' + curW + '">' +
        '</div>' +
        '<div class="field">' +
          '<label for="modalWinH">Cao cửa sổ (90 – 1000 px)</label>' +
          '<input class="input" id="modalWinH" type="number" min="90" max="1000" value="' + curH + '">' +
        '</div>' +
        '<div class="field field-full">' +
          '<label for="modalEcoMode">Chế độ đồ họa tab hiện (.NET 10 Win32)</label>' +
          '<select class="select" id="modalEcoMode">' +
            '<option value="maponly"' + (curEco === 'maponly' ? ' selected' : '') + '>Siêu nhẹ chỉ vẽ Map + Quái/Nhân vật (~13MB RAM · Mặc định)</option>' +
            '<option value="lite"' + (curEco === 'lite' ? ' selected' : '') + '>Nhẹ (Tắt hiệu ứng skill thừa &amp; âm thanh)</option>' +
            '<option value="full"' + (curEco === 'full' ? ' selected' : '') + '>Đầy đủ đồ họa gốc</option>' +
            '<option value="blackout"' + (curEco === 'blackout' ? ' selected' : '') + '>Màn hình đen (chỉ hiện HUD trạng thái)</option>' +
          '</select>' +
        '</div>' +
        '<div class="field field-full">' +
          '<div class="toggle-row">' +
            '<div class="toggle-info">' +
              '<span class="toggle-label">🧩 Tự động sắp xếp cửa sổ dạng lưới</span>' +
              '<span class="toggle-desc">Mở thêm tab, tắt tab hoặc đổi size là tự xếp gọn đều toàn màn hình</span>' +
            '</div>' +
            '<label class="switch"><input type="checkbox" id="modalAutoArrange"' + (curAutoArrange ? ' checked' : '') + '><span class="switch-slider"></span></label>' +
          '</div>' +
        '</div>' +
      '</div>' +
      '<p class="field-hint" style="margin-top:8px">Thu nhỏ tới 120×90 vẫn giữ nguyên tỉ lệ chữ/nút trong game, áp dụng ngay xuống các tab đang mở.</p>';

    const footHtml =
      '<button class="btn btn-secondary" id="btnSizeCancel" type="button">Đóng</button>' +
      '<button class="btn btn-emerald" id="btnSizeApply" type="button">💾 Lưu &amp; Đổi Size Ngay</button>';

    window.CskbModals.renderModal('📐 Kích Thước Cửa Sổ &amp; Đồ Họa', bodyHtml, footHtml);

    const wEl = document.getElementById('modalWinW');
    const hEl = document.getElementById('modalWinH');
    document.querySelectorAll('.size-preset-btn').forEach((btn) => {
      btn.addEventListener('click', () => {
        wEl.value = btn.dataset.w;
        hEl.value = btn.dataset.h;
        document.querySelectorAll('.size-preset-btn').forEach((b) => {
          const hit = b === btn;
          b.classList.toggle('btn-emerald', hit);
          b.classList.toggle('btn-secondary', !hit);
        });
      });
    });

    document.getElementById('btnSizeCancel').addEventListener('click', window.CskbModals.close);
    document.getElementById('btnSizeApply').addEventListener('click', async () => {
      const w = Math.min(1600, Math.max(120, parseInt(wEl.value, 10) || 380));
      const h = Math.min(1000, Math.max(90, parseInt(hEl.value, 10) || 240));
      const eco = document.getElementById('modalEcoMode').value || 'maponly';
      const autoArr = Boolean(document.getElementById('modalAutoArrange') && document.getElementById('modalAutoArrange').checked);
      const applyBtn = document.getElementById('btnSizeApply');
      applyBtn.disabled = true;
      try {
        const nextCfg = Object.assign({}, S.data.settings, {
          window_width: w,
          window_height: h,
          auto_arrange_windows: autoArr,
          eco_mode: eco,
          black_screen: eco === 'blackout'
        });
        const saved = await window.CskbApi.saveSettings(nextCfg);
        S.data.settings = Object.assign({}, S.DEFAULT_SETTINGS, saved || nextCfg);
        await window.CskbApi.arrangeWindows().catch(() => {});
        window.CskbToast('Đã đổi cửa sổ sang ' + w + '×' + h + ' (' + eco + ')!', 'success');
        window.CskbModals.close();
        if (window.CskbApp) window.CskbApp.renderAll();
        if (S.data.activeTab === 'settings' && window.CskbTabSettings) window.CskbTabSettings.render(true);
      } catch (err) {
        window.CskbToast(err.message || 'Lỗi đổi kích thước cửa sổ', 'error');
        applyBtn.disabled = false;
      }
    });
  }

  if (window.CskbModals) {
    window.CskbModals.openWindowSizeModal = openWindowSizeModal;
  }
})();
