/* MOD X · H TEAM — Auto Up CSKB 24/7 | Live Trade Monitor Strip */
(function () {
  'use strict';

  const S = window.CskbState;
  const esc = S.escapeHtml;
  let bound = false;

  function formatCountdown(deadlineMs) {
    if (!deadlineMs) return '';
    const sec = Math.max(0, Math.ceil((deadlineMs - Date.now()) / 1000));
    return 'còn ' + sec + 's';
  }

  function bindEvents(el) {
    if (bound || !el) return;
    bound = true;
    el.addEventListener('click', async (e) => {
      const btnOne = e.target.closest('[data-cancel-session]');
      if (btnOne) {
        const sid = btnOne.getAttribute('data-cancel-session');
        try {
          await window.CskbApi.cancelTrade({ session_id: sid });
          window.CskbToast('Đã gửi lệnh hủy phiên giao dịch!', 'warn');
        } catch (err) {
          window.CskbToast(err.message || 'Không hủy được phiên', 'error');
        }
        return;
      }
      if (e.target.id === 'btnCancelAllTrades') {
        if (!window.confirm('Hủy toàn bộ phiên giao dịch đang chạy và hàng đợi?')) return;
        try {
          await window.CskbApi.cancelTrade({ all: true });
          window.CskbToast('Đã hủy toàn bộ phiên giao dịch!', 'warn');
        } catch (err) {
          window.CskbToast(err.message || 'Lỗi hủy phiên', 'error');
        }
      }
    });
  }

  function render() {
    const el = document.getElementById('liveTradeStrip');
    if (!el) return;
    bindEvents(el);

    const trade = S.data.trade || { active_sessions: [], queue: [] };
    const sessions = trade.active_sessions || [];
    const queue = trade.queue || [];

    if (sessions.length === 0 && queue.length === 0) {
      const meetMap = S.getMapName(S.data.settings.meet_map_id);
      const meetZone = S.data.settings.meet_zone_id >= 0 ? ('Khu ' + S.data.settings.meet_zone_id) : 'Tự tìm khu vắng chung';
      el.className = 'trade-strip';
      el.innerHTML =
        '<div class="trade-strip-idle">' +
          '<span>📡 <b>Đài Điều Phối Giao Dịch:</b> Đang trực 24/7 · Chưa có phiên giao dịch nào</span>' +
          '<span>Điểm hẹn: <b class="text-gold">' + esc(meetMap) + '</b> (' + esc(meetZone) + ')</span>' +
        '</div>';
      return;
    }

    el.className = 'trade-strip active-busy';
    const sessionRows = sessions.map((s) => {
      const isCskb = s.kind === 'deposit_cskb' || s.item_id === 380;
      const itemLabel = isCskb ? 'CSKB' : 'Máy Dò';
      const arrowCls = isCskb ? 'trade-arrow-cskb' : 'trade-arrow-maydo';
      const mapLabel = S.getMapName(s.meet_map_id);
      const zoneLabel = s.meet_zone_id >= 0 ? ('K' + s.meet_zone_id) : 'Đang tìm khu vắng';
      const stageLabel = S.getTradeStageLabel(s.stage);
      const cd = formatCountdown(s.deadline_at);

      return '<div class="trade-session-row">' +
        '<div class="trade-flow">' +
          '<span class="sv-pill">' + esc(S.getServerShort(s.server)) + '</span>' +
          '<b>' + esc(s.giver_name || s.giver_id) + '</b>' +
          '<span class="trade-arrow ' + arrowCls + '">──[' + S.formatNumber(s.planned_qty) + ' ' + itemLabel + ']──▶</span>' +
          '<b>' + esc(s.receiver_name || s.receiver_id) + '</b>' +
          '<span class="text-dim">· ' + esc(mapLabel) + ' ' + esc(zoneLabel) + '</span>' +
          '<span class="badge badge-gold">' + esc(stageLabel) + '</span>' +
          (cd ? '<span class="text-muted mono" data-deadline="' + s.deadline_at + '">' + cd + '</span>' : '') +
        '</div>' +
        '<button class="btn btn-xs btn-danger" data-cancel-session="' + esc(s.session_id) + '" type="button">✖ Hủy phiên</button>' +
      '</div>';
    }).join('');

    const queueHtml = queue.length > 0
      ? '<div class="trade-queue-bar">' +
          '<span class="text-dim" style="font-weight:700">⏳ Hàng đợi (' + queue.length + '):</span>' +
          queue.map((q) => {
            const label = q.kind === 'deposit_cskb'
              ? ('Giao ' + S.formatNumber(q.desired_qty || q.bag_cskb) + ' CSKB')
              : ('Bơm ' + S.formatNumber(q.desired_qty) + ' Máy Dò');
            return '<span class="queue-chip"><span class="sv-pill">' + esc(S.getServerShort(q.server)) + '</span> ' +
              esc(q.char_name || q.username || q.account_id) + ' · ' + label + '</span>';
          }).join('') +
        '</div>'
      : '';

    el.innerHTML =
      '<div class="trade-strip-head">' +
        '<div class="trade-strip-title"><span class="pulse-dot"></span><span>Đài Giao Dịch Đang Hoạt Động (' + sessions.length + ' phiên · ' + queue.length + ' chờ)</span></div>' +
        '<button class="btn btn-xs btn-danger-outline" id="btnCancelAllTrades" type="button">Hủy tất cả phiên</button>' +
      '</div>' +
      '<div class="trade-session-list">' + (sessionRows || '<div class="text-dim">Đang điều phối cặp giao dịch kế tiếp...</div>') + '</div>' +
      queueHtml;
  }

  function updateCountdownsOnly() {
    document.querySelectorAll('#liveTradeStrip [data-deadline]').forEach((n) => {
      const dl = Number(n.getAttribute('data-deadline')) || 0;
      n.textContent = formatCountdown(dl);
    });
  }

  window.CskbTradeStrip = { render, updateCountdownsOnly };
})();
