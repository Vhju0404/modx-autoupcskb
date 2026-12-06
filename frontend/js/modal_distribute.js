/* MOD X · H TEAM — Auto Up CSKB 24/7 | Modal ⚖️ Chia đều Máy Dò */
(function () {
  'use strict';

  const S = window.CskbState;
  const esc = S.escapeHtml;

  function calcServerStats(serverId) {
    const suppliers = S.data.accounts.filter((r) => r.account.role === 'supplier' && r.account.server === serverId);
    const farmers = S.data.accounts.filter((r) => r.account.role === 'farmer' && r.account.server === serverId);
    let totalMaydo = 0;
    suppliers.forEach((r) => {
      const st = S.getStock(r);
      if (!st.isEmpty && st.effectiveMaydo > 0) {
        totalMaydo += st.effectiveMaydo;
      }
    });
    return { serverId, suppliers, farmers, totalMaydo };
  }

  function calcQuotaPreview(total, count, maxStack) {
    if (count <= 0 || total <= 0) {
      return { quota: 0, rem: Math.max(0, total) };
    }
    const quota = Math.min(maxStack, Math.max(1, Math.floor(total / count)));
    const rem = Math.max(0, total - quota * count);
    return { quota, rem };
  }

  function openDistributeModal(preselectServer) {
    const M = window.CskbModals;
    const activeServers = Array.from(new Set(
      S.data.accounts.filter((r) => r.account.role === 'farmer').map((r) => r.account.server)
    ));
    const initialSv = (preselectServer && preselectServer !== 'all')
      ? preselectServer
      : (activeServers.length === 1 ? activeServers[0] : '__ALL__');

    const bodyHtml =
      '<div class="form-grid">' +
        '<div class="field">' +
          '<label for="distServer">Chọn Server chia Máy Dò</label>' +
          '<select class="select" id="distServer">' + M.serverOptionsHtml(initialSv, true) + '</select>' +
        '</div>' +
        '<div class="field">' +
          '<label for="distOverride">Ghi đè tổng số muốn chia (0 = tự lấy kho Bơm)</label>' +
          '<input class="input" id="distOverride" type="number" min="0" value="0" placeholder="0 = tự cộng từ Acc Bơm">' +
        '</div>' +
      '</div>' +
      '<div id="distSupplierInfo" class="field-hint"></div>' +
      '<div id="distFarmerWrap"></div>' +
      '<div class="preview-box" id="distPreview"></div>';

    const footHtml =
      '<button class="btn btn-secondary" id="btnDistCancel" type="button">Hủy</button>' +
      '<button class="btn btn-gold" id="btnDistApply" type="button">⚖️ Áp dụng chia đều</button>';

    M.renderModal('⚖️ Chia đều Máy Dò cho Acc Up', bodyHtml, footHtml);

    const selSv = document.getElementById('distServer');
    const inpOv = document.getElementById('distOverride');
    const infoEl = document.getElementById('distSupplierInfo');
    const farmerWrap = document.getElementById('distFarmerWrap');
    const previewEl = document.getElementById('distPreview');
    const btnApply = document.getElementById('btnDistApply');
    const maxStack = Math.max(1, Number(S.data.settings.max_stack) || 999);

    function renderFarmersCheck() {
      const sv = selSv.value;
      if (sv === '__ALL__') {
        farmerWrap.innerHTML = '';
        updatePreview();
        return;
      }
      const st = calcServerStats(sv);
      if (st.farmers.length === 0) {
        farmerWrap.innerHTML = '<div class="field-hint text-red">Server này chưa có Acc Up nào.</div>';
        updatePreview();
        return;
      }
      farmerWrap.innerHTML =
        '<label style="font-size:12px;font-weight:600;color:var(--text-dim);display:block;margin-bottom:4px">Chọn Acc Up nhận chia (' + st.farmers.length + ' acc):</label>' +
        '<div class="farmer-check-list">' +
          st.farmers.map((r) => {
            const name = r.account.char_name || S.maskUser(r.account.username);
            return '<label class="farmer-check-item">' +
              '<input type="checkbox" class="dist-farmer-cb" value="' + esc(r.account.id) + '" checked>' +
              '<span>' + esc(name) + ' <span class="text-muted">(hiện: ' + (r.account.maydo_quota || 'MĐ') + ')</span></span>' +
            '</label>';
          }).join('') +
        '</div>';
      farmerWrap.querySelectorAll('.dist-farmer-cb').forEach((cb) => cb.addEventListener('change', updatePreview));
      updatePreview();
    }

    function updatePreview() {
      const sv = selSv.value;
      const overrideVal = Math.max(0, parseInt(inpOv.value, 10) || 0);

      if (sv === '__ALL__') {
        if (activeServers.length === 0) {
          infoEl.textContent = 'Chưa có Acc Up nào trong hệ thống.';
          previewEl.innerHTML = '<span class="text-red">Hãy thêm ít nhất 1 Acc Up trước khi chia đều.</span>';
          btnApply.disabled = true;
          return;
        }
        const lines = [];
        let validCount = 0;
        activeServers.forEach((sid) => {
          const st = calcServerStats(sid);
          const total = overrideVal > 0 ? overrideVal : st.totalMaydo;
          const pv = calcQuotaPreview(total, st.farmers.length, maxStack);
          if (total > 0 && st.farmers.length > 0) validCount++;
          lines.push('<b>' + esc(S.getServerShort(sid)) + ':</b> Tổng ' + S.formatNumber(total) +
            ' Máy Dò ÷ ' + st.farmers.length + ' Acc Up = <b class="text-gold">' + S.formatNumber(pv.quota) +
            ' cái/acc</b> (trần ' + maxStack + (pv.rem > 0 ? ', dư ' + S.formatNumber(pv.rem) : '') + ')');
        });
        infoEl.textContent = 'Sẽ áp dụng chia riêng theo từng Server đang có Acc Up (' + activeServers.length + ' Server).';
        previewEl.innerHTML = lines.join('<br>');
        btnApply.disabled = validCount === 0;
        return;
      }

      const st = calcServerStats(sv);
      const checkedIds = Array.from(farmerWrap.querySelectorAll('.dist-farmer-cb:checked')).map((c) => c.value);
      const count = checkedIds.length;
      const total = overrideVal > 0 ? overrideVal : st.totalMaydo;

      infoEl.innerHTML = 'Kho <b>' + esc(S.getServerName(sv)) + '</b>: <b>' + st.suppliers.length +
        ' Acc Bơm</b> đang có tổng <b class="text-sky">' + S.formatNumber(st.totalMaydo) + ' Máy Dò</b>.';

      if (count === 0) {
        previewEl.innerHTML = '<span class="text-red">Chưa chọn Acc Up nào để chia.</span>';
        btnApply.disabled = true;
        return;
      }
      if (total <= 0) {
        previewEl.innerHTML = '<span class="text-red">Tổng Máy Dò bằng 0. Hãy nhập tồn dự kiến cho Acc Bơm hoặc nhập ô "Ghi đè tổng số muốn chia".</span>';
        btnApply.disabled = true;
        return;
      }

      const pv = calcQuotaPreview(total, count, maxStack);
      previewEl.innerHTML =
        'Tổng <b class="text-sky">' + S.formatNumber(total) + ' Máy Dò</b> ÷ <b>' + count + ' Acc Up</b> = ' +
        '<b class="text-gold">' + S.formatNumber(pv.quota) + ' cái / acc</b> (trần ' + maxStack + ')' +
        (pv.rem > 0 ? ' · <span class="text-dim">Dư ' + S.formatNumber(pv.rem) + ' cái</span>' : '');
      btnApply.disabled = false;
    }

    selSv.addEventListener('change', renderFarmersCheck);
    inpOv.addEventListener('input', updatePreview);
    document.getElementById('btnDistCancel').addEventListener('click', M.close);

    btnApply.addEventListener('click', async () => {
      const sv = selSv.value;
      const overrideVal = Math.max(0, parseInt(inpOv.value, 10) || 0);
      btnApply.disabled = true;
      try {
        if (sv === '__ALL__') {
          let updatedTotal = 0;
          for (let i = 0; i < activeServers.length; i++) {
            const sid = activeServers[i];
            const st = calcServerStats(sid);
            const useTotal = overrideVal > 0 ? overrideVal : st.totalMaydo;
            if (useTotal <= 0 || st.farmers.length === 0) continue;
            const res = await window.CskbApi.distributeMaydo({
              server: sid,
              total_override: overrideVal,
              account_ids: []
            });
            updatedTotal += (res && res.updated_ids) ? res.updated_ids.length : st.farmers.length;
          }
          window.CskbToast('Đã chia đều Máy Dò cho ' + updatedTotal + ' Acc Up trên các Server!', 'success');
        } else {
          const allCbs = Array.from(farmerWrap.querySelectorAll('.dist-farmer-cb'));
          const checkedIds = allCbs.filter((c) => c.checked).map((c) => c.value);
          const sendIds = (checkedIds.length === allCbs.length) ? [] : checkedIds;
          const res = await window.CskbApi.distributeMaydo({
            server: sv,
            total_override: overrideVal,
            account_ids: sendIds
          });
          window.CskbToast(
            'Đã chia ' + S.formatNumber(res.quota_per_farmer) + ' Máy Dò/acc cho ' +
            res.farmer_count + ' Acc Up (' + S.getServerShort(sv) + ')!',
            'success'
          );
        }
        M.close();
        if (window.CskbApp && window.CskbApp.refreshState) await window.CskbApp.refreshState();
      } catch (err) {
        window.CskbToast(err.message || 'Không chia đều được Máy Dò', 'error');
        btnApply.disabled = false;
      }
    });

    renderFarmersCheck();
  }

  window.CskbModals.openDistributeModal = openDistributeModal;
})();
