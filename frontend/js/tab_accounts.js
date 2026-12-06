/* MOD X · H TEAM — Auto Up CSKB 24/7 | Tab Tài Khoản (3 Vai: Up · Chứa · Bơm) */
(function () {
  'use strict';

  const S = window.CskbState;
  const esc = S.escapeHtml;
  let initialized = false;
  let pendingTableRender = false;

  function isInlineEditing() {
    const el = document.activeElement;
    return Boolean(el && el.closest && el.closest('#accountsTableBody') && (el.dataset.inlineQuota || el.dataset.inlineManual));
  }

  function buildStatusBadge(row, st) {
    const acc = row.account;
    const rt = row.runtime || {};
    const fsm = rt.fsm_state || '';

    if (rt.last_error && !rt.connected) {
      return '<span class="badge badge-red" title="' + esc(rt.last_error) + '">⚠️ Lỗi kết nối</span>';
    }

    if (acc.role === 'storage') {
      if (!rt.running) {
        return st.isFull
          ? '<span class="badge badge-orange">✅ Đã đầy — Chờ dọn</span>'
          : '<span class="badge badge-muted">💤 Ngủ đông chờ gọi</span>';
      }
      if (fsm === 'POST_STORE' || fsm === 'PREP_HOME') return '<span class="badge badge-purple">📦 Đang cất rương</span>';
      if (fsm === 'MEET_NAV') return '<span class="badge badge-sky">🚚 Đang ra điểm hẹn</span>';
      if (fsm === 'TRADE_EXEC') return '<span class="badge badge-gold">🤝 Đang nhận CSKB</span>';
      return '<span class="badge badge-green">🟢 ' + esc(S.getFsmLabel(fsm)) + '</span>';
    }

    if (acc.role === 'supplier') {
      if (!rt.running) {
        return st.isEmpty
          ? '<span class="badge badge-red">⚠️ Cạn Máy Dò</span>'
          : '<span class="badge badge-muted">💤 Ngủ đông chờ gọi</span>';
      }
      if (fsm === 'PREP_HOME') return '<span class="badge badge-purple">📦 Đang rút rương</span>';
      if (fsm === 'MEET_NAV') return '<span class="badge badge-sky">🚚 Đang ra điểm hẹn</span>';
      if (fsm === 'TRADE_EXEC') return '<span class="badge badge-gold">🔋 Đang bơm Máy Dò</span>';
      return '<span class="badge badge-sky">🔋 ' + esc(S.getFsmLabel(fsm)) + '</span>';
    }

    if (!rt.running) {
      return acc.enabled === false
        ? '<span class="badge badge-muted">⏸ Đang tắt</span>'
        : '<span class="badge badge-muted">⚪ Đang dừng</span>';
    }
    if (!rt.connected) return '<span class="badge badge-orange">⏳ Đang mở game...</span>';
    if (rt.paused) return '<span class="badge badge-orange">⏸ Tạm dừng</span>';
    if (fsm === 'TRADE_WAIT' || fsm === 'MEET_NAV' || fsm === 'TRADE_EXEC') {
      return '<span class="badge badge-gold">🤝 ' + esc(S.getFsmLabel(fsm)) + '</span>';
    }
    return '<span class="badge badge-green">🟢 ' + esc(S.getFsmLabel(fsm)) + '</span>';
  }

  function renderIdentityCell(row, showRolePill) {
    const acc = row.account;
    const rt = row.runtime || {};
    const roleInfo = S.getRoleInfo(acc.role);
    const charName = rt.char_name || acc.char_name || '';
    const dotCls = rt.connected ? 'dot-online' : (rt.running ? 'dot-warn' : 'dot-offline');
    const proxyTag = row.proxy_label || (acc.proxy_id === 'home' ? 'Mạng nhà' : acc.proxy_id || 'Mạng nhà');

    return '<div class="cell-stack">' +
      '<div class="cell-inline">' +
        '<span class="status-dot ' + dotCls + '"></span>' +
        (showRolePill ? '<span class="badge ' + roleInfo.badgeClass + '">' + roleInfo.icon + ' ' + roleInfo.short + '</span>' : '') +
        '<span class="sv-pill">' + esc(S.getServerShort(acc.server)) + '</span>' +
        '<b>' + esc(S.maskUser(acc.username)) + '</b>' +
      '</div>' +
      '<div class="cell-inline text-dim" style="font-size:11.5px">' +
        (charName ? '<span class="text-gold">' + esc(charName) + '</span><span>·</span>' : '') +
        '<span>' + esc(proxyTag) + '</span>' +
        (acc.note ? '<span>· ' + esc(acc.note) + '</span>' : '') +
      '</div>' +
    '</div>';
  }

  function renderFarmerCskbCell(st) {
    const pct = Math.min(100, Math.round((st.bagCSKB / st.maxStack) * 100));
    return '<div class="cell-stack">' +
      '<div class="cell-inline"><b class="text-gold">' + S.formatNumber(st.bagCSKB) + '</b> <span class="text-muted">/ ' + st.maxStack + '</span></div>' +
      '<div class="mini-bar"><div class="mini-bar-fill ' + (pct >= 90 ? 'fill-orange' : 'fill-gold') + '" style="width:' + pct + '%"></div></div>' +
    '</div>';
  }

  function renderFarmerMaydoCell(row, st) {
    const acc = row.account;
    const rt = row.runtime || {};
    const buffBadge = rt.connected
      ? (rt.maydo_buff_active ? '<span class="badge badge-green">🟢 Đang bật</span>' : '<span class="badge badge-muted">⚪ Tắt</span>')
      : '<span class="badge badge-muted">⚪ Chưa chạy</span>';
    const defQuota = S.data.settings.maydo_default_quota || 200;
    const quotaVal = acc.maydo_quota > 0 ? acc.maydo_quota : '';

    return '<div class="cell-stack">' +
      '<div class="cell-inline"><span>Còn <b class="text-sky">' + S.formatNumber(st.bagMaydo) + '</b></span>' + buffBadge + '</div>' +
      '<div class="cell-inline" style="font-size:11.5px">' +
        '<span class="text-dim">SL bơm:</span>' +
        '<input class="inline-num" type="number" min="0" max="' + st.maxStack + '" data-inline-quota="' + esc(acc.id) + '" ' +
          'value="' + quotaVal + '" placeholder="' + defQuota + '" title="Nhập SL Máy Dò riêng (0 = theo mặc định ' + defQuota + ')">' +
      '</div>' +
    '</div>';
  }

  function renderFarmerModeCell(row) {
    const rt = row.runtime || {};
    if (rt.connected) {
      return rt.tdlt_active
        ? '<span class="badge badge-purple">⚡ TĐLT Ẩn Anim</span>'
        : '<span class="badge badge-sky">🏃 Chạy Bộ BFS</span>';
    }
    return S.data.settings.use_tdlt_if_have
      ? '<span class="badge badge-muted">⚡ Tự nhận TĐLT</span>'
      : '<span class="badge badge-muted">🏃 Chạy Bộ BFS</span>';
  }

  function renderMapCell(row) {
    const acc = row.account;
    const rt = row.runtime || {};
    if (rt.connected) {
      const mName = S.getMapName(rt.map_id, rt.map_name);
      const zTxt = rt.zone_id >= 0 ? ('K' + rt.zone_id) : 'K?';
      return '<div class="cell-stack">' +
        '<b>' + esc(mName) + ' · <span class="text-sky">' + zTxt + '</span></b>' +
        '<span class="text-muted" style="font-size:11px">' + (rt.ram_mb ? (rt.ram_mb + ' MB') : 'Đang trực tuyến') + '</span>' +
      '</div>';
    }
    const targetMap = (acc.farm_map_id != null && acc.farm_map_id >= 0) ? acc.farm_map_id : S.data.settings.farm_map_id;
    let targetZone = 'Tự tách khu vắng';
    if (acc.farm_zone_id != null && acc.farm_zone_id >= 0) {
      targetZone = 'K' + acc.farm_zone_id;
    } else if (S.data.settings.farm_zone_mode === 'fixed' && S.data.settings.farm_zone_id >= 0) {
      targetZone = 'K' + S.data.settings.farm_zone_id + ' (chung)';
    }
    return '<div class="cell-stack">' +
      '<span class="text-dim">' + esc(S.getMapName(targetMap)) + ' · <b class="text-sky">' + targetZone + '</b></span>' +
      '<span class="text-muted" style="font-size:11px">Mục tiêu farm</span>' +
    '</div>';
  }

  function renderStorageStockCell(row, st) {
    const acc = row.account;
    const pct = Math.min(100, Math.round((st.totalCSKB / st.maxStorageCap) * 100));
    const capBadge = st.isFull
      ? '<span class="badge badge-orange">✅ FULL ' + st.totalCSKB + '/' + st.maxStorageCap + '</span>'
      : '<span class="badge badge-green">Còn nhận: +' + S.formatNumber(st.remainCap) + '</span>';
    const syncTxt = acc.last_inventory_sync ? ('Đồng bộ ' + S.formatTime(acc.last_inventory_sync)) : 'Chưa đồng bộ lần đầu';

    return '<div class="cell-stack">' +
      '<div class="cell-inline">' +
        '<span>Túi: <b class="text-gold">' + st.bagCSKB + '/' + st.maxStack + '</b></span><span class="text-muted">·</span>' +
        '<span>Rương: <b class="text-gold">' + st.boxCSKB + '/' + st.maxStack + '</b></span>' + capBadge +
      '</div>' +
      '<div class="cell-inline">' +
        '<div class="mini-bar"><div class="mini-bar-fill ' + (st.isFull ? 'fill-orange' : 'fill-green') + '" style="width:' + pct + '%"></div></div>' +
        '<span class="text-muted" style="font-size:11px">' + syncTxt + '</span>' +
      '</div>' +
    '</div>';
  }

  function renderSupplierStockCell(row, st) {
    const acc = row.account;
    const emptyBadge = st.isEmpty
      ? '<span class="badge badge-red">⚠️ CẠN 0</span>'
      : '<span class="badge badge-sky">🔋 Còn ' + S.formatNumber(st.effectiveMaydo) + '</span>';

    if (!st.hasSynced) {
      const estVal = acc.manual_maydo_stock >= 0 ? acc.manual_maydo_stock : '';
      return '<div class="cell-stack">' +
        '<div class="cell-inline">' +
          (st.isManualEstimate
            ? '<span>Dự kiến: <b class="text-sky">' + S.formatNumber(acc.manual_maydo_stock) + ' cái</b></span>'
            : '<span class="text-dim">Chưa đồng bộ</span>') + emptyBadge +
        '</div>' +
        '<div class="cell-inline" style="font-size:11.5px">' +
          '<span class="text-dim">Nhập tồn dự kiến:</span>' +
          '<input class="inline-num" type="number" min="0" data-inline-manual="' + esc(acc.id) + '" value="' + estVal + '" placeholder="VD 1000">' +
        '</div>' +
      '</div>';
    }

    return '<div class="cell-stack">' +
      '<div class="cell-inline">' +
        '<span>Túi: <b class="text-sky">' + st.bagMaydo + '</b></span><span class="text-muted">·</span>' +
        '<span>Rương: <b class="text-sky">' + st.boxMaydo + '</b></span><span class="text-muted">·</span>' +
        '<span>Tổng còn: <b class="text-gold">' + S.formatNumber(st.realMaydo) + '</b></span>' + emptyBadge +
      '</div>' +
      '<span class="text-muted" style="font-size:11px">Đồng bộ ' + S.formatTime(acc.last_inventory_sync) + '</span>' +
    '</div>';
  }

  function renderActionsCell(row) {
    const acc = row.account;
    const rt = row.runtime || {};
    const running = Boolean(rt.running);
    const id = esc(acc.id);
    return '<div class="cell-inline">' +
      (running
        ? '<button class="btn btn-xs btn-danger" data-action="stop" data-id="' + id + '" type="button">⏹ Dừng</button>' +
          (!rt.headless ? '<button class="btn btn-xs btn-secondary" data-action="focus" data-id="' + id + '" type="button" title="Đưa cửa sổ lên trước">🎯</button>' : '') +
          '<button class="btn btn-xs btn-sky" data-action="hotcmd" data-id="' + id + '" type="button" title="Lệnh nóng (Tạm dừng, Đổi khu, Đồng bộ kho, Màn đen...)">⚡</button>'
        : '<button class="btn btn-xs btn-emerald" data-action="start" data-id="' + id + '" type="button">▶ Chạy</button>') +
      ((acc.role === 'storage' || acc.role === 'supplier')
        ? '<button class="btn btn-xs btn-sky" data-action="reset" data-id="' + id + '" type="button" title="Reset trạng thái kho">🔄 Reset</button>'
        : '') +
      '<button class="btn btn-xs btn-secondary" data-action="edit" data-id="' + id + '" type="button" title="Sửa">✏️</button>' +
      '<button class="btn btn-xs btn-ghost" data-action="delete" data-id="' + id + '" type="button" title="Xóa">🗑️</button>' +
    '</div>';
  }

  function renderTable() {
    if (isInlineEditing()) {
      pendingTableRender = true;
      return;
    }
    pendingTableRender = false;

    const headEl = document.getElementById('accountsTableHead');
    const bodyEl = document.getElementById('accountsTableBody');
    if (!headEl || !bodyEl) return;

    const roleFilter = S.data.filters.role;
    const svFilter = S.data.filters.server;
    const q = (S.data.filters.search || '').trim().toLowerCase();

    const rows = S.data.accounts.filter((r) => {
      const a = r.account || {};
      if (roleFilter !== 'all' && a.role !== roleFilter) return false;
      if (svFilter !== 'all' && a.server !== svFilter) return false;
      if (q) {
        const hay = [a.username, a.char_name, r.runtime && r.runtime.char_name, a.note, a.server].join(' ').toLowerCase();
        if (hay.indexOf(q) === -1) return false;
      }
      return true;
    });

    const allVisibleSelected = rows.length > 0 && rows.every((r) => S.data.selectedIds.has(r.account.id));
    const cbHead = '<th class="cb-col"><input type="checkbox" id="cbSelectAllRows"' + (allVisibleSelected ? ' checked' : '') + ' title="Chọn tất cả đang hiển thị"></th>';
    const headers = {
      farmer: '<tr>' + cbHead + '<th>Tài Khoản / Nhân Vật</th><th>CSKB (380)</th><th>Máy Dò &amp; SL Bơm</th><th>Chế Độ Đánh</th><th>Map / Khu</th><th>Trạng Thái</th><th>Thao Tác</th></tr>',
      storage: '<tr>' + cbHead + '<th>Tài Khoản Chứa</th><th>Kho CSKB (Túi · Rương · Còn Nhận)</th><th>Trạng Thái Ngủ Đông</th><th>Thao Tác</th></tr>',
      supplier: '<tr>' + cbHead + '<th>Tài Khoản Bơm</th><th>Kho Máy Dò (Túi · Rương · Tổng Còn)</th><th>Trạng Thái Ngủ Đông</th><th>Thao Tác</th></tr>',
      all: '<tr>' + cbHead + '<th>Vai Trò &amp; Tài Khoản</th><th>Kho CSKB / Máy Dò</th><th>Chế Độ / Vị Trí</th><th>Trạng Thái</th><th>Thao Tác</th></tr>'
    };
    headEl.innerHTML = headers[roleFilter] || headers.all;

    if (rows.length === 0) {
      bodyEl.innerHTML =
        '<tr><td colspan="8"><div class="empty-box">' +
          '<div class="empty-box-title">Chưa có tài khoản nào phù hợp bộ lọc</div>' +
          '<div>Bấm <b>+ Thêm Acc</b> hoặc <b>📥 Nhập loạt</b> để thêm Acc Up, Acc Chứa và Acc Bơm.</div>' +
        '</div></td></tr>';
      if (window.CskbAccountsBulk) window.CskbAccountsBulk.renderBulkBar();
      return;
    }

    bodyEl.innerHTML = rows.map((row) => {
      const acc = row.account;
      const rt = row.runtime || {};
      const st = S.getStock(row);
      const trCls = acc.enabled === false ? ' class="row-disabled"' : '';
      const cbCell = '<td class="cb-col"><input type="checkbox" class="row-select-cb" data-select-id="' + esc(acc.id) + '"' + (S.data.selectedIds.has(acc.id) ? ' checked' : '') + '></td>';
      const badgeHtml = buildStatusBadge(row, st);
      const rawStatus = (rt.status_text || '').trim();
      const hideSubStatus = !rawStatus || (!rt.running && rawStatus === 'Ngủ đông chờ gọi') || badgeHtml.indexOf(esc(rawStatus)) !== -1;
      const statusHtml = '<div class="cell-stack">' + badgeHtml +
        (hideSubStatus ? '' : '<span class="text-muted" style="font-size:11px">' + esc(rawStatus) + '</span>') + '</div>';

      if (roleFilter === 'farmer') {
        return '<tr' + trCls + '>' + cbCell + '<td>' + renderIdentityCell(row, false) + '</td><td>' + renderFarmerCskbCell(st) + '</td>' +
          '<td>' + renderFarmerMaydoCell(row, st) + '</td><td>' + renderFarmerModeCell(row) + '</td>' +
          '<td>' + renderMapCell(row) + '</td><td>' + statusHtml + '</td><td>' + renderActionsCell(row) + '</td></tr>';
      }
      if (roleFilter === 'storage') {
        return '<tr' + trCls + '>' + cbCell + '<td>' + renderIdentityCell(row, false) + '</td><td>' + renderStorageStockCell(row, st) + '</td>' +
          '<td>' + statusHtml + '</td><td>' + renderActionsCell(row) + '</td></tr>';
      }
      if (roleFilter === 'supplier') {
        return '<tr' + trCls + '>' + cbCell + '<td>' + renderIdentityCell(row, false) + '</td><td>' + renderSupplierStockCell(row, st) + '</td>' +
          '<td>' + statusHtml + '</td><td>' + renderActionsCell(row) + '</td></tr>';
      }

      const stockCol = acc.role === 'farmer'
        ? '<div class="cell-stack">' + renderFarmerCskbCell(st) + renderFarmerMaydoCell(row, st) + '</div>'
        : (acc.role === 'storage' ? renderStorageStockCell(row, st) : renderSupplierStockCell(row, st));
      const locCol = acc.role === 'farmer'
        ? '<div class="cell-stack">' + renderFarmerModeCell(row) + renderMapCell(row) + '</div>'
        : (rt.connected ? renderMapCell(row) : ('<span class="text-muted">' + (acc.role === 'storage' ? 'Ngủ đông giữ kho' : 'Ngủ đông chờ bơm') + '</span>'));

      return '<tr' + trCls + '>' + cbCell + '<td>' + renderIdentityCell(row, true) + '</td><td>' + stockCol + '</td>' +
        '<td>' + locCol + '</td><td>' + statusHtml + '</td><td>' + renderActionsCell(row) + '</td></tr>';
    }).join('');
    if (window.CskbAccountsBulk) window.CskbAccountsBulk.renderBulkBar();
  }

  function updateRoleCounts() {
    const set = (id, v) => { const n = document.getElementById(id); if (n) n.textContent = v; };
    set('cntRoleAll', S.data.accounts.length);
    set('cntRoleFarmer', S.data.accounts.filter((r) => r.account.role === 'farmer').length);
    set('cntRoleStorage', S.data.accounts.filter((r) => r.account.role === 'storage').length);
    set('cntRoleSupplier', S.data.accounts.filter((r) => r.account.role === 'supplier').length);

    document.querySelectorAll('#roleTabsBar .role-tab').forEach((btn) => {
      const r = btn.dataset.role;
      btn.className = 'role-tab';
      if (r === S.data.filters.role) btn.classList.add(r === 'all' ? 'active' : ('active-' + r));
    });
  }

  function syncServerDropdown() {
    const sel = document.getElementById('filterServer');
    if (!sel) return;
    const cur = S.data.filters.server;
    sel.innerHTML = '<option value="all">Tất cả Server</option>' +
      S.data.servers.map((sv) =>
        '<option value="' + esc(sv.id) + '"' + (sv.id === cur ? ' selected' : '') + '>' + esc(sv.name) + '</option>'
      ).join('');
  }

  async function saveInlineField(inputEl, fieldName) {
    const id = inputEl.dataset.inlineQuota || inputEl.dataset.inlineManual;
    const row = S.data.accounts.find((r) => r.account.id === id);
    if (!row) return;
    const raw = parseInt(inputEl.value, 10);
    const val = isNaN(raw) ? (fieldName === 'manual_maydo_stock' ? -1 : 0) : Math.max(0, raw);
    const payload = S.buildAccountPayload(row.account, { [fieldName]: val });

    try {
      const updated = await window.CskbApi.updateAccount(id, payload);
      if (updated && updated.account) S.upsertAccountRow(updated);
      inputEl.classList.add('saved-flash');
      setTimeout(() => inputEl.classList.remove('saved-flash'), 800);
      window.CskbToast(
        fieldName === 'maydo_quota'
          ? ('Đã lưu SL bơm Máy Dò = ' + (val || 'Mặc định'))
          : ('Đã lưu tồn Máy Dò dự kiến = ' + val),
        'success'
      );
      if (window.CskbApp) window.CskbApp.renderKpis();
    } catch (err) {
      window.CskbToast(err.message || 'Lỗi lưu số liệu', 'error');
    }
  }

  function mount() {
    const container = document.getElementById('tab-accounts');
    if (!container || initialized) return;
    initialized = true;

    container.innerHTML =
      '<div id="liveTradeStrip" class="trade-strip"></div>' +
      '<div class="toolbar-card">' +
        '<div class="role-tabs" id="roleTabsBar">' +
          '<button class="role-tab active" data-role="all" type="button">Tất cả (<span id="cntRoleAll">0</span>)</button>' +
          '<button class="role-tab" data-role="farmer" type="button">⚔️ Acc Up (<span id="cntRoleFarmer">0</span>)</button>' +
          '<button class="role-tab" data-role="storage" type="button">📦 Acc Chứa (<span id="cntRoleStorage">0</span>)</button>' +
          '<button class="role-tab" data-role="supplier" type="button">🔋 Acc Bơm (<span id="cntRoleSupplier">0</span>)</button>' +
        '</div>' +
        '<div class="toolbar-right">' +
          '<select class="select" id="filterServer"><option value="all">Tất cả Server</option></select>' +
          '<input class="input" id="filterSearch" type="search" placeholder="Tìm tài khoản, tên NV..." style="width:180px">' +
          '<button class="btn btn-gold" id="btnDistributeMaydo" type="button">⚖️ Chia đều Máy Dò</button>' +
          '<button class="btn btn-sky" id="btnDistributeZones" type="button">🔀 Chia khu Acc Up</button>' +
          '<button class="btn btn-emerald" id="btnAddAccount" type="button">+ Thêm Acc</button>' +
          '<button class="btn btn-secondary" id="btnImportAccounts" type="button">📥 Nhập loạt</button>' +
        '</div>' +
      '</div>' +
      '<div id="accountsBulkBar" class="bulk-bar hidden"></div>' +
      '<div class="table-card"><div class="table-scroll">' +
        '<table class="data-table"><thead id="accountsTableHead"></thead><tbody id="accountsTableBody"></tbody></table>' +
      '</div></div>';

    document.getElementById('accountsBulkBar').addEventListener('click', (e) => {
      const b = e.target.closest('button[data-bulk]');
      if (b && window.CskbAccountsBulk) window.CskbAccountsBulk.runBulkAction(b.dataset.bulk);
    });
    document.getElementById('accountsTableHead').addEventListener('change', (e) => {
      if (e.target.id !== 'cbSelectAllRows') return;
      const checked = e.target.checked;
      document.querySelectorAll('#accountsTableBody .row-select-cb').forEach((cb) => {
        const sid = cb.dataset.selectId;
        if (checked) S.data.selectedIds.add(sid);
        else S.data.selectedIds.delete(sid);
        cb.checked = checked;
      });
      if (window.CskbAccountsBulk) window.CskbAccountsBulk.renderBulkBar();
    });
    document.getElementById('roleTabsBar').addEventListener('click', (e) => {
      const btn = e.target.closest('.role-tab');
      if (!btn) return;
      S.data.filters.role = btn.dataset.role;
      updateRoleCounts();
      renderTable();
    });
    document.getElementById('filterServer').addEventListener('change', (e) => {
      S.data.filters.server = e.target.value;
      renderTable();
      if (window.CskbApp && window.CskbApp.syncStartFarmersBtn) window.CskbApp.syncStartFarmersBtn();
    });
    document.getElementById('filterSearch').addEventListener('input', (e) => { S.data.filters.search = e.target.value; renderTable(); });
    document.getElementById('btnDistributeMaydo').addEventListener('click', () => window.CskbModals.openDistributeModal(S.data.filters.server));
    document.getElementById('btnDistributeZones').addEventListener('click', () => window.CskbModals.openDistributeZonesModal(S.data.filters.server));
    document.getElementById('btnAddAccount').addEventListener('click', () => window.CskbModals.openAccountModal(null));
    document.getElementById('btnImportAccounts').addEventListener('click', () => window.CskbModals.openImportModal());

    const tbody = document.getElementById('accountsTableBody');
    tbody.addEventListener('click', async (e) => {
      const btn = e.target.closest('button[data-action]');
      if (!btn) return;
      const action = btn.dataset.action;
      const id = btn.dataset.id;
      const row = S.data.accounts.find((r) => r.account.id === id);
      if (!row) return;

      if (action === 'edit') return window.CskbModals.openAccountModal(row);
      if (action === 'reset') return window.CskbModals.openResetStockModal(row);
      if (action === 'hotcmd' && window.CskbAccountsBulk) return window.CskbAccountsBulk.openHotCmdModal(row);
      if (action === 'focus') {
        try {
          await window.CskbApi.focusWindow(id);
          window.CskbToast('Đã đưa cửa sổ ' + S.maskUser(row.account.username) + ' lên trước!', 'info');
        } catch (err) { window.CskbToast(err.message, 'error'); }
        return;
      }
      if (action === 'start') {
        const label = S.maskUser(row.account.username);
        const goStart = async (headless) => {
          try {
            await window.CskbApi.startAccounts({ account_id: id, headless });
            window.CskbToast('Đang khởi chạy ' + label + (headless ? ' (ẩn tab)' : ' (hiện tab)') + '...', 'info');
          } catch (err) { window.CskbToast(err.message, 'error'); }
        };
        if (window.CskbApp && window.CskbApp.openRunModePicker) window.CskbApp.openRunModePicker(label, goStart);
        else goStart(Boolean(S.data.settings.headless));
      } else if (action === 'stop') {
        try {
          await window.CskbApi.stopAccounts({ account_id: id });
          window.CskbToast('Đã gửi lệnh dừng ' + S.maskUser(row.account.username), 'info');
        } catch (err) { window.CskbToast(err.message, 'error'); }
      } else if (action === 'delete') {
        if (!window.confirm('Xóa tài khoản ' + row.account.username + '?')) return;
        try {
          await window.CskbApi.deleteAccount(id);
          S.data.accounts = S.data.accounts.filter((r) => r.account.id !== id);
          window.CskbToast('Đã xóa tài khoản!', 'success');
          if (window.CskbApp) window.CskbApp.renderAll();
        } catch (err) { window.CskbToast(err.message, 'error'); }
      }
    });

    tbody.addEventListener('change', (e) => {
      if (e.target.dataset.selectId) {
        if (e.target.checked) S.data.selectedIds.add(e.target.dataset.selectId);
        else S.data.selectedIds.delete(e.target.dataset.selectId);
        if (window.CskbAccountsBulk) window.CskbAccountsBulk.renderBulkBar();
        return;
      }
      if (e.target.dataset.inlineQuota) saveInlineField(e.target, 'maydo_quota');
      if (e.target.dataset.inlineManual) saveInlineField(e.target, 'manual_maydo_stock');
    });
    tbody.addEventListener('focusout', () => {
      if (pendingTableRender) setTimeout(() => { if (!isInlineEditing()) renderTable(); }, 80);
    });
  }

  function render() {
    mount();
    syncServerDropdown();
    updateRoleCounts();
    if (window.CskbTradeStrip) window.CskbTradeStrip.render();
    renderTable();
  }

  window.CskbTabAccounts = {
    render,
    renderTradeStrip: () => { if (window.CskbTradeStrip) window.CskbTradeStrip.render(); },
    updateCountdownsOnly: () => { if (window.CskbTradeStrip) window.CskbTradeStrip.updateCountdownsOnly(); }
  };
})();
