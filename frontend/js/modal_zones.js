/* MOD X · H TEAM — Auto Up CSKB 24/7 | Modal Chia Khu Không Trùng Cho Acc Up */
(function () {
  'use strict';

  const S = window.CskbState;
  const esc = S.escapeHtml;

  function openDistributeZonesModal(defaultServer) {
    const root = document.getElementById('modalRoot');
    const svOpts = '<option value="all">Tất cả Server</option>' +
      S.data.servers.map((sv) =>
        '<option value="' + esc(sv.id) + '"' + (sv.id === defaultServer ? ' selected' : '') + '>' + esc(sv.name) + '</option>'
      ).join('');

    root.innerHTML =
      '<div class="modal-backdrop" id="modalBackdrop">' +
        '<div class="modal">' +
          '<div class="modal-head">' +
            '<div class="modal-title">🔀 Chia Khu Acc Up (Chống Up Chung 1 Khu)</div>' +
            '<button class="modal-close" id="btnCloseModal" type="button">✕</button>' +
          '</div>' +
          '<div class="modal-body">' +
            '<div class="form-grid">' +
              '<div class="field">' +
                '<label>Chọn Server cần chia</label>' +
                '<select class="select" id="dzServer">' + svOpts + '</select>' +
              '</div>' +
              '<div class="field">' +
                '<label>Kiểu phân khu</label>' +
                '<select class="select" id="dzMode">' +
                  '<option value="sequential">Chia dải khu riêng (K2, K3, K4...)</option>' +
                  '<option value="auto_split">Tự tách khu vắng real-time (-1)</option>' +
                '</select>' +
              '</div>' +
              '<div class="field field-full" id="dzStartWrap">' +
                '<label>Khu bắt đầu (khuyên dùng từ 2 để né K0/K1 đông người)</label>' +
                '<input class="input" id="dzStartZone" type="number" min="0" max="60" value="2">' +
              '</div>' +
            '</div>' +
            '<div class="preview-box" id="dzPreview"></div>' +
          '</div>' +
          '<div class="modal-foot">' +
            '<button class="btn btn-secondary" id="btnCancelModal" type="button">Đóng</button>' +
            '<button class="btn btn-sky" id="btnApplyZones" type="button">🔀 Áp Dụng Chia Khu</button>' +
          '</div>' +
        '</div>' +
      '</div>';

    const close = () => { root.innerHTML = ''; };
    document.getElementById('btnCloseModal').addEventListener('click', close);
    document.getElementById('btnCancelModal').addEventListener('click', close);
    document.getElementById('modalBackdrop').addEventListener('click', (e) => {
      if (e.target.id === 'modalBackdrop') close();
    });

    function refreshPreview() {
      const sv = document.getElementById('dzServer').value;
      const mode = document.getElementById('dzMode').value;
      const startZone = Math.max(0, Math.min(60, parseInt(document.getElementById('dzStartZone').value, 10) || 0));
      document.getElementById('dzStartWrap').style.display = mode === 'sequential' ? 'flex' : 'none';

      const farmers = S.data.accounts.filter((r) =>
        r.account.role === 'farmer' && (sv === 'all' || r.account.server === sv)
      );
      const box = document.getElementById('dzPreview');
      if (farmers.length === 0) {
        box.innerHTML = '<span class="text-orange">⚠️ Không có Acc Up nào thuộc Server đã chọn.</span>';
        return;
      }

      const defMap = S.data.settings.farm_map_id || 92;
      if (mode === 'auto_split') {
        box.innerHTML =
          '<div>Đã chọn <b class="text-sky">' + farmers.length + ' Acc Up</b> → đặt về <b>Tự tách khu vắng (-1)</b>.</div>' +
          '<div class="text-dim" style="margin-top:4px">Khi chạy song song cùng Map &amp; Server, QLTK sẽ tự quét khu 0 người và đẩy acc trùng sang khu trống khác ngay lập tức.</div>';
        return;
      }

      const groupCounter = {};
      const lines = farmers.slice(0, 10).map((r) => {
        const a = r.account;
        const mId = (a.farm_map_id != null && a.farm_map_id >= 0) ? a.farm_map_id : defMap;
        const key = a.server + '#' + mId;
        const z = groupCounter[key] !== undefined ? groupCounter[key] : startZone;
        groupCounter[key] = z + 1;
        return '<span class="badge badge-muted" style="margin:2px 4px 2px 0">' +
          esc(S.getServerShort(a.server)) + ' · ' + esc(S.maskUser(a.username)) +
          ' → <b class="text-sky">K' + z + '</b> (' + esc(S.getMapName(mId)) + ')</span>';
      });
      const more = farmers.length > 10 ? ('<div class="text-muted" style="margin-top:4px">...và ' + (farmers.length - 10) + ' Acc Up khác</div>') : '';
      box.innerHTML =
        '<div style="margin-bottom:6px">Dự kiến chia không trùng cho <b class="text-gold">' + farmers.length + ' Acc Up</b>:</div>' +
        '<div style="display:flex;flex-wrap:wrap">' + lines.join('') + '</div>' + more;
    }

    document.getElementById('dzServer').addEventListener('change', refreshPreview);
    document.getElementById('dzMode').addEventListener('change', refreshPreview);
    document.getElementById('dzStartZone').addEventListener('input', refreshPreview);
    refreshPreview();

    document.getElementById('btnApplyZones').addEventListener('click', async () => {
      const btn = document.getElementById('btnApplyZones');
      btn.disabled = true;
      try {
        const mode = document.getElementById('dzMode').value;
        const res = await window.CskbApi.distributeZones({
          server: document.getElementById('dzServer').value,
          mode,
          start_zone: parseInt(document.getElementById('dzStartZone').value, 10) || 2
        });
        const fresh = await window.CskbApi.getState();
        S.applyStatePayload(fresh);
        if (window.CskbApp) window.CskbApp.renderAll();
        close();
        window.CskbToast(
          mode === 'auto_split'
            ? ('Đã bật Tự tách khu vắng cho ' + res.farmer_count + ' Acc Up!')
            : ('Đã chia khu không trùng cho ' + res.farmer_count + ' Acc Up (từ K' + res.start_zone + ')!'),
          'success'
        );
      } catch (err) {
        window.CskbToast(err.message || 'Lỗi chia khu', 'error');
        btn.disabled = false;
      }
    });
  }

  window.CskbModals = window.CskbModals || {};
  window.CskbModals.openDistributeZonesModal = openDistributeZonesModal;
})();
