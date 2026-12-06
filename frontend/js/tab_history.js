/* MOD X · H TEAM — Auto Up CSKB 24/7 | Tab Lịch Sử Giao Dịch & Bơm Máy Dò */
(function () {
  'use strict';

  const S = window.CskbState;
  const esc = S.escapeHtml;
  let initialized = false;

  function statusBadge(status) {
    if (status === 'success') return '<span class="badge badge-green">✅ Thành công</span>';
    if (status === 'cancelled') return '<span class="badge badge-muted">⚪ Đã hủy</span>';
    if (status === 'timeout') return '<span class="badge badge-orange">⏱️ Hết giờ</span>';
    return '<span class="badge badge-red">❌ Lỗi</span>';
  }

  function syncServerOptions() {
    const sel = document.getElementById('histFilterServer');
    if (!sel) return;
    const cur = S.data.historyFilters.server;
    sel.innerHTML = '<option value="all">Tất cả Server</option>' +
      S.data.servers.map((sv) =>
        '<option value="' + esc(sv.id) + '"' + (sv.id === cur ? ' selected' : '') + '>' + esc(sv.name) + '</option>'
      ).join('');
  }

  function renderTable() {
    const tbody = document.getElementById('historyTableBody');
    const statBar = document.getElementById('historyStatBar');
    if (!tbody || !statBar) return;

    const f = S.data.historyFilters;
    const q = (f.search || '').trim().toLowerCase();

    const list = (S.data.history || []).filter((item) => {
      if (f.server !== 'all' && item.server !== f.server) return false;
      if (f.kind !== 'all' && item.kind !== f.kind) return false;
      if (f.status !== 'all' && item.status !== f.status) return false;
      if (q) {
        const hay = [item.giver_name, item.receiver_name, item.server, item.note].join(' ').toLowerCase();
        if (hay.indexOf(q) === -1) return false;
      }
      return true;
    });

    let totalCskb = 0;
    let totalMaydo = 0;
    let okCount = 0;
    list.forEach((it) => {
      if (it.status === 'success') {
        okCount++;
        if (it.kind === 'deposit_cskb' || it.item_id === 380) totalCskb += Number(it.qty) || 0;
        if (it.kind === 'refill_maydo' || it.item_id === 379) totalMaydo += Number(it.qty) || 0;
      }
    });

    const rate = list.length > 0 ? Math.round((okCount / list.length) * 100) : 0;
    statBar.innerHTML =
      '<span class="badge badge-muted">Tổng: ' + list.length + ' lượt</span>' +
      '<span class="badge badge-gold">📦 Đã giao: ' + S.formatNumber(totalCskb) + ' CSKB</span>' +
      '<span class="badge badge-sky">🔋 Đã bơm: ' + S.formatNumber(totalMaydo) + ' Máy Dò</span>' +
      '<span class="badge badge-green">Tỉ lệ xong: ' + rate + '%</span>';

    if (list.length === 0) {
      tbody.innerHTML =
        '<tr><td colspan="7"><div class="empty-box">' +
          '<div class="empty-box-title">Chưa có lịch sử giao dịch nào</div>' +
          '<div>Mỗi chuyến giao CSKB hoặc bơm Máy Dò hoàn tất sẽ tự động ghi lại tại đây.</div>' +
        '</div></td></tr>';
      return;
    }

    tbody.innerHTML = list.map((it) => {
      const isCskb = it.kind === 'deposit_cskb' || it.item_id === 380;
      const kindBadge = isCskb
        ? '<span class="badge badge-gold">📦 Giao CSKB</span>'
        : '<span class="badge badge-sky">🔋 Bơm Máy Dò</span>';
      const mapTxt = S.getMapName(it.meet_map_id) + (it.meet_zone_id >= 0 ? (' · K' + it.meet_zone_id) : '');
      const afterTxt = 'Giao còn: <b>' + (it.giver_after_bag || 0) + '</b> · Nhận: Túi <b>' +
        (it.receiver_after_bag || 0) + '</b> / Rương <b>' + (it.receiver_after_box || 0) + '</b>';

      return '<tr>' +
        '<td class="mono text-dim">' + esc(S.formatDateTime(it.timestamp)) + '</td>' +
        '<td><span class="sv-pill">' + esc(S.getServerShort(it.server)) + '</span></td>' +
        '<td>' + kindBadge + '</td>' +
        '<td><b>' + esc(it.giver_name || it.giver_id) + '</b> <span class="text-muted">──▶</span> <b>' + esc(it.receiver_name || it.receiver_id) + '</b></td>' +
        '<td><b class="' + (isCskb ? 'text-gold' : 'text-sky') + '">' + S.formatNumber(it.qty) + '</b></td>' +
        '<td><div class="cell-stack"><span>' + esc(mapTxt) + '</span><span class="text-muted" style="font-size:11px">' + afterTxt + '</span></div></td>' +
        '<td><div class="cell-stack">' + statusBadge(it.status) + (it.note ? '<span class="text-muted" style="font-size:11px">' + esc(it.note) + '</span>' : '') + '</div></td>' +
      '</tr>';
    }).join('');
  }

  async function reloadFromServer() {
    try {
      const f = S.data.historyFilters;
      const rows = await window.CskbApi.getHistory({ server: f.server, kind: f.kind, limit: 200 });
      if (Array.isArray(rows)) S.data.history = rows;
      renderTable();
      if (window.CskbApp) window.CskbApp.updateNavBadges();
    } catch (err) {
      window.CskbToast(err.message || 'Không tải được lịch sử', 'error');
    }
  }

  function mount() {
    const container = document.getElementById('tab-history');
    if (!container || initialized) return;
    initialized = true;

    container.innerHTML =
      '<div class="toolbar-card">' +
        '<div class="cell-inline" id="historyStatBar"></div>' +
        '<div class="toolbar-right">' +
          '<select class="select" id="histFilterServer"><option value="all">Tất cả Server</option></select>' +
          '<select class="select" id="histFilterKind">' +
            '<option value="all">Mọi loại GD</option>' +
            '<option value="deposit_cskb">📦 Giao CSKB (380)</option>' +
            '<option value="refill_maydo">🔋 Bơm Máy Dò (379)</option>' +
          '</select>' +
          '<select class="select" id="histFilterStatus">' +
            '<option value="all">Mọi kết quả</option>' +
            '<option value="success">✅ Thành công</option>' +
            '<option value="cancelled">⚪ Đã hủy</option>' +
            '<option value="timeout">⏱️ Hết giờ</option>' +
            '<option value="failed">❌ Lỗi</option>' +
          '</select>' +
          '<input class="input" id="histSearch" type="search" placeholder="Tìm tên nhân vật..." style="width:165px">' +
          '<button class="btn btn-secondary" id="btnReloadHistory" type="button">🔄 Tải lại</button>' +
          '<button class="btn btn-danger-outline" id="btnClearHistory" type="button">🗑️ Xóa lịch sử</button>' +
        '</div>' +
      '</div>' +
      '<div class="table-card"><div class="table-scroll">' +
        '<table class="data-table">' +
          '<thead><tr><th>Thời Gian</th><th>SV</th><th>Loại</th><th>Bên Giao ──▶ Bên Nhận</th><th>SL</th><th>Điểm Hẹn &amp; Tồn Sau GD</th><th>Kết Quả</th></tr></thead>' +
          '<tbody id="historyTableBody"></tbody>' +
        '</table>' +
      '</div></div>';

    document.getElementById('histFilterServer').addEventListener('change', (e) => {
      S.data.historyFilters.server = e.target.value;
      renderTable();
    });
    document.getElementById('histFilterKind').addEventListener('change', (e) => {
      S.data.historyFilters.kind = e.target.value;
      renderTable();
    });
    document.getElementById('histFilterStatus').addEventListener('change', (e) => {
      S.data.historyFilters.status = e.target.value;
      renderTable();
    });
    document.getElementById('histSearch').addEventListener('input', (e) => {
      S.data.historyFilters.search = e.target.value;
      renderTable();
    });
    document.getElementById('btnReloadHistory').addEventListener('click', reloadFromServer);
    document.getElementById('btnClearHistory').addEventListener('click', async () => {
      if (!window.confirm('Xóa toàn bộ lịch sử giao dịch đã lưu?')) return;
      try {
        await window.CskbApi.clearHistory();
        S.data.history = [];
        renderTable();
        if (window.CskbApp) window.CskbApp.updateNavBadges();
        window.CskbToast('Đã xóa sạch lịch sử giao dịch!', 'success');
      } catch (err) {
        window.CskbToast(err.message || 'Lỗi xóa lịch sử', 'error');
      }
    });
  }

  function render() {
    mount();
    syncServerOptions();
    renderTable();
  }

  window.CskbTabHistory = { render, reloadFromServer };
})();
