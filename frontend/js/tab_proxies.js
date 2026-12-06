/* MOD X · H TEAM — Auto Up CSKB 24/7 | Tab Quản Lý Proxy HTTP / SOCKS5 */
(function () {
  'use strict';

  const S = window.CskbState;
  const esc = S.escapeHtml;
  let initialized = false;
  let checking = false;

  function statusBadge(status) {
    if (status === 'live') return '<span class="badge badge-green">🟢 Sống</span>';
    if (status === 'die') return '<span class="badge badge-red">🔴 Chết</span>';
    return '<span class="badge badge-muted">⚪ Chưa kiểm</span>';
  }

  function pingBadge(pingMs, status) {
    if (status !== 'live' || !pingMs) return '<span class="text-muted">—</span>';
    const cls = pingMs < 150 ? 'text-green' : (pingMs < 400 ? 'text-gold' : 'text-red');
    return '<b class="mono ' + cls + '">' + pingMs + ' ms</b>';
  }

  function syncServerOptions() {
    const sel = document.getElementById('proxyCheckServer');
    if (!sel) return;
    const prev = sel.value || 'sv1';
    sel.innerHTML = S.data.servers.map((sv) =>
      '<option value="' + esc(sv.id) + '"' + (sv.id === prev ? ' selected' : '') + '>' + esc(sv.name) + '</option>'
    ).join('');
  }

  function renderTable() {
    const tbody = document.getElementById('proxyTableBody');
    const statBar = document.getElementById('proxyStatBar');
    if (!tbody || !statBar) return;

    const list = S.data.proxies || [];
    const live = list.filter((p) => p.status === 'live').length;
    const die = list.filter((p) => p.status === 'die').length;
    const unk = list.length - live - die;

    statBar.innerHTML =
      '<span class="badge badge-muted">Tổng: ' + list.length + '</span>' +
      '<span class="badge badge-green">🟢 Sống: ' + live + '</span>' +
      '<span class="badge badge-red">🔴 Chết: ' + die + '</span>' +
      '<span class="badge badge-muted">⚪ Chưa kiểm: ' + unk + '</span>';

    if (list.length === 0) {
      tbody.innerHTML =
        '<tr><td colspan="7"><div class="empty-box">' +
          '<div class="empty-box-title">Chưa có Proxy nào trong danh sách</div>' +
          '<div>Dán danh sách Proxy HTTP hoặc SOCKS5 vào ô phía trên để gán riêng cho từng tài khoản.</div>' +
        '</div></td></tr>';
      return;
    }

    tbody.innerHTML = list.map((p) => {
      const proto = String(p.type || 'http').toUpperCase();
      const protoCls = proto === 'SOCKS5' ? 'badge-purple' : 'badge-sky';
      const userTxt = p.username ? esc(p.username) : '<span class="text-muted">Không cần</span>';

      return '<tr>' +
        '<td><span class="badge ' + protoCls + '">' + esc(proto) + '</span></td>' +
        '<td class="mono"><b>' + esc(p.host) + ':' + esc(p.port) + '</b></td>' +
        '<td>' + userTxt + '</td>' +
        '<td>' + statusBadge(p.status) + '</td>' +
        '<td>' + pingBadge(p.ping_ms, p.status) + '</td>' +
        '<td class="mono text-dim">' + esc(S.formatTime(p.last_check_at)) + '</td>' +
        '<td><div class="cell-inline">' +
          '<button class="btn btn-xs btn-sky" data-check-proxy="' + esc(p.id) + '" type="button"' + (checking ? ' disabled' : '') + '>⚡ Kiểm</button>' +
          '<button class="btn btn-xs btn-ghost" data-del-proxy="' + esc(p.id) + '" type="button" title="Xóa Proxy">🗑️</button>' +
        '</div></td>' +
      '</tr>';
    }).join('');
  }

  async function runCheck(ids) {
    if (checking) return;
    checking = true;
    const btnAll = document.getElementById('btnCheckAllProxies');
    if (btnAll) btnAll.disabled = true;
    renderTable();

    const server = (document.getElementById('proxyCheckServer') && document.getElementById('proxyCheckServer').value) || 'sv1';
    try {
      const updated = await window.CskbApi.checkProxies({ server, ids: ids || [] });
      if (Array.isArray(updated)) {
        if (!ids || ids.length === 0) {
          S.data.proxies = updated;
        } else {
          updated.forEach((u) => {
            const idx = S.data.proxies.findIndex((x) => x.id === u.id);
            if (idx >= 0) S.data.proxies[idx] = u;
          });
        }
      }
      window.CskbToast('Đã kiểm tra xong kết nối Proxy!', 'success');
    } catch (err) {
      window.CskbToast(err.message || 'Lỗi kiểm tra Proxy', 'error');
    } finally {
      checking = false;
      if (btnAll) btnAll.disabled = false;
      renderTable();
      if (window.CskbApp) window.CskbApp.updateNavBadges();
    }
  }

  function mount() {
    const container = document.getElementById('tab-proxies');
    if (!container || initialized) return;
    initialized = true;

    container.innerHTML =
      '<div class="card" style="margin-bottom:12px">' +
        '<div class="card-title"><span>➕ Thêm Proxy Tĩnh (HTTP / SOCKS5)</span></div>' +
        '<div class="form-grid">' +
          '<div class="field field-full">' +
            '<label for="proxyLines">Danh sách Proxy (mỗi dòng 1 dòng: ip:port hoặc ip:port:user:pass hoặc socks5://...)</label>' +
            '<textarea class="textarea" id="proxyLines" rows="4" placeholder="103.12.34.56:8080:user1:pass1&#10;socks5://45.67.89.10:1080:user2:pass2"></textarea>' +
          '</div>' +
          '<div class="field">' +
            '<label for="proxyDefaultType">Giao thức mặc định (khi dòng không ghi rõ)</label>' +
            '<select class="select" id="proxyDefaultType">' +
              '<option value="http">HTTP Proxy</option>' +
              '<option value="socks5">SOCKS5 Proxy</option>' +
            '</select>' +
          '</div>' +
          '<div class="field" style="justify-content:flex-end;align-items:flex-end">' +
            '<button class="btn btn-emerald" id="btnAddProxies" type="button">➕ Thêm vào kho Proxy</button>' +
          '</div>' +
        '</div>' +
      '</div>' +

      '<div class="toolbar-card">' +
        '<div class="cell-inline" id="proxyStatBar"></div>' +
        '<div class="toolbar-right">' +
          '<span class="text-dim" style="font-size:12px">Kiểm tới:</span>' +
          '<select class="select" id="proxyCheckServer"></select>' +
          '<button class="btn btn-gold" id="btnCheckAllProxies" type="button">⚡ Kiểm tra tất cả Proxy</button>' +
        '</div>' +
      '</div>' +

      '<div class="table-card"><div class="table-scroll">' +
        '<table class="data-table">' +
          '<thead><tr><th>Loại</th><th>Địa Chỉ</th><th>Tài Khoản</th><th>Trạng Thái</th><th>Độ Trễ</th><th>Kiểm Lúc</th><th>Thao Tác</th></tr></thead>' +
          '<tbody id="proxyTableBody"></tbody>' +
        '</table>' +
      '</div></div>';

    document.getElementById('btnAddProxies').addEventListener('click', async () => {
      const ta = document.getElementById('proxyLines');
      const lines = ta.value.trim();
      if (!lines) {
        window.CskbToast('Vui lòng dán ít nhất 1 dòng Proxy!', 'warn');
        return;
      }
      const btn = document.getElementById('btnAddProxies');
      btn.disabled = true;
      try {
        const res = await window.CskbApi.addProxies({
          lines,
          default_type: document.getElementById('proxyDefaultType').value
        });
        if (res && Array.isArray(res.proxies)) {
          S.data.proxies = res.proxies;
        } else {
          S.data.proxies = await window.CskbApi.getProxies();
        }
        ta.value = '';
        renderTable();
        if (window.CskbApp) window.CskbApp.updateNavBadges();
        window.CskbToast('Đã thêm ' + (res && res.added ? res.added : 'mới') + ' Proxy!', 'success');
      } catch (err) {
        window.CskbToast(err.message || 'Lỗi thêm Proxy', 'error');
      } finally {
        btn.disabled = false;
      }
    });

    document.getElementById('btnCheckAllProxies').addEventListener('click', () => runCheck([]));

    document.getElementById('proxyTableBody').addEventListener('click', async (e) => {
      const btnCheck = e.target.closest('[data-check-proxy]');
      if (btnCheck) {
        runCheck([btnCheck.getAttribute('data-check-proxy')]);
        return;
      }
      const btnDel = e.target.closest('[data-del-proxy]');
      if (btnDel) {
        const id = btnDel.getAttribute('data-del-proxy');
        try {
          await window.CskbApi.deleteProxy(id);
          S.data.proxies = S.data.proxies.filter((p) => p.id !== id);
          renderTable();
          if (window.CskbApp) window.CskbApp.updateNavBadges();
          window.CskbToast('Đã xóa Proxy!', 'success');
        } catch (err) {
          window.CskbToast(err.message || 'Lỗi xóa Proxy', 'error');
        }
      }
    });
  }

  function render() {
    mount();
    syncServerOptions();
    renderTable();
  }

  window.CskbTabProxies = { render };
})();
