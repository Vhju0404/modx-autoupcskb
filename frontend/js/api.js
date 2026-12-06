/* MOD X · H TEAM — Auto Up CSKB 24/7 | REST & SSE Client */
(function () {
  'use strict';

  async function request(method, url, body) {
    const opts = {
      method,
      headers: { Accept: 'application/json' }
    };
    if (body !== undefined) {
      opts.headers['Content-Type'] = 'application/json; charset=utf-8';
      opts.body = JSON.stringify(body);
    }
    const res = await fetch(url, opts);
    const text = await res.text();
    let json = null;
    if (text) {
      try { json = JSON.parse(text); } catch (_) { json = null; }
    }
    if (!res.ok) {
      const msg = (json && json.error) ? json.error : ('Lỗi kết nối máy chủ (' + res.status + ')');
      throw new Error(msg);
    }
    return json;
  }

  function buildQuery(params) {
    const usp = new URLSearchParams();
    Object.keys(params || {}).forEach((k) => {
      const v = params[k];
      if (v !== undefined && v !== null && v !== '' && v !== 'all') {
        usp.set(k, String(v));
      }
    });
    const q = usp.toString();
    return q ? ('?' + q) : '';
  }

  const api = {
    // 6.1 Tổng quan
    getState: () => request('GET', '/api/state'),

    // 6.2 Tài khoản
    getAccounts: (params) => request('GET', '/api/accounts' + buildQuery(params)),
    createAccount: (payload) => request('POST', '/api/accounts', payload),
    updateAccount: (id, payload) => request('PUT', '/api/accounts/' + encodeURIComponent(id), payload),
    deleteAccount: (id) => request('DELETE', '/api/accounts/' + encodeURIComponent(id)),
    importAccounts: (payload) => request('POST', '/api/accounts/import', payload),
    distributeMaydo: (payload) => request('POST', '/api/accounts/distribute-maydo', payload),
    distributeZones: (payload) => request('POST', '/api/accounts/distribute-zones', payload),
    bulkDeleteAccounts: (payload) => request('POST', '/api/accounts/bulk-delete', payload),
    bulkUpdateProxy: (payload) => request('POST', '/api/accounts/bulk-proxy', payload),
    resetStock: (id, payload) => request('POST', '/api/accounts/' + encodeURIComponent(id) + '/reset-stock', payload || {}),

    // 6.3 Cài đặt & Server & Captcha
    getSettings: () => request('GET', '/api/settings'),
    saveSettings: (payload) => request('PUT', '/api/settings', payload),
    getServers: () => request('GET', '/api/servers'),
    saveServers: (list) => request('PUT', '/api/servers', list),
    resetServers: () => request('POST', '/api/servers/reset', {}),
    checkCaptchaKey: (payload) => request('POST', '/api/captcha/check', payload || {}),

    // 6.4 Đài Giao Dịch & Lịch sử
    getTradeStatus: () => request('GET', '/api/trade/status'),
    cancelTrade: (payload) => request('POST', '/api/trade/cancel', payload),
    getHistory: (params) => request('GET', '/api/history' + buildQuery(params)),
    clearHistory: () => request('DELETE', '/api/history'),

    // 6.5 Proxy
    getProxies: () => request('GET', '/api/proxies'),
    addProxies: (payload) => request('POST', '/api/proxies', payload),
    deleteProxy: (id) => request('DELETE', '/api/proxies/' + encodeURIComponent(id)),
    checkProxies: (payload) => request('POST', '/api/proxies/check', payload),

    // 6.6 Điều khiển
    startAccounts: (payload) => request('POST', '/api/control/start', payload),
    stopAccounts: (payload) => request('POST', '/api/control/stop', payload),
    startAllFarmers: (server, headless) => {
      const body = { server: server || '' };
      if (typeof headless === 'boolean') body.headless = headless;
      return request('POST', '/api/control/start-all-farmers', body);
    },
    stopAll: () => request('POST', '/api/control/stop-all', {}),
    arrangeWindows: () => request('POST', '/api/control/arrange', {}),
    focusWindow: (accountId) => request('POST', '/api/control/focus', { account_id: accountId }),
    sendHotCmd: (payload) => request('POST', '/api/control/cmd', payload),
    testTelegram: (payload) => request('POST', '/api/control/test-telegram', payload || {}),

    // 6.7 Nhật ký
    getLogs: (limit) => request('GET', '/api/logs' + buildQuery({ limit: limit || 200 }))
  };

  // SSE client tự kết nối lại khi mất mạng
  let eventSource = null;
  let reconnectTimer = null;
  let reconnectDelay = 1500;
  let hasConnectedOnce = false;

  function connectSSE(handlers) {
    const h = handlers || {};

    function cleanup() {
      if (eventSource) {
        try { eventSource.close(); } catch (_) {}
        eventSource = null;
      }
    }

    function scheduleReconnect() {
      if (reconnectTimer) return;
      if (h.onStatus) h.onStatus('reconnecting');
      reconnectTimer = setTimeout(() => {
        reconnectTimer = null;
        open();
      }, reconnectDelay);
      reconnectDelay = Math.min(reconnectDelay * 1.5, 6000);
    }

    function bindJsonEvent(name, cb) {
      if (!cb) return;
      eventSource.addEventListener(name, (ev) => {
        try {
          const parsed = ev.data ? JSON.parse(ev.data) : null;
          cb(parsed);
        } catch (_) {}
      });
    }

    function open() {
      cleanup();
      if (h.onStatus) h.onStatus(hasConnectedOnce ? 'reconnecting' : 'connecting');

      try {
        eventSource = new EventSource('/api/events');
      } catch (_) {
        scheduleReconnect();
        return;
      }

      eventSource.onopen = () => {
        const wasReconnect = hasConnectedOnce;
        hasConnectedOnce = true;
        reconnectDelay = 1500;
        if (h.onStatus) h.onStatus('online');
        if (wasReconnect && h.onReconnect) h.onReconnect();
      };

      bindJsonEvent('state', h.onState);
      bindJsonEvent('account', h.onAccount);
      bindJsonEvent('trade', h.onTrade);
      bindJsonEvent('history', h.onHistory);
      bindJsonEvent('log', h.onLog);
      eventSource.addEventListener('ping', () => {
        if (h.onStatus) h.onStatus('online');
      });

      eventSource.onerror = () => {
        cleanup();
        scheduleReconnect();
      };
    }

    open();

    return {
      close: () => {
        if (reconnectTimer) {
          clearTimeout(reconnectTimer);
          reconnectTimer = null;
        }
        cleanup();
      }
    };
  }

  api.connectSSE = connectSSE;
  window.CskbApi = api;
})();
