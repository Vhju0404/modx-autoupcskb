/* MOD X · H TEAM — Auto Up CSKB 24/7 | Bulk Selection Bar & Per-Tab Hot Commands */
(function () {
  'use strict';

  const S = window.CskbState;
  const esc = S.escapeHtml;

  function selectedList() {
    const valid = new Set(S.data.accounts.map((r) => r.account.id));
    const out = [];
    S.data.selectedIds.forEach((id) => {
      if (valid.has(id)) out.push(id);
      else S.data.selectedIds.delete(id);
    });
    return out;
  }

  function renderBulkBar() {
    const el = document.getElementById('accountsBulkBar');
    if (!el) return;
    const ids = selectedList();
    if (ids.length === 0) {
      el.classList.add('hidden');
      el.innerHTML = '';
      return;
    }
    el.classList.remove('hidden');
    el.innerHTML =
      '<div class="bulk-left"><b>Đã chọn ' + ids.length + ' tài khoản</b></div>' +
      '<div class="bulk-actions">' +
        '<button class="btn btn-xs btn-emerald" data-bulk="start" type="button">▶ Chạy</button>' +
        '<button class="btn btn-xs btn-danger" data-bulk="stop" type="button">⏹ Dừng</button>' +
        '<button class="btn btn-xs btn-secondary" data-bulk="pause" type="button">⏸ Tạm dừng</button>' +
        '<button class="btn btn-xs btn-secondary" data-bulk="resume" type="button">▶ Tiếp tục</button>' +
        '<button class="btn btn-xs btn-sky" data-bulk="sync_inventory" type="button">🔄 Đồng bộ kho</button>' +
        '<button class="btn btn-xs btn-secondary" data-bulk="toggle_black_screen" type="button">🖤 Màn đen</button>' +
        '<button class="btn btn-xs btn-secondary" data-bulk="trim_memory" type="button">🧹 Xả RAM</button>' +
        '<button class="btn btn-xs btn-gold" data-bulk="proxy" type="button">🌐 Gán Proxy</button>' +
        '<button class="btn btn-xs btn-danger-outline" data-bulk="delete" type="button">🗑️ Xóa</button>' +
        '<button class="btn btn-xs btn-ghost" data-bulk="clear" type="button">✕ Bỏ chọn</button>' +
      '</div>';
  }

  async function runBulkAction(act) {
    const ids = selectedList();
    if (ids.length === 0) return;

    if (act === 'clear') {
      S.data.selectedIds.clear();
      if (window.CskbTabAccounts) window.CskbTabAccounts.render();
      return;
    }
    if (act === 'proxy') {
      openBulkProxyModal(ids);
      return;
    }
    if (act === 'delete') {
      if (!window.confirm('Xóa ' + ids.length + ' tài khoản đã chọn?')) return;
      try {
        const res = await window.CskbApi.bulkDeleteAccounts({ account_ids: ids });
        S.data.selectedIds.clear();
        window.CskbToast('Đã xóa ' + (res.deleted || 0) + ' tài khoản!', 'success');
        if (window.CskbApp) await window.CskbApp.refreshState();
      } catch (err) { window.CskbToast(err.message || 'Lỗi xóa hàng loạt', 'error'); }
      return;
    }
    if (act === 'start') {
      const goBulk = async (headless) => {
        try {
          const res = await window.CskbApi.startAccounts({ account_ids: ids, headless });
          window.CskbToast('Đang khởi chạy ' + (res.started || 0) + ' tài khoản' + (headless ? ' (ẩn tab)' : ' (hiện tab)') + '...', 'success');
        } catch (err) { window.CskbToast(err.message, 'error'); }
      };
      if (window.CskbApp && window.CskbApp.openRunModePicker) window.CskbApp.openRunModePicker(ids.length + ' tài khoản đã chọn', goBulk);
      else goBulk(Boolean(S.data.settings.headless));
      return;
    }
    if (act === 'stop') {
      try {
        const res = await window.CskbApi.stopAccounts({ account_ids: ids });
        window.CskbToast('Đã dừng ' + (res.stopped || 0) + ' tài khoản!', 'warn');
      } catch (err) { window.CskbToast(err.message, 'error'); }
      return;
    }
    // Hot commands: pause | resume | sync_inventory | toggle_black_screen | trim_memory
    try {
      const res = await window.CskbApi.sendHotCmd({ account_ids: ids, action: act });
      window.CskbToast('Đã gửi lệnh tới ' + (res.sent || 0) + ' tab đang kết nối!', 'info');
    } catch (err) { window.CskbToast(err.message || 'Lỗi gửi lệnh nóng', 'error'); }
  }

  function openBulkProxyModal(ids) {
    const bodyHtml =
      '<p class="text-dim" style="margin-bottom:10px">Gán cùng 1 Proxy cho <b>' + ids.length + ' tài khoản</b> đang chọn.</p>' +
      '<div class="field">' +
        '<label for="bulkProxySel">Chọn Proxy áp dụng</label>' +
        '<select class="select" id="bulkProxySel">' + window.CskbModals.proxyOptionsHtml('home') + '</select>' +
      '</div>';
    const footHtml =
      '<button class="btn btn-secondary" id="btnBulkPrxCancel" type="button">Hủy</button>' +
      '<button class="btn btn-emerald" id="btnBulkPrxSave" type="button">🌐 Áp dụng Proxy</button>';
    window.CskbModals.renderModal('🌐 Gán Proxy Hàng Loạt', bodyHtml, footHtml);

    document.getElementById('btnBulkPrxCancel').addEventListener('click', window.CskbModals.close);
    document.getElementById('btnBulkPrxSave').addEventListener('click', async () => {
      const proxyId = document.getElementById('bulkProxySel').value;
      try {
        const res = await window.CskbApi.bulkUpdateProxy({ account_ids: ids, proxy_id: proxyId });
        window.CskbToast('Đã gán Proxy cho ' + (res.updated || 0) + ' tài khoản!', 'success');
        window.CskbModals.close();
        if (window.CskbApp) await window.CskbApp.refreshState();
      } catch (err) { window.CskbToast(err.message || 'Lỗi gán Proxy', 'error'); }
    });
  }

  function openHotCmdModal(row) {
    const acc = row.account;
    const rt = row.runtime || {};
    const name = acc.char_name || S.maskUser(acc.username);
    const bodyHtml =
      '<p class="text-dim" style="margin-bottom:10px">Lệnh điều khiển trực tiếp cho tab <b>' + esc(name) + '</b> (' + esc(S.getServerShort(acc.server)) + ').</p>' +
      '<div class="form-grid" style="margin-bottom:12px">' +
        '<button class="btn btn-secondary" data-hot="focus" type="button">🎯 Hiện cửa sổ lên trước</button>' +
        '<button class="btn btn-secondary" data-hot="' + (rt.paused ? 'resume' : 'pause') + '" type="button">' + (rt.paused ? '▶ Tiếp tục auto' : '⏸ Tạm dừng auto') + '</button>' +
        '<button class="btn btn-sky" data-hot="sync_inventory" type="button">🔄 Đồng bộ kho ngay</button>' +
        '<button class="btn btn-secondary" data-hot="toggle_black_screen" type="button">🖤 Bật/Tắt màn đen</button>' +
        '<button class="btn btn-secondary" data-hot="toggle_mob_graphics" type="button">👾 Ẩn/Hiện hình quái</button>' +
        '<button class="btn btn-secondary" data-hot="toggle_char_graphics" type="button">👤 Ẩn/Hiện nhân vật</button>' +
        '<button class="btn btn-secondary" data-hot="toggle_inventory_mode" type="button">🎒 Đổi túi ngang/dọc</button>' +
        '<button class="btn btn-secondary" data-hot="trim_memory" type="button">🧹 Xả RAM tab ngay</button>' +
      '</div>' +
      '<div class="cell-inline" style="gap:8px;padding-top:10px;border-top:1px dashed var(--border)">' +
        '<input class="input" id="hotZoneInput" type="number" min="-1" max="99" value="-1" style="width:120px" title="-1 = tự quét khu vắng">' +
        '<button class="btn btn-gold" id="btnHotSwitchZone" type="button">🔀 Đổi khu (-1 = khu vắng)</button>' +
      '</div>';

    const footHtml = '<button class="btn btn-secondary" id="btnHotClose" type="button">Đóng</button>';
    window.CskbModals.renderModal('⚡ Lệnh Nóng Tab Game', bodyHtml, footHtml);

    document.getElementById('btnHotClose').addEventListener('click', window.CskbModals.close);
    document.querySelectorAll('#modalRoot button[data-hot]').forEach((b) => {
      b.addEventListener('click', async () => {
        const act = b.dataset.hot;
        try {
          if (act === 'focus') {
            await window.CskbApi.focusWindow(acc.id);
            window.CskbToast('Đã đưa cửa sổ ' + name + ' lên trước!', 'info');
          } else {
            const res = await window.CskbApi.sendHotCmd({ account_id: acc.id, action: act });
            window.CskbToast(res.sent ? ('Đã gửi lệnh ' + act + '!') : 'Tab chưa nối socket!', res.sent ? 'success' : 'warn');
          }
        } catch (err) { window.CskbToast(err.message || 'Lỗi gửi lệnh', 'error'); }
      });
    });

    document.getElementById('btnHotSwitchZone').addEventListener('click', async () => {
      const z = parseInt(document.getElementById('hotZoneInput').value, 10);
      try {
        const res = await window.CskbApi.sendHotCmd({
          account_id: acc.id,
          action: 'switch_zone',
          extra: { zone_id: isNaN(z) ? -1 : z }
        });
        window.CskbToast(res.sent ? ('Đã gửi lệnh đổi khu ' + (z >= 0 ? ('K' + z) : 'vắng') + '!') : 'Tab chưa nối socket!', res.sent ? 'success' : 'warn');
      } catch (err) { window.CskbToast(err.message || 'Lỗi đổi khu', 'error'); }
    });
  }

  window.CskbAccountsBulk = {
    renderBulkBar,
    runBulkAction,
    openHotCmdModal
  };
})();
