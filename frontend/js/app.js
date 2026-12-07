/* MOD X · H TEAM — Auto Up CSKB 24/7 | Main App Controller, KPIs, SSE & Log Drawer */
(function () {
  'use strict';

  const S = window.CskbState;
  const esc = S.escapeHtml;
  const MAX_LOGS = 300;
  let logFilter = 'ALL';

  const TAB_META = {
    accounts: {
      title: 'Bảng Điều Khiển 3 Vai (Acc Up · Acc Chứa · Acc Bơm)',
      hint: 'Acc Chứa & Acc Bơm tự ngủ đông, chỉ dậy khi có chuyến giao dịch'
    },
    settings: {
      title: 'Cài Đặt Auto Up CSKB 24/7',
      hint: 'Lưu cài đặt sẽ tự động áp dụng ngay xuống các cửa sổ game đang mở'
    },
    history: {
      title: 'Lịch Sử Giao CSKB & Bơm Máy Dò',
      hint: 'Theo dõi từng chuyến giao dịch thành công, số lượng và tồn kho sau giao dịch'
    },
    proxies: {
      title: 'Quản Lý Proxy HTTP / SOCKS5',
      hint: 'Gán Proxy tĩnh riêng từng tài khoản và kiểm tra tốc độ kết nối tới Server'
    }
  };

  function showToast(message, type) {
    const root = document.getElementById('toastRoot');
    if (!root) return;
    const div = document.createElement('div');
    div.className = 'toast toast-' + (type || 'info');
    div.textContent = String(message || '');
    root.appendChild(div);
    setTimeout(() => {
      div.style.opacity = '0';
      div.style.transition = 'opacity 0.2s ease';
      setTimeout(() => div.remove(), 220);
    }, 3400);
  }
  window.CskbToast = showToast;

  function renderBrand() {
    const b = S.data.brand || {};
    const t1 = document.getElementById('brandT1');
    const t2 = document.getElementById('brandT2');
    const sub = document.getElementById('brandSub');
    const img = document.getElementById('brandGlyph');
    const fb = document.getElementById('brandFallback');
    const banner = document.getElementById('integrityBanner');

    if (t1 && b.t1) t1.textContent = b.t1;
    if (t2 && b.t2) t2.textContent = b.t2;
    // Luôn hiển thị đúng nhãn CSKB, không dùng chuỗi cũ của sản phẩm khác
    if (sub) sub.textContent = 'Auto Up CSKB 24/7';
    document.title = 'MOD X · H TEAM — Auto Up CSKB 24/7';

    if (img && b.glyph && b.glyph.indexOf('data:image/') === 0) {
      img.src = b.glyph;
      img.style.display = 'block';
      if (fb) fb.style.display = 'none';
    }
    if (banner) {
      banner.classList.toggle('hidden', b.ok !== false);
    }
    const maintEl = document.getElementById('maintBanner');
    if (maintEl) {
      const inMaint = Boolean(S.data.summary && S.data.summary.in_maintenance);
      maintEl.classList.toggle('hidden', !inMaint);
      if (inMaint) {
        maintEl.textContent = '🌙 ' + ((S.data.summary && S.data.summary.maint_reason) || 'Server đang bảo trì — tự dò mở lại mỗi 60s');
      }
    }

    const ports = document.getElementById('portInfo');
    if (ports) {
      const wp = (S.data.summary && S.data.summary.web_port) || S.data.settings.web_port || 20299;
      const sp = (S.data.summary && S.data.summary.socket_port) || S.data.settings.socket_port || 20298;
      ports.textContent = 'Web :' + wp + ' · Hub :' + sp;
    }
  }

  function renderKpis() {
    const k = S.computeKpis();
    const set = (id, text) => { const el = document.getElementById(id); if (el) el.textContent = text; };

    set('kpiTotalCskb', S.formatNumber(k.totalCSKB));
    set('kpiTotalCskbSub', 'Up: ' + S.formatNumber(k.farmerCSKB) + ' · Kho Chứa: ' + S.formatNumber(k.storageCSKB));

    set('kpiTotalMaydo', S.formatNumber(k.totalMaydo));
    set('kpiTotalMaydoSub', 'Up: ' + S.formatNumber(k.farmerMaydo) + ' · Kho Bơm: ' + S.formatNumber(k.supplierMaydo));

    set('kpiRunningFarmers', k.runningFarmers + ' / ' + k.totalFarmers);
    set('kpiRunningFarmersSub', 'Đang kết nối game: ' + k.connectedFarmers);

    set('kpiAvailStorage', k.availStorages + ' / ' + k.totalStorages);
    set('kpiAvailStorageSub', 'Còn nhận được: +' + S.formatNumber(k.totalRemainCap) + ' viên');

    set('kpiTradeStatus', k.activeTrades + ' / ' + k.queuedTrades);
    set('kpiTradeStatusSub', 'Đang giao dịch: ' + k.activeTrades + ' · Xếp hàng: ' + k.queuedTrades);
  }

  function updateNavBadges() {
    const set = (id, v) => { const el = document.getElementById(id); if (el) el.textContent = v; };
    set('navCountAccounts', S.data.accounts.length);
    set('navCountHistory', S.data.history.length);
    set('navCountProxies', S.data.proxies.length);
    set('logCountPill', S.data.logs.length + ' dòng');
    set('logUnreadBadge', S.data.unreadLogs);
  }

  function syncPrivacyButton() {
    const btn = document.getElementById('btnTogglePrivacy');
    if (!btn) return;
    const on = Boolean(S.data.settings.privacy_mode);
    btn.classList.toggle('active-toggle', on);
    btn.textContent = on ? '🙈 Đang Ẩn Tên' : '👁 Ẩn Tên';
  }

  function renderActiveTab() {
    const tab = S.data.activeTab;
    if (tab === 'accounts' && window.CskbTabAccounts) window.CskbTabAccounts.render();
    if (tab === 'settings' && window.CskbTabSettings) window.CskbTabSettings.render(false);
    if (tab === 'history' && window.CskbTabHistory) window.CskbTabHistory.render();
    if (tab === 'proxies' && window.CskbTabProxies) window.CskbTabProxies.render();
  }

  function syncStartFarmersBtn() {
    const btn = document.getElementById('btnStartAllFarmers');
    if (!btn) return;
    const sv = S.data.filters.server;
    btn.textContent = (sv && sv !== 'all')
      ? ('▶ Chạy Acc Up (' + S.getServerShort(sv) + ')')
      : '▶ Chạy Tất Cả Acc Up';
  }

  function syncWindowSizeButton() {
    const btn = document.getElementById('btnWindowSize');
    if (!btn) return;
    const w = Number(S.data.settings.window_width) || 380;
    const h = Number(S.data.settings.window_height) || 240;
    btn.textContent = '📐 ' + w + '×' + h;
  }

  function renderAll() {
    renderBrand();
    renderKpis();
    updateNavBadges();
    syncPrivacyButton();
    syncWindowSizeButton();
    syncStartFarmersBtn();
    renderActiveTab();
  }

  function switchTab(tabName) {
    if (!TAB_META[tabName]) return;
    S.data.activeTab = tabName;
    document.querySelectorAll('#mainNav .nav-item').forEach((btn) => {
      btn.classList.toggle('active', btn.dataset.tab === tabName);
    });
    document.querySelectorAll('.tab-panel').forEach((sec) => {
      sec.classList.toggle('active', sec.id === 'tab-' + tabName);
    });
    const meta = TAB_META[tabName];
    document.getElementById('pageTitle').textContent = meta.title;
    document.getElementById('pageHint').textContent = meta.hint;
    renderActiveTab();
  }

  function renderLogs() {
    const listEl = document.getElementById('logList');
    if (!listEl) return;
    const rows = S.data.logs.filter((l) => logFilter === 'ALL' || l.level === logFilter);
    if (rows.length === 0) {
      listEl.innerHTML = '<div class="text-muted" style="padding:8px 0">Chưa có dòng nhật ký nào.</div>';
      return;
    }
    listEl.innerHTML = rows.map((l) => {
      const lvl = esc(l.level || 'INFO');
      const timeTxt = esc(l.time || S.formatTime(l.timestamp));
      const accTxt = l.account ? ('<span class="log-acc">[' + esc(l.account) + ']</span>') : '';
      return '<div class="log-line">' +
        '<span class="log-time">' + timeTxt + '</span>' +
        '<span class="log-lvl log-lvl-' + lvl + '">' + lvl + '</span>' +
        accTxt +
        '<span class="log-msg">' + esc(l.message) + '</span>' +
      '</div>';
    }).join('');
    listEl.scrollTop = listEl.scrollHeight;
  }

  function pushLog(entry) {
    if (!entry) return;
    S.data.logs.push(entry);
    if (S.data.logs.length > MAX_LOGS) S.data.logs.splice(0, S.data.logs.length - MAX_LOGS);
    const drawer = document.getElementById('logDrawer');
    if (drawer && drawer.classList.contains('collapsed')) {
      S.data.unreadLogs++;
    }
    updateNavBadges();
    if (drawer && !drawer.classList.contains('collapsed')) renderLogs();
  }

  function toggleLogDrawer() {
    const drawer = document.getElementById('logDrawer');
    const btn = document.getElementById('btnCollapseLogs');
    if (!drawer) return;
    const isCollapsed = drawer.classList.toggle('collapsed');
    if (btn) btn.textContent = isCollapsed ? '▲ Mở rộng' : '▼ Thu gọn';
    if (!isCollapsed) {
      S.data.unreadLogs = 0;
      updateNavBadges();
      renderLogs();
    }
  }

  function setSseBadge(status) {
    S.data.sseStatus = status;
    const dot = document.getElementById('sseDot');
    const txt = document.getElementById('sseStatusText');
    if (!dot || !txt) return;
    dot.className = 'status-dot ' + (status === 'online' ? 'dot-online' : (status === 'reconnecting' ? 'dot-warn' : 'dot-offline'));
    txt.textContent = status === 'online' ? 'Trực tuyến (SSE)' : (status === 'reconnecting' ? 'Đang kết nối lại...' : 'Đang khởi động...');
  }

  async function refreshState() {
    try {
      const snap = await window.CskbApi.getState();
      S.applySnapshot(snap);
      renderAll();
    } catch (err) {
      showToast(err.message || 'Không tải được trạng thái hệ thống', 'error');
    }
  }

  async function loadInitialData() {
    await refreshState();
    try {
      const [hist, logs] = await Promise.all([
        window.CskbApi.getHistory({ limit: 200 }).catch(() => []),
        window.CskbApi.getLogs(200).catch(() => [])
      ]);
      if (Array.isArray(hist)) S.data.history = hist;
      if (Array.isArray(logs)) S.data.logs = logs.slice(-MAX_LOGS);
      updateNavBadges();
      if (S.data.activeTab === 'history' && window.CskbTabHistory) window.CskbTabHistory.render();
    } catch (_) {}
  }

  function bindGlobalControls() {
    document.getElementById('mainNav').addEventListener('click', (e) => {
      const btn = e.target.closest('.nav-item');
      if (btn && btn.dataset.tab) switchTab(btn.dataset.tab);
    });

    document.getElementById('btnStartAllFarmers').addEventListener('click', () => {
      const sv = S.data.filters.server && S.data.filters.server !== 'all' ? S.data.filters.server : '';
      const tag = sv ? (' (' + S.getServerShort(sv) + ')') : '';
      openRunModePicker('Chạy Tất Cả Acc Up' + tag, async (headless) => {
        try {
          const res = await window.CskbApi.startAllFarmers(sv, headless);
          const modeTxt = headless ? 'ẩn tab (~1MB/acc)' : 'hiện tab';
          showToast('Đang khởi chạy ' + (res && res.started != null ? res.started : '') + ' Acc Up ' + modeTxt + tag + ' (Acc Chứa/Bơm giữ ngủ đông)!', 'success');
        } catch (err) { showToast(err.message || 'Lỗi khởi chạy Acc Up', 'error'); }
      });
    });
    const btnSv = document.getElementById('btnManageServers');
    if (btnSv) {
      btnSv.addEventListener('click', () => {
        if (window.CskbModals && window.CskbModals.openServersModal) window.CskbModals.openServersModal();
      });
    }

    document.getElementById('btnStopAll').addEventListener('click', async () => {
      if (!window.confirm('Dừng toàn bộ tab game đang mở và hủy mọi phiên giao dịch?')) return;
      try {
        const res = await window.CskbApi.stopAll();
        showToast('Đã dừng ' + (res && res.stopped != null ? res.stopped : 'toàn bộ') + ' tab game!', 'warn');
      } catch (err) { showToast(err.message || 'Lỗi dừng tab', 'error'); }
    });

    const btnSize = document.getElementById('btnWindowSize');
    if (btnSize) {
      btnSize.addEventListener('click', () => {
        if (window.CskbModals && window.CskbModals.openWindowSizeModal) window.CskbModals.openWindowSizeModal();
      });
    }

    document.getElementById('btnArrangeWindows').addEventListener('click', async () => {
      try {
        const res = await window.CskbApi.arrangeWindows();
        showToast('Đã xếp gọn ' + (res && res.count != null ? res.count : '') + ' cửa sổ game!', 'info');
      } catch (err) { showToast(err.message || 'Không xếp được cửa sổ', 'error'); }
    });

    document.getElementById('btnTogglePrivacy').addEventListener('click', async () => {
      const next = !S.data.settings.privacy_mode;
      S.data.settings.privacy_mode = next;
      syncPrivacyButton();
      renderActiveTab();
      try {
        await window.CskbApi.saveSettings(S.data.settings);
      } catch (_) {}
    });

    document.getElementById('btnToggleLogs').addEventListener('click', toggleLogDrawer);
    document.getElementById('btnCollapseLogs').addEventListener('click', (e) => {
      e.stopPropagation();
      toggleLogDrawer();
    });
    document.getElementById('logDrawerHead').addEventListener('click', (e) => {
      if (e.target.closest('select') || e.target.closest('button')) return;
      toggleLogDrawer();
    });
    document.getElementById('logLevelFilter').addEventListener('change', (e) => {
      logFilter = e.target.value;
      renderLogs();
    });
    document.getElementById('btnClearLogs').addEventListener('click', (e) => {
      e.stopPropagation();
      S.data.logs = [];
      S.data.unreadLogs = 0;
      updateNavBadges();
      renderLogs();
    });
  }

  function startRealtime() {
    window.CskbApi.connectSSE({
      onStatus: setSseBadge,
      onReconnect: () => { refreshState(); },
      onState: (snap) => {
        S.applySnapshot(snap);
        renderAll();
      },
      onAccount: (row) => {
        S.upsertAccountRow(row);
        renderKpis();
        updateNavBadges();
        if (S.data.activeTab === 'accounts' && window.CskbTabAccounts) {
          window.CskbTabAccounts.render();
        }
        if (S.data.activeTab === 'settings' && window.CskbSettingsExtra && window.CskbSettingsExtra.refreshLiveSkillsOnly) {
          window.CskbSettingsExtra.refreshLiveSkillsOnly();
        }
      },
      onTrade: (tradeSnap) => {
        if (tradeSnap) S.data.trade = tradeSnap;
        renderKpis();
        if (S.data.activeTab === 'accounts' && window.CskbTabAccounts) {
          window.CskbTabAccounts.renderTradeStrip();
        }
      },
      onHistory: (rec) => {
        if (!rec || !rec.id) return;
        S.data.history = [rec].concat(S.data.history.filter((x) => x.id !== rec.id)).slice(0, 500);
        updateNavBadges();
        if (S.data.activeTab === 'history' && window.CskbTabHistory) {
          window.CskbTabHistory.render();
        }
      },
      onLog: pushLog
    });

    // Cập nhật bộ đếm ngược deadline mỗi giây không tốn request mạng
    setInterval(() => {
      if (S.data.activeTab === 'accounts' && window.CskbTabAccounts) {
        window.CskbTabAccounts.updateCountdownsOnly();
      }
    }, 1000);
  }

  function openRunModePicker(title, onPick) {
    if (!window.CskbModals || !window.CskbModals.renderModal) {
      onPick(Boolean(S.data.settings.headless));
      return;
    }
    const bodyHtml =
      '<p class="text-dim" style="margin-bottom:12px">Chọn chế độ khởi chạy cho <b>' + esc(title || 'tài khoản') + '</b>:</p>' +
      '<div style="display:grid;grid-template-columns:1fr 1fr;gap:12px">' +
        '<button class="btn btn-secondary" id="btnPickVisibleMode" type="button" style="display:flex;flex-direction:column;align-items:flex-start;gap:4px;padding:14px;text-align:left;height:auto">' +
          '<b style="font-size:14px">👁 Chạy hiện tab</b>' +
          '<span class="text-dim" style="font-size:12px;font-weight:400">Mở cửa sổ game .NET 10 Win32 để quan sát trực tiếp</span>' +
        '</button>' +
        '<button class="btn btn-emerald" id="btnPickHiddenMode" type="button" style="display:flex;flex-direction:column;align-items:flex-start;gap:4px;padding:14px;text-align:left;height:auto">' +
          '<b style="font-size:14px">👻 Chạy ẩn tab (Siêu nhẹ)</b>' +
          '<span style="font-size:12px;font-weight:400;opacity:0.9">Rust IOCP ~1 MB RAM/acc · 0% GPU · Hợp treo 24/7</span>' +
        '</button>' +
      '</div>';
    const footHtml = '<button class="btn btn-ghost" id="btnPickModeCancel" type="button">Hủy</button>';
    window.CskbModals.renderModal('🚀 Chọn Chế Độ Chạy', bodyHtml, footHtml);
    document.getElementById('btnPickModeCancel').addEventListener('click', window.CskbModals.close);
    document.getElementById('btnPickVisibleMode').addEventListener('click', () => {
      window.CskbModals.close();
      onPick(false);
    });
    document.getElementById('btnPickHiddenMode').addEventListener('click', () => {
      window.CskbModals.close();
      onPick(true);
    });
  }

  window.CskbApp = {
    refreshState,
    renderAll,
    renderKpis,
    updateNavBadges,
    syncStartFarmersBtn,
    switchTab,
    openRunModePicker
  };

  document.addEventListener('DOMContentLoaded', () => {
    bindGlobalControls();
    renderAll();
    loadInitialData();
    startRealtime();
  });
})();
