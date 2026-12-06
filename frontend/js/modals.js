/* MOD X · H TEAM — Auto Up CSKB 24/7 | Modals (Shell, Thêm/Sửa Acc, Nhập loạt, Reset kho) */
(function () {
  'use strict';

  const S = window.CskbState;
  const esc = S.escapeHtml;

  function root() {
    return document.getElementById('modalRoot');
  }

  function closeModal() {
    const el = root();
    if (el) el.innerHTML = '';
  }

  function renderModal(title, bodyHtml, footHtml) {
    const el = root();
    if (!el) return;
    el.innerHTML =
      '<div class="modal-backdrop" id="modalBackdrop">' +
        '<div class="modal-dialog" role="dialog" aria-modal="true">' +
          '<div class="modal-head">' +
            '<div class="modal-title">' + title + '</div>' +
            '<button class="modal-close" id="btnModalClose" type="button" title="Đóng">&times;</button>' +
          '</div>' +
          '<div class="modal-body">' + bodyHtml + '</div>' +
          '<div class="modal-foot">' + footHtml + '</div>' +
        '</div>' +
      '</div>';

    document.getElementById('btnModalClose').addEventListener('click', closeModal);
    document.getElementById('modalBackdrop').addEventListener('click', (e) => {
      if (e.target.id === 'modalBackdrop') closeModal();
    });
  }

  function serverOptionsHtml(selectedId, includeAll) {
    let html = includeAll
      ? '<option value="__ALL__"' + (selectedId === '__ALL__' ? ' selected' : '') + '>Tất cả Server đang có</option>'
      : '';
    S.data.servers.forEach((sv) => {
      html += '<option value="' + esc(sv.id) + '"' + (sv.id === selectedId ? ' selected' : '') + '>' + esc(sv.name) + '</option>';
    });
    return html;
  }

  function proxyOptionsHtml(selectedId) {
    const opts = [
      { id: 'home', label: 'Mạng nhà (Không dùng Proxy)' },
      { id: 'auto', label: 'Tự chọn Proxy đang sống' },
      { id: 'custom', label: 'Nhập Proxy riêng bên dưới' }
    ];
    let html = opts.map((o) =>
      '<option value="' + o.id + '"' + (selectedId === o.id ? ' selected' : '') + '>' + o.label + '</option>'
    ).join('');
    S.data.proxies.forEach((p) => {
      const tag = p.status === 'live' ? '🟢 ' : (p.status === 'die' ? '🔴 ' : '⚪ ');
      html += '<option value="' + esc(p.id) + '"' + (selectedId === p.id ? ' selected' : '') + '>' +
        tag + esc((p.type || 'http').toUpperCase() + ' · ' + p.host + ':' + p.port) + '</option>';
    });
    return html;
  }

  // Modal Thêm / Sửa Tài Khoản
  function openAccountModal(row) {
    const isEdit = Boolean(row && row.account);
    const acc = isEdit ? row.account : {
      role: S.data.filters.role !== 'all' ? S.data.filters.role : 'farmer',
      server: S.data.filters.server !== 'all' ? S.data.filters.server : 'sv1',
      proxy_id: 'home',
      custom_proxy: '',
      enabled: true,
      maydo_quota: 0,
      farm_map_id: -1,
      farm_zone_id: -1,
      manual_maydo_stock: -1,
      note: ''
    };

    const mapOpts = '<option value="-1"' + ((acc.farm_map_id == null || acc.farm_map_id < 0) ? ' selected' : '') +
      '>Theo cài đặt chung (' + esc(S.getMapName(S.data.settings.farm_map_id)) + ')</option>' +
      S.FUTURE_MAPS.map((m) =>
        '<option value="' + m.id + '"' + (Number(acc.farm_map_id) === m.id ? ' selected' : '') + '>' + m.id + ' · ' + esc(m.name) + '</option>'
      ).join('');

    const bodyHtml =
      '<div class="form-grid">' +
        '<div class="field">' +
          '<label for="accRole">Vai trò tài khoản</label>' +
          '<select class="select" id="accRole">' +
            '<option value="farmer"' + (acc.role === 'farmer' ? ' selected' : '') + '>⚔️ Acc Up (Farm CSKB 24/7)</option>' +
            '<option value="storage"' + (acc.role === 'storage' ? ' selected' : '') + '>📦 Acc Chứa (Ngủ đông giữ CSKB)</option>' +
            '<option value="supplier"' + (acc.role === 'supplier' ? ' selected' : '') + '>🔋 Acc Bơm (Ngủ đông bơm Máy Dò)</option>' +
          '</select>' +
        '</div>' +
        '<div class="field">' +
          '<label for="accServer">Server</label>' +
          '<select class="select" id="accServer">' + serverOptionsHtml(acc.server || 'sv1', false) + '</select>' +
        '</div>' +
        '<div class="field">' +
          '<label for="accUser">Tài khoản đăng nhập</label>' +
          '<input class="input" id="accUser" value="' + esc(acc.username || '') + '" placeholder="Nhập tài khoản...">' +
        '</div>' +
        '<div class="field">' +
          '<label for="accPass">Mật khẩu</label>' +
          '<input class="input" id="accPass" type="password" placeholder="' + (isEdit ? 'Để trống nếu giữ mật khẩu cũ' : 'Nhập mật khẩu...') + '">' +
        '</div>' +
        '<div class="field">' +
          '<label for="accProxy">Proxy kết nối</label>' +
          '<select class="select" id="accProxy">' + proxyOptionsHtml(acc.proxy_id || 'home') + '</select>' +
        '</div>' +
        '<div class="field" id="accCustomProxyWrap" style="display:none">' +
          '<label for="accCustomProxy">Proxy nhập tay (ip:port:user:pass)</label>' +
          '<input class="input" id="accCustomProxy" value="' + esc(acc.custom_proxy || '') + '" placeholder="1.2.3.4:8080:user:pass">' +
        '</div>' +
        '<div class="field">' +
          '<label for="accNote">Ghi chú / Nhãn</label>' +
          '<input class="input" id="accNote" value="' + esc(acc.note || '') + '" placeholder="VD: Kho chính SV1">' +
        '</div>' +
        '<div class="field farmer-only">' +
          '<label for="accQuota">SL bơm Máy Dò riêng (0 = mặc định)</label>' +
          '<input class="input" id="accQuota" type="number" min="0" max="999" value="' + (Number(acc.maydo_quota) || 0) + '">' +
        '</div>' +
        '<div class="field farmer-only">' +
          '<label for="accMap">Map Tương Lai riêng</label>' +
          '<select class="select" id="accMap">' + mapOpts + '</select>' +
        '</div>' +
        '<div class="field farmer-only">' +
          '<label for="accZone">Khu riêng (-1 = theo cài đặt chung)</label>' +
          '<input class="input" id="accZone" type="number" min="-1" max="99" value="' + (acc.farm_zone_id != null ? acc.farm_zone_id : -1) + '">' +
        '</div>' +
        '<div class="field supplier-only">' +
          '<label for="accManualMaydo">Tồn Máy Dò dự kiến (-1 = chưa nhập)</label>' +
          '<input class="input" id="accManualMaydo" type="number" min="-1" value="' + (acc.manual_maydo_stock != null ? acc.manual_maydo_stock : -1) + '">' +
          '<span class="field-hint">Giúp hiển thị và Chia đều Máy Dò ngay cả trước lần đăng nhập đầu</span>' +
        '</div>' +
      '</div>' +
      '<div class="toggle-row">' +
        '<div class="toggle-info"><span class="toggle-label">Cho phép tham gia chạy tự động</span><span class="toggle-desc">Tắt nếu muốn tạm nghỉ tài khoản này</span></div>' +
        '<label class="switch"><input type="checkbox" id="accEnabled"' + (acc.enabled !== false ? ' checked' : '') + '><span class="switch-slider"></span></label>' +
      '</div>';

    const footHtml =
      '<button class="btn btn-secondary" id="btnAccCancel" type="button">Hủy</button>' +
      '<button class="btn btn-emerald" id="btnAccSave" type="button">' + (isEdit ? '💾 Lưu thay đổi' : '➕ Thêm tài khoản') + '</button>';

    renderModal(isEdit ? '✏️ Sửa Tài Khoản' : '➕ Thêm Tài Khoản Mới', bodyHtml, footHtml);

    const roleSel = document.getElementById('accRole');
    const proxySel = document.getElementById('accProxy');

    function syncVisibility() {
      const r = roleSel.value;
      document.querySelectorAll('.farmer-only').forEach((el) => { el.style.display = r === 'farmer' ? 'flex' : 'none'; });
      document.querySelectorAll('.supplier-only').forEach((el) => { el.style.display = r === 'supplier' ? 'flex' : 'none'; });
      document.getElementById('accCustomProxyWrap').style.display = proxySel.value === 'custom' ? 'flex' : 'none';
    }

    roleSel.addEventListener('change', syncVisibility);
    proxySel.addEventListener('change', syncVisibility);
    syncVisibility();

    document.getElementById('btnAccCancel').addEventListener('click', closeModal);
    document.getElementById('btnAccSave').addEventListener('click', async () => {
      const username = document.getElementById('accUser').value.trim();
      const password = document.getElementById('accPass').value;
      if (!username) return window.CskbToast('Vui lòng nhập tài khoản đăng nhập!', 'warn');
      if (!isEdit && !password) return window.CskbToast('Vui lòng nhập mật khẩu cho tài khoản mới!', 'warn');

      const patch = {
        username,
        password,
        role: roleSel.value,
        server: document.getElementById('accServer').value,
        proxy_id: proxySel.value,
        custom_proxy: document.getElementById('accCustomProxy').value.trim(),
        note: document.getElementById('accNote').value.trim(),
        enabled: document.getElementById('accEnabled').checked,
        maydo_quota: Math.max(0, parseInt(document.getElementById('accQuota').value, 10) || 0),
        farm_map_id: parseInt(document.getElementById('accMap').value, 10),
        farm_zone_id: parseInt(document.getElementById('accZone').value, 10),
        manual_maydo_stock: parseInt(document.getElementById('accManualMaydo').value, 10)
      };
      if (isNaN(patch.farm_map_id)) patch.farm_map_id = -1;
      if (isNaN(patch.farm_zone_id)) patch.farm_zone_id = -1;
      if (isNaN(patch.manual_maydo_stock)) patch.manual_maydo_stock = -1;

      const payload = S.buildAccountPayload(isEdit ? row.account : null, patch);
      const btn = document.getElementById('btnAccSave');
      btn.disabled = true;
      try {
        const saved = isEdit
          ? await window.CskbApi.updateAccount(row.account.id, payload)
          : await window.CskbApi.createAccount(payload);
        if (saved && saved.account) S.upsertAccountRow(saved);
        window.CskbToast(isEdit ? 'Đã lưu thông tin tài khoản!' : 'Đã thêm tài khoản mới!', 'success');
        closeModal();
        if (window.CskbApp) window.CskbApp.renderAll();
      } catch (err) {
        window.CskbToast(err.message || 'Lỗi lưu tài khoản', 'error');
        btn.disabled = false;
      }
    });
  }

  // Modal Nhập Hàng Loạt
  function openImportModal() {
    const defRole = S.data.filters.role !== 'all' ? S.data.filters.role : 'farmer';
    const defSv = S.data.filters.server !== 'all' ? S.data.filters.server : 'sv1';

    const bodyHtml =
      '<div class="form-grid">' +
        '<div class="field">' +
          '<label for="impRole">Vai trò áp dụng</label>' +
          '<select class="select" id="impRole">' +
            '<option value="farmer"' + (defRole === 'farmer' ? ' selected' : '') + '>⚔️ Acc Up</option>' +
            '<option value="storage"' + (defRole === 'storage' ? ' selected' : '') + '>📦 Acc Chứa</option>' +
            '<option value="supplier"' + (defRole === 'supplier' ? ' selected' : '') + '>🔋 Acc Bơm</option>' +
          '</select>' +
        '</div>' +
        '<div class="field">' +
          '<label for="impServer">Server</label>' +
          '<select class="select" id="impServer">' + serverOptionsHtml(defSv, false) + '</select>' +
        '</div>' +
        '<div class="field field-full">' +
          '<label for="impProxy">Proxy mặc định</label>' +
          '<select class="select" id="impProxy">' + proxyOptionsHtml('home') + '</select>' +
        '</div>' +
        '<div class="field field-full">' +
          '<label for="impLines">Danh sách tài khoản (mỗi dòng 1 acc: taikhoan|matkhau)</label>' +
          '<textarea class="textarea" id="impLines" rows="7" placeholder="acc01|matkhau1&#10;acc02:matkhau2&#10;acc03;matkhau3"></textarea>' +
          '<span class="field-hint" id="impCountHint">Hỗ trợ dấu ngăn cách: |  :  ;  hoặc Tab</span>' +
        '</div>' +
      '</div>';

    const footHtml =
      '<button class="btn btn-secondary" id="btnImpCancel" type="button">Hủy</button>' +
      '<button class="btn btn-emerald" id="btnImpSubmit" type="button">📥 Nhập danh sách</button>';

    renderModal('📥 Nhập Tài Khoản Hàng Loạt', bodyHtml, footHtml);

    const ta = document.getElementById('impLines');
    const hint = document.getElementById('impCountHint');
    ta.addEventListener('input', () => {
      const valid = ta.value.split(/\r?\n/).filter((l) => l.trim().length > 0).length;
      hint.textContent = 'Phát hiện ' + valid + ' dòng tài khoản (hỗ trợ | : ; hoặc Tab)';
    });

    document.getElementById('btnImpCancel').addEventListener('click', closeModal);
    document.getElementById('btnImpSubmit').addEventListener('click', async () => {
      const lines = ta.value.trim();
      if (!lines) return window.CskbToast('Chưa có dòng tài khoản nào để nhập!', 'warn');
      const btn = document.getElementById('btnImpSubmit');
      btn.disabled = true;
      try {
        const res = await window.CskbApi.importAccounts({
          role: document.getElementById('impRole').value,
          server: document.getElementById('impServer').value,
          proxy_id: document.getElementById('impProxy').value,
          lines
        });
        window.CskbToast('Đã nhập ' + (res.imported || 0) + ' acc' + (res.skipped ? ', bỏ qua ' + res.skipped : '') + '!', 'success');
        closeModal();
        if (window.CskbApp && window.CskbApp.refreshState) await window.CskbApp.refreshState();
      } catch (err) {
        window.CskbToast(err.message || 'Lỗi nhập danh sách', 'error');
        btn.disabled = false;
      }
    });
  }

  // Modal Reset trạng thái kho (Acc Chứa / Acc Bơm)
  function openResetStockModal(row) {
    const acc = row.account;
    const isSupplier = acc.role === 'supplier';
    const name = acc.char_name || S.maskUser(acc.username);

    const bodyHtml = isSupplier
      ? '<p class="text-dim">Đặt lại trạng thái <b>Cạn hàng</b> cho <b>' + esc(name) + '</b> sau khi bạn tự nạp thêm Máy Dò bằng tay.</p>' +
        '<div class="field">' +
          '<label for="resetManualMaydo">Số Máy Dò dự kiến hiện có (-1 = giữ nguyên)</label>' +
          '<input class="input" id="resetManualMaydo" type="number" min="-1" value="' + (acc.manual_maydo_stock >= 0 ? acc.manual_maydo_stock : 1000) + '">' +
        '</div>'
      : '<p class="text-dim">Đặt lại trạng thái <b>Đầy kho (FULL)</b> cho <b>' + esc(name) + '</b> để Đài Giao Dịch tiếp tục gọi tài khoản này ra nhận CSKB (dùng sau khi bạn tự dọn rương bằng tay).</p>';

    const footHtml =
      '<button class="btn btn-secondary" id="btnResetCancel" type="button">Hủy</button>' +
      '<button class="btn btn-gold" id="btnResetConfirm" type="button">🔄 Xác nhận Reset</button>';

    renderModal('🔄 Reset Trạng Thái Kho', bodyHtml, footHtml);

    document.getElementById('btnResetCancel').addEventListener('click', closeModal);
    document.getElementById('btnResetConfirm').addEventListener('click', async () => {
      const btn = document.getElementById('btnResetConfirm');
      btn.disabled = true;
      const body = {};
      if (isSupplier) {
        const val = parseInt(document.getElementById('resetManualMaydo').value, 10);
        if (!isNaN(val)) body.manual_maydo_stock = val;
      }
      try {
        const updated = await window.CskbApi.resetStock(acc.id, body);
        if (updated && updated.account) S.upsertAccountRow(updated);
        window.CskbToast('Đã đặt lại trạng thái kho cho ' + name + '!', 'success');
        closeModal();
        if (window.CskbApp) window.CskbApp.renderAll();
      } catch (err) {
        window.CskbToast(err.message || 'Lỗi reset trạng thái kho', 'error');
        btn.disabled = false;
      }
    });
  }

  window.CskbModals = {
    close: closeModal,
    renderModal,
    serverOptionsHtml,
    proxyOptionsHtml,
    openAccountModal,
    openImportModal,
    openResetStockModal
  };
})();
