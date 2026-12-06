/* MOD X · H TEAM — Auto Up CSKB 24/7 | Modal Quản Lý Danh Sách Server (IP:Port) */
(function () {
  'use strict';

  const S = window.CskbState;
  const esc = S.escapeHtml;

  function openServersModal() {
    let draft = (S.data.servers || []).map((sv) => ({
      id: sv.id || '',
      name: sv.name || '',
      host: sv.host || '',
      port: Number(sv.port) || 14445
    }));

    const bodyHtml =
      '<p class="text-dim" style="margin-bottom:10px;font-size:12.5px">Thêm hoặc chỉnh IP:Port Server riêng (NRO lậu / cụm mới). Các cụm Teamobi mặc định đã có sẵn.</p>' +
      '<div class="table-scroll" style="max-height:320px;margin-bottom:10px">' +
        '<table class="data-table">' +
          '<thead><tr><th style="width:90px">Mã ID</th><th style="width:130px">Tên hiển thị</th><th>Host / IP</th><th style="width:82px">Port</th><th style="width:44px"></th></tr></thead>' +
          '<tbody id="svModalBody"></tbody>' +
        '</table>' +
      '</div>' +
      '<div class="cell-inline" style="justify-content:space-between">' +
        '<button class="btn btn-sm btn-sky" id="btnSvAddRow" type="button">➕ Thêm Server mới</button>' +
        '<button class="btn btn-sm btn-secondary" id="btnSvResetDef" type="button">↩️ Khôi phục mặc định Teamobi</button>' +
      '</div>';

    const footHtml =
      '<button class="btn btn-secondary" id="btnSvCancel" type="button">Đóng</button>' +
      '<button class="btn btn-emerald" id="btnSvSave" type="button">💾 Lưu danh sách Server</button>';

    window.CskbModals.renderModal('🖥️ Quản Lý Danh Sách Server', bodyHtml, footHtml);

    function syncDraftFromDom() {
      const rows = document.querySelectorAll('#svModalBody tr[data-idx]');
      const out = [];
      rows.forEach((tr) => {
        const id = tr.querySelector('.sv-id').value.trim();
        const name = tr.querySelector('.sv-name').value.trim();
        const host = tr.querySelector('.sv-host').value.trim();
        const port = parseInt(tr.querySelector('.sv-port').value, 10) || 14445;
        out.push({ id, name, host, port });
      });
      draft = out;
    }

    function renderRows() {
      const tbody = document.getElementById('svModalBody');
      if (!tbody) return;
      tbody.innerHTML = draft.map((sv, idx) =>
        '<tr data-idx="' + idx + '">' +
          '<td><input class="input sv-id" style="width:100%;padding:4px 6px" value="' + esc(sv.id) + '" placeholder="sv_custom"></td>' +
          '<td><input class="input sv-name" style="width:100%;padding:4px 6px" value="' + esc(sv.name) + '" placeholder="Server Mới"></td>' +
          '<td><input class="input sv-host" style="width:100%;padding:4px 6px" value="' + esc(sv.host) + '" placeholder="1.2.3.4 hoặc domain"></td>' +
          '<td><input class="input sv-port" type="number" min="1" max="65535" style="width:100%;padding:4px 6px" value="' + (sv.port || 14445) + '"></td>' +
          '<td><button class="btn btn-xs btn-ghost sv-del" data-idx="' + idx + '" type="button" title="Xóa">🗑️</button></td>' +
        '</tr>'
      ).join('');
    }

    renderRows();

    document.getElementById('svModalBody').addEventListener('click', (e) => {
      const btn = e.target.closest('.sv-del');
      if (!btn) return;
      syncDraftFromDom();
      const idx = parseInt(btn.dataset.idx, 10);
      if (!isNaN(idx)) {
        draft.splice(idx, 1);
        renderRows();
      }
    });

    document.getElementById('btnSvAddRow').addEventListener('click', () => {
      syncDraftFromDom();
      draft.push({ id: 'custom_' + (draft.length + 1), name: 'Server Riêng', host: '', port: 14445 });
      renderRows();
      const scroll = document.querySelector('#modalRoot .table-scroll');
      if (scroll) scroll.scrollTop = scroll.scrollHeight;
    });

    document.getElementById('btnSvResetDef').addEventListener('click', async () => {
      if (!window.confirm('Khôi phục toàn bộ danh sách Server Teamobi mặc định?')) return;
      try {
        const defs = await window.CskbApi.resetServers();
        if (Array.isArray(defs)) {
          S.data.servers = defs;
          draft = defs.map((s) => Object.assign({}, s));
          renderRows();
          if (window.CskbApp) window.CskbApp.renderAll();
        }
        window.CskbToast('Đã khôi phục danh sách Server mặc định!', 'success');
      } catch (err) {
        window.CskbToast(err.message || 'Lỗi khôi phục Server', 'error');
      }
    });

    document.getElementById('btnSvCancel').addEventListener('click', window.CskbModals.close);

    document.getElementById('btnSvSave').addEventListener('click', async () => {
      syncDraftFromDom();
      const cleaned = draft.filter((s) => s.name || s.host);
      if (cleaned.length === 0) {
        return window.CskbToast('Cần ít nhất 1 Server hợp lệ!', 'warn');
      }
      const btn = document.getElementById('btnSvSave');
      btn.disabled = true;
      try {
        const saved = await window.CskbApi.saveServers(cleaned);
        if (Array.isArray(saved)) S.data.servers = saved;
        window.CskbToast('Đã lưu ' + cleaned.length + ' Server!', 'success');
        window.CskbModals.close();
        if (window.CskbApp) window.CskbApp.renderAll();
      } catch (err) {
        window.CskbToast(err.message || 'Lỗi lưu Server', 'error');
        btn.disabled = false;
      }
    });
  }

  window.CskbModals.openServersModal = openServersModal;
})();
