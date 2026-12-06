/* MOD X · H TEAM — Auto Up CSKB 24/7 | Central State & Lookup Tables */
(function () {
  'use strict';

  const FUTURE_MAPS = [
    { id: 92, name: 'TP Phía Đông' },
    { id: 93, name: 'TP Phía Nam' },
    { id: 94, name: 'Đảo Balê' },
    { id: 96, name: 'Cao Nguyên' },
    { id: 97, name: 'TP Phía Bắc' },
    { id: 98, name: 'Ngọn Núi Phía Bắc' },
    { id: 99, name: 'Thung Lũng Phía Bắc' },
    { id: 100, name: 'Thị Trấn Ginder' },
    { id: 102, name: 'Nhà Bunma' },
    { id: 103, name: 'Võ Đài Xên' }
  ];

  const MEET_MAPS = [
    { id: 5, name: 'Đảo Kame' },
    { id: 84, name: 'Siêu Thị' }
  ];

  const MAP_NAMES = {
    0: 'Làng Aru',
    5: 'Đảo Kame',
    7: 'Làng Mori',
    14: 'Làng Kakarot',
    21: 'Nhà Gôhan',
    22: 'Nhà Moori',
    23: 'Nhà Broly',
    27: 'Rừng Bamboo',
    28: 'Rừng Dương Xỉ',
    29: 'Nam Kamê',
    84: 'Siêu Thị',
    92: 'TP Phía Đông',
    93: 'TP Phía Nam',
    94: 'Đảo Balê',
    96: 'Cao Nguyên',
    97: 'TP Phía Bắc',
    98: 'Ngọn Núi Phía Bắc',
    99: 'Thung Lũng Phía Bắc',
    100: 'Thị Trấn Ginder',
    102: 'Nhà Bunma',
    103: 'Võ Đài Xên'
  };

  const FSM_LABELS = {
    IDLE: 'Đang chờ',
    INIT_SYNC: 'Đang đồng bộ túi',
    FARM_NAV: 'Đang qua Tương Lai',
    FARM_GRIND: 'Đang up CSKB',
    BUY_TDLT: 'Đang mua TĐLT (Santa)',
    TRADE_WAIT: 'Đang chờ giao dịch',
    PREP_HOME: 'Soạn đồ tại nhà',
    MEET_NAV: 'Đang ra điểm hẹn',
    TRADE_EXEC: 'Đang giao dịch',
    POST_STORE: 'Đang cất rương',
    SLEEP_OFF: 'Chuẩn bị ngủ đông',
    PAUSED: 'Đang tạm dừng',
    DEAD: 'Đang hồi sinh',
    ERROR: 'Đang xử lý lỗi'
  };

  const TRADE_STAGE_LABELS = {
    waking_partner: 'Đang gọi acc dậy',
    navigating: 'Đang ra điểm hẹn',
    arrived: 'Đã tới điểm hẹn',
    zone_locked: 'Đã chốt khu vắng',
    invited: 'Đã mời giao dịch',
    accepted: 'Đã chấp nhận GD',
    items_put: 'Đã bỏ đồ vào ô',
    locked: 'Đang khóa giao dịch',
    confirmed: 'Đang xác nhận',
    trading: 'Đang giao dịch',
    post_store: 'Đang cất rương',
    completed: 'Hoàn tất',
    cancelled: 'Đã hủy',
    failed: 'Thất bại'
  };

  const DEFAULT_SERVERS = Array.from({ length: 13 }, (_, idx) => ({
    id: 'sv' + (idx + 1),
    name: 'Server ' + (idx + 1),
    host: '',
    port: 14445
  }));

  const DEFAULT_SETTINGS = {
    socket_port: 20298,
    web_port: 20299,
    game_exe_path: 'game\\NroClient250.exe',
    window_width: 380,
    window_height: 240,
    max_tabs: 20,
    farm_map_id: 92,
    farm_zone_id: -1,
    farm_zone_mode: 'auto_split',
    lock_zone: false,
    change_zone_no_mob: false,
    skip_super_mob: true,
    auto_goback: true,
    maydo_interval_min: 35,
    use_tdlt_if_have: true,
    auto_buy_tdlt: false,
    tdlt_item_id: 521,
    tdlt_buy_qty: 1,
    eat_bean_hp_pct: 25,
    eat_bean_mp_pct: 20,
    attack_skill_mode: 'punch_only',
    attack_skill_slots: '1',
    game_speed: 1.0,
    char_speed: 9,
    dodge_boss_pk: true,
    pause_when_no_maydo: true,
    auto_ask_clan_bean: false,
    captcha_auto_solve: true,
    captcha_api_key: '',
    captcha_url: '',
    max_stack: 999,
    cskb_deposit_trigger: 999,
    deposit_clean_remainder: false,
    maydo_refill_trigger: 1,
    maydo_default_quota: 200,
    meet_map_id: 5,
    meet_zone_id: -1,
    trade_timeout_sec: 100,
    batch_trade_queue: true,
    combine_cskb_and_maydo_trip: true,
    anti_afk_mode: 'nudge',
    fps_limit: 20,
    black_screen: false,
    headless: false,
    stagger_ms: 1500,
    check_lag_sec: 45,
    privacy_mode: false,
    telegram_token: '',
    telegram_chat_id: '',
    telegram_enabled: false
  };

  const state = {
    activeTab: 'accounts',
    brand: { t1: 'MOD X', t2: 'H TEAM', full: 'MOD X · H TEAM', sub: 'Auto Up CSKB 24/7', glyph: '', fp: '', ok: true },
    settings: Object.assign({}, DEFAULT_SETTINGS),
    servers: DEFAULT_SERVERS.slice(),
    accounts: [],
    trade: { active_sessions: [], queue: [], updated_at: 0 },
    proxies: [],
    history: [],
    logs: [],
    summary: {},
    sseStatus: 'connecting',
    unreadLogs: 0,
    selectedIds: new Set(),
    filters: {
      role: 'all',
      server: 'all',
      search: ''
    },
    historyFilters: {
      server: 'all',
      kind: 'all',
      status: 'all',
      search: ''
    }
  };

  function escapeHtml(value) {
    return String(value == null ? '' : value)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  function formatNumber(n) {
    const num = Number(n) || 0;
    return num.toLocaleString('vi-VN');
  }

  function formatTime(ts) {
    if (!ts) return '—';
    const ms = ts < 1e12 ? ts * 1000 : ts;
    const d = new Date(ms);
    if (isNaN(d.getTime())) return '—';
    const pad = (v) => String(v).padStart(2, '0');
    return pad(d.getHours()) + ':' + pad(d.getMinutes()) + ':' + pad(d.getSeconds());
  }

  function formatDateTime(ts) {
    if (!ts) return '—';
    const ms = ts < 1e12 ? ts * 1000 : ts;
    const d = new Date(ms);
    if (isNaN(d.getTime())) return '—';
    const pad = (v) => String(v).padStart(2, '0');
    return pad(d.getDate()) + '/' + pad(d.getMonth() + 1) + ' ' +
      pad(d.getHours()) + ':' + pad(d.getMinutes()) + ':' + pad(d.getSeconds());
  }

  function maskUser(username) {
    const s = String(username || '');
    if (!state.settings.privacy_mode || s.length <= 4) return s;
    const head = s.slice(0, 2);
    const tail = s.slice(-2);
    return head + '***' + tail;
  }

  function getMapName(mapId, fallback) {
    const id = Number(mapId);
    if (Object.prototype.hasOwnProperty.call(MAP_NAMES, id)) return MAP_NAMES[id];
    if (fallback && String(fallback).trim()) return String(fallback).trim();
    if (!isNaN(id) && id >= 0) return 'Map ' + id;
    return 'Chưa vào game';
  }

  function getServerName(serverId) {
    const sv = state.servers.find((s) => s.id === serverId);
    return sv ? sv.name : String(serverId || '—').toUpperCase();
  }

  function getServerShort(serverId) {
    const s = String(serverId || '').trim();
    if (/^sv\d+$/i.test(s)) return s.toUpperCase();
    const sv = state.servers.find((x) => x.id === s);
    return sv ? sv.name : (s || '—');
  }

  function getRoleInfo(role) {
    if (role === 'storage') return { key: 'storage', icon: '📦', label: 'Acc Chứa', short: 'Chứa', badgeClass: 'badge-purple' };
    if (role === 'supplier') return { key: 'supplier', icon: '🔋', label: 'Acc Bơm', short: 'Bơm', badgeClass: 'badge-sky' };
    return { key: 'farmer', icon: '⚔️', label: 'Acc Up', short: 'Up', badgeClass: 'badge-green' };
  }

  function getFsmLabel(fsmState) {
    return FSM_LABELS[fsmState] || fsmState || 'Đang chạy';
  }

  function getTradeStageLabel(stage) {
    return TRADE_STAGE_LABELS[stage] || stage || 'Đang xử lý';
  }

  function getStock(row) {
    const acc = (row && row.account) || {};
    const rt = (row && row.runtime) || {};
    const maxStack = Math.max(1, Number(state.settings.max_stack) || 999);
    const connected = Boolean(rt.connected);

    const bagCSKB = connected ? (Number(rt.bag_cskb) || 0) : (Number(acc.bag_cskb) || 0);
    const bagMaydo = connected ? (Number(rt.bag_maydo) || 0) : (Number(acc.bag_maydo) || 0);
    const boxCSKB = (connected && ((Number(rt.box_max) || 0) > 0 || (Number(rt.box_cskb) || 0) > 0))
      ? (Number(rt.box_cskb) || 0)
      : (Number(acc.box_cskb) || 0);
    const boxMaydo = (connected && ((Number(rt.box_max) || 0) > 0 || (Number(rt.box_maydo) || 0) > 0))
      ? (Number(rt.box_maydo) || 0)
      : (Number(acc.box_maydo) || 0);

    const hasSynced = (Number(acc.last_inventory_sync) || 0) > 0 || connected;
    const manualStock = (acc.manual_maydo_stock != null) ? Number(acc.manual_maydo_stock) : -1;
    const realMaydo = bagMaydo + boxMaydo;
    const isManualEstimate = acc.role === 'supplier' && !hasSynced && manualStock >= 0;
    const effectiveMaydo = isManualEstimate ? manualStock : realMaydo;

    const totalCSKB = bagCSKB + boxCSKB;
    const maxStorageCap = maxStack * 2;
    const bagRemain = Math.max(0, maxStack - bagCSKB);
    const boxRemain = Math.max(0, maxStack - boxCSKB);
    const isFull = Boolean(acc.storage_full) || (bagCSKB >= maxStack && boxCSKB >= maxStack);
    const remainCap = isFull ? 0 : (bagRemain + boxRemain);
    const isEmpty = Boolean(acc.supplier_empty) || (hasSynced && realMaydo <= 0) || (isManualEstimate && manualStock <= 0);

    return {
      maxStack,
      maxStorageCap,
      bagCSKB,
      boxCSKB,
      totalCSKB,
      bagMaydo,
      boxMaydo,
      realMaydo,
      effectiveMaydo,
      manualStock,
      hasSynced,
      isManualEstimate,
      remainCap,
      isFull,
      isEmpty
    };
  }

  function computeKpis() {
    let farmerCSKB = 0;
    let storageCSKB = 0;
    let farmerMaydo = 0;
    let supplierMaydo = 0;
    let totalFarmers = 0;
    let runningFarmers = 0;
    let connectedFarmers = 0;
    let totalStorages = 0;
    let availStorages = 0;
    let totalRemainCap = 0;

    for (let i = 0; i < state.accounts.length; i++) {
      const row = state.accounts[i];
      const acc = row.account || {};
      const rt = row.runtime || {};
      const st = getStock(row);

      if (acc.role === 'farmer') {
        totalFarmers++;
        if (rt.running) runningFarmers++;
        if (rt.connected) connectedFarmers++;
        farmerCSKB += st.bagCSKB;
        farmerMaydo += st.bagMaydo;
      } else if (acc.role === 'storage') {
        totalStorages++;
        storageCSKB += st.totalCSKB;
        if (!st.isFull && st.remainCap > 0) {
          availStorages++;
          totalRemainCap += st.remainCap;
        }
      } else if (acc.role === 'supplier') {
        if (!st.isEmpty && st.effectiveMaydo > 0) {
          supplierMaydo += st.effectiveMaydo;
        }
      }
    }

    const activeTrades = (state.trade && state.trade.active_sessions) ? state.trade.active_sessions.length : 0;
    const queuedTrades = (state.trade && state.trade.queue) ? state.trade.queue.length : 0;

    return {
      totalCSKB: farmerCSKB + storageCSKB,
      farmerCSKB,
      storageCSKB,
      totalMaydo: farmerMaydo + supplierMaydo,
      farmerMaydo,
      supplierMaydo,
      totalFarmers,
      runningFarmers,
      connectedFarmers,
      totalStorages,
      availStorages,
      totalRemainCap,
      activeTrades,
      queuedTrades
    };
  }

  function buildAccountPayload(existingAcc, patch) {
    const base = Object.assign({
      id: '',
      tag: '',
      username: '',
      password: '',
      role: 'farmer',
      server: 'sv1',
      proxy_id: 'home',
      custom_proxy: '',
      enabled: true,
      note: '',
      created_at: 0,
      maydo_quota: 0,
      farm_map_id: -1,
      farm_zone_id: -1,
      manual_maydo_stock: -1,
      bag_cskb: 0,
      box_cskb: 0,
      bag_maydo: 0,
      box_maydo: 0,
      bag_free: 0,
      box_free: 0,
      char_id: 0,
      char_name: '',
      storage_full: false,
      supplier_empty: false,
      last_inventory_sync: 0
    }, existingAcc || {});
    delete base.password_enc;
    base.password = '';
    return Object.assign(base, patch || {});
  }

  function upsertAccountRow(row) {
    if (!row || !row.account || !row.account.id) return;
    const idx = state.accounts.findIndex((r) => r.account && r.account.id === row.account.id);
    if (idx >= 0) {
      state.accounts[idx] = row;
    } else {
      state.accounts.push(row);
    }
  }

  function applySnapshot(snap) {
    if (!snap || typeof snap !== 'object') return;
    if (snap.brand) state.brand = snap.brand;
    if (snap.settings) state.settings = Object.assign({}, DEFAULT_SETTINGS, snap.settings);
    if (Array.isArray(snap.servers) && snap.servers.length > 0) state.servers = snap.servers;
    if (Array.isArray(snap.accounts)) state.accounts = snap.accounts;
    if (snap.trade) state.trade = snap.trade;
    if (Array.isArray(snap.proxies)) state.proxies = snap.proxies;
    if (snap.summary) state.summary = snap.summary;
  }

  window.CskbState = {
    FUTURE_MAPS,
    MEET_MAPS,
    MAP_NAMES,
    DEFAULT_SETTINGS,
    data: state,
    escapeHtml,
    formatNumber,
    formatTime,
    formatDateTime,
    maskUser,
    getMapName,
    getServerName,
    getServerShort,
    getRoleInfo,
    getFsmLabel,
    getTradeStageLabel,
    getStock,
    computeKpis,
    buildAccountPayload,
    upsertAccountRow,
    applySnapshot
  };
})();
