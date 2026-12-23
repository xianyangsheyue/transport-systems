/* 实时监测仪表盘：全部使用真实数据接口（高德路况、Open-Meteo 天气、用户上报） */

const STATUS_CLASS = {
  畅通: 'st-ok',
  缓行: 'st-slow',
  拥堵: 'st-jam',
  严重拥堵: 'st-severe',
};

let allSegments = [];
let watchedSegments = [];
let realtimeItems = [];
let activeStatusFilter = '';
let trendCharts = [];

function tokens() {
  const s = getComputedStyle(document.documentElement);
  const get = (name) => s.getPropertyValue(name).trim();
  return {
    surface: get('--surface-1'),
    text: get('--text-primary'),
    sub: get('--text-secondary'),
    grid: get('--gridline'),
    axis: get('--axis'),
    border: get('--border'),
    blue: get('--series-1'),
    orange: get('--series-2'),
  };
}

function fillTable(cardId, headers, rows) {
  const card = document.getElementById(cardId);
  const wrap = card && card.querySelector('.table-wrap');
  if (!wrap) return;
  const thead = `<thead><tr>${headers.map((h) => `<th>${escapeHtml(h)}</th>`).join('')}</tr></thead>`;
  const tbody = `<tbody>${rows.map((row) => `<tr>${row.map((cell) => `<td>${escapeHtml(cell)}</td>`).join('')}</tr>`).join('')}</tbody>`;
  wrap.innerHTML = `<table>${thead}${tbody}</table>`;
}

/* ---------------- KPI ---------------- */

function renderKPIs(s) {
  document.getElementById('kpi-segments').textContent = s.segments;
  document.getElementById('kpi-severe').textContent = s.severe;
  document.getElementById('kpi-congested').textContent = s.congested;
  document.getElementById('kpi-watch').textContent = s.watched;
  document.getElementById('kpi-reports').textContent = s.today_reports;

  const w = s.weather_today;
  if (w) {
    document.getElementById('kpi-weather').textContent = `${w.condition} ${w.temperature}℃`;
    document.getElementById('kpi-weather-sub').textContent = `${w.date} · Open-Meteo`;
  } else {
    document.getElementById('kpi-weather').textContent = '—';
  }
}

/* ---------------- 实时路况 ---------------- */

function syncStatusFilterUI() {
  document.querySelectorAll('.kpi-filter').forEach((el) => {
    const val = el.getAttribute('data-status-filter') || '';
    const active = val !== '' && val === activeStatusFilter;
    el.classList.toggle('is-active', active);
    el.setAttribute('aria-pressed', active ? 'true' : 'false');
  });

  document.querySelectorAll('#realtime-summary .rt-filter').forEach((btn) => {
    const val = btn.getAttribute('data-status-filter') || '';
    const active = val === activeStatusFilter;
    btn.classList.toggle('is-active', active);
    btn.setAttribute('aria-pressed', active ? 'true' : 'false');
  });
}

function setStatusFilter(status, opts = {}) {
  // 点击已选中的状态（非“全部”）时切回全部；从 KPI 点击时自动滚动到实时路况卡片
  if (status && status === activeStatusFilter && !opts.force) {
    activeStatusFilter = '';
  } else {
    activeStatusFilter = status || '';
  }
  renderRealtimeStatus(realtimeItems);
  if (opts.scroll) {
    const card = document.getElementById('card-realtime');
    if (card) card.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
  }
}

function renderRealtimeStatus(items) {
  realtimeItems = items || [];
  const grid = document.getElementById('realtime-grid');
  const summaryEl = document.getElementById('realtime-summary');
  if (!grid) return;

  if (realtimeItems.length === 0) {
    if (summaryEl) summaryEl.innerHTML = '';
    grid.innerHTML = '<p class="muted">暂无实时路况数据（等待采集器完成第一轮采集）</p>';
    syncStatusFilterUI();
    return;
  }

  const order = ['严重拥堵', '拥堵', '缓行', '畅通'];
  const counts = {};
  realtimeItems.forEach((item) => { counts[item.status] = (counts[item.status] || 0) + 1; });

  if (summaryEl) {
    const allBtn = `<button type="button" class="rt-count rt-filter" data-status-filter="" aria-pressed="${activeStatusFilter === ''}">全部 ${realtimeItems.length}</button>`;
    const statusBtns = order
      .map((k) => `<button type="button" class="rt-count rt-filter" data-status-filter="${k}" aria-pressed="${activeStatusFilter === k}"><span class="dot ${STATUS_CLASS[k]}"></span>${k} ${counts[k] || 0}</button>`)
      .join('');
    summaryEl.innerHTML = allBtn + statusBtns;
  }

  const filtered = activeStatusFilter
    ? realtimeItems
        .filter((item) => item.status === activeStatusFilter)
        .slice()
        .sort((a, b) => (b.ratio || 0) - (a.ratio || 0))
    : realtimeItems;

  if (filtered.length === 0) {
    grid.innerHTML = `
      <div class="rt-empty muted">
        <span>当前没有「${escapeHtml(activeStatusFilter)}」路段</span>
        <button type="button" class="btn-link" id="rt-clear-filter" style="background:none;border:none;cursor:pointer;padding:0">显示全部路段</button>
      </div>`;
  } else {
    grid.innerHTML = filtered.map((item) => {
      const cls = STATUS_CLASS[item.status] || '';
      const highlight = activeStatusFilter === '严重拥堵' ? ' is-highlight' : '';
      const ratioTip = item.ratio ? ` · 拥堵比 ${item.ratio.toFixed(2)}` : '';
      return `
        <div class="rt-item${highlight}" title="${escapeHtml(item.segment_name)} · ${escapeHtml(item.status)} · ${fmtNum(item.speed)} km/h${ratioTip}">
          <span class="dot ${cls}"></span>
          <span class="rt-name">${escapeHtml(item.segment_name)}</span>
          <span class="rt-status">${escapeHtml(item.status)}</span>
          <span class="rt-speed">${fmtNum(item.speed)} km/h</span>
        </div>`;
    }).join('');
  }

  const latest = realtimeItems.reduce((max, item) => (item.ts > max ? item.ts : max), realtimeItems[0].ts);
  const sub = document.getElementById('realtime-updated');
  if (sub) {
    const filterNote = activeStatusFilter ? ` · 已筛选「${activeStatusFilter}」(${filtered.length}/${realtimeItems.length})` : '';
    sub.textContent = `高德路径规划推算 · 最近更新 ${formatDateTime(latest)}${filterNote}`;
  }

  fillTable('card-realtime', ['路段', '状态', '速度 (km/h)', '拥堵比', '更新时间'],
    filtered.map((i) => [i.segment_name, i.status, fmtNum(i.speed),
      i.ratio ? i.ratio.toFixed(2) : '—', formatDateTime(i.ts)]));

  syncStatusFilterUI();
}

/* ---------------- 告警 ---------------- */

function renderAlerts(data) {
  const list = document.getElementById('alert-list');
  const badge = document.getElementById('alert-unread');
  if (badge) {
    badge.textContent = data.unread;
    badge.hidden = !data.unread;
  }
  if (!data.items || data.items.length === 0) {
    list.innerHTML = '<p class="muted">暂无告警。关注路段出现严重拥堵或用户上报时会在这里提醒。</p>';
    return;
  }
  list.innerHTML = data.items.map((a) => `
    <div class="alert-item ${a.is_read ? '' : 'unread'}">
      <div class="alert-top">
        <span class="tag ${a.is_read ? '' : 'open'}">${escapeHtml(a.alert_type)}</span>
        <span class="alert-time">${formatDateTime(a.created_at)}</span>
      </div>
      <div class="alert-msg">${escapeHtml(a.message)}</div>
      ${a.is_read ? '' : `<button class="btn-link" type="button" data-alert-read="${a.alert_id}">标为已读</button>`}
    </div>`).join('');
}

/* ---------------- 关注路段 ---------------- */

function renderWatchSelect() {
  const select = document.getElementById('watch-select');
  if (!select) return;
  const watchedIds = new Set(watchedSegments.map((w) => w.segment_id));
  const options = allSegments.filter((s) => !watchedIds.has(s.road_segment_id));
  if (options.length === 0) {
    select.innerHTML = '<option value="">（已关注全部路段）</option>';
    document.getElementById('watch-add').disabled = true;
    return;
  }
  document.getElementById('watch-add').disabled = false;
  select.innerHTML = options
    .map((s) => `<option value="${s.road_segment_id}">${escapeHtml(s.road_segment_name)}</option>`)
    .join('');
}

function renderWatchList(items) {
  watchedSegments = items || [];
  const box = document.getElementById('watch-list');
  if (!box) return;
  if (watchedSegments.length === 0) {
    box.innerHTML = '<p class="muted">还没有关注路段，从上方下拉框添加。</p>';
  } else {
    box.innerHTML = watchedSegments.map((w) => `
      <div class="watch-item">
        <span class="dot ${STATUS_CLASS[w.status] || ''}"></span>
        <span class="watch-name">${escapeHtml(w.segment_name)}</span>
        <span class="rt-status">${escapeHtml(w.status || '暂无数据')}</span>
        <span class="rt-speed">${w.status ? fmtNum(w.speed) + ' km/h' : ''}</span>
        <button class="btn-link" type="button" data-watch-del="${w.segment_id}">取消关注</button>
      </div>`).join('');
  }
  renderWatchSelect();
}

/* ---------------- 趋势图 ---------------- */

function lineOption(t, categories, values, color, suffix) {
  return {
    textStyle: { fontFamily: 'system-ui, -apple-system, "Segoe UI", "Microsoft YaHei", sans-serif' },
    grid: { left: 52, right: 20, top: 20, bottom: 32 },
    tooltip: {
      trigger: 'axis',
      backgroundColor: t.surface,
      borderColor: t.border,
      textStyle: { color: t.text, fontSize: 12 },
      axisPointer: { type: 'line', lineStyle: { color: t.axis } },
      valueFormatter: (v) => fmtNum(v) + suffix,
    },
    xAxis: {
      type: 'category',
      data: categories,
      boundaryGap: false,
      axisLine: { lineStyle: { color: t.axis } },
      axisTick: { show: false },
      axisLabel: { color: t.sub, fontSize: 11 },
    },
    yAxis: {
      type: 'value',
      splitLine: { lineStyle: { color: t.grid } },
      axisLine: { show: false },
      axisTick: { show: false },
      axisLabel: { color: t.sub, fontSize: 11 },
    },
    series: [{
      type: 'line',
      data: values,
      showSymbol: values.length < 12,
      symbolSize: 7,
      lineStyle: { width: 2, color },
      itemStyle: { color },
      areaStyle: { color: hexToRgbaLocal(color, 0.10) },
    }],
  };
}

function hexToRgbaLocal(hex, alpha) {
  const h = hex.replace('#', '');
  const r = parseInt(h.slice(0, 2), 16);
  const g = parseInt(h.slice(2, 4), 16);
  const b = parseInt(h.slice(4, 6), 16);
  return `rgba(${r}, ${g}, ${b}, ${alpha})`;
}

function drawTrend(items) {
  trendCharts.forEach((c) => c.dispose());
  trendCharts = [];

  const has = items && items.length > 0;
  const ratioEl = document.getElementById('chart-trend-ratio');
  const speedEl = document.getElementById('chart-trend-speed');
  document.getElementById('trend-ratio-empty').hidden = has;
  document.getElementById('trend-speed-empty').hidden = has;
  ratioEl.hidden = !has;
  speedEl.hidden = !has;
  if (!has) return;

  const t = tokens();
  const cats = items.map((i) => `${i.hour}时`);

  const ratioChart = echarts.init(ratioEl);
  ratioChart.setOption(lineOption(t, cats, items.map((i) => i.avg_ratio), t.orange, ''));
  trendCharts.push(ratioChart);

  const speedChart = echarts.init(speedEl);
  speedChart.setOption(lineOption(t, cats, items.map((i) => i.avg_speed), t.blue, ' km/h'));
  trendCharts.push(speedChart);

  fillTable('card-trend-ratio', ['小时', '平均拥堵比', '样本数', '拥堵+严重拥堵样本', '严重拥堵样本'],
    items.map((i) => [`${i.hour} 时`, fmtNum(i.avg_ratio), i.samples, i.congested, i.severe]));
  fillTable('card-trend-speed', ['小时', '平均车速 (km/h)', '样本数'],
    items.map((i) => [`${i.hour} 时`, fmtNum(i.avg_speed), i.samples]));
}

/* ---------------- 天气 ---------------- */

function renderWeather(data) {
  const today = data.today;
  const box = document.getElementById('weather-today');
  if (!today) {
    box.innerHTML = '<p class="muted">暂无天气数据</p>';
  } else {
    box.innerHTML = `
      <div class="weather-main">
        <span class="weather-condition">${escapeHtml(today.condition)}</span>
        <span class="weather-temp">${fmtNum(today.temperature)}℃</span>
      </div>
      <div class="muted" style="font-size:12.5px">
        ${escapeHtml(today.date)} · 降雨 ${fmtNum(today.rainfall)} mm · 来源 ${today.source === 'open-meteo' ? 'Open-Meteo（真实）' : '模拟'}
      </div>`;
  }
  const recent = data.recent || [];
  document.getElementById('weather-recent').innerHTML = recent.map((d) => `
    <div class="weather-row">
      <span>${escapeHtml(d.date.slice(5))}</span>
      <span>${escapeHtml(d.condition)}</span>
      <span>${fmtNum(d.temperature)}℃</span>
      <span class="muted">${fmtNum(d.rainfall)} mm</span>
    </div>`).join('');
}

/* ---------------- 最近上报 ---------------- */

function renderRecentReports(items) {
  const tbody = document.getElementById('recent-report-rows');
  if (!items || items.length === 0) {
    tbody.innerHTML = '<tr><td colspan="7" class="muted">暂无用户上报，点击右上角“去上报 / 管理”提交第一条</td></tr>';
    return;
  }
  tbody.innerHTML = items.map((e) => `
    <tr>
      <td>${formatDateTime(e.start_time)}</td>
      <td>${escapeHtml(e.road_segment_name)}</td>
      <td>${escapeHtml(e.cause || '—')}</td>
      <td class="num">${e.level}</td>
      <td>${escapeHtml(e.reporter_name || '—')}</td>
      <td>${escapeHtml(e.description || '—')}</td>
      <td>${e.status === 'open' ? '<span class="tag open">进行中</span>' : '<span class="tag">已结束</span>'}</td>
    </tr>`).join('');
}

/* ---------------- 加载 ---------------- */

async function loadSummary() {
  try {
    const s = await getJSON('/api/monitor/summary');
    renderKPIs(s);
  } catch (err) {
    showError('error', `监测概览加载失败：${err.message}`);
  }
}

async function loadRealtimeStatus() {
  try {
    const items = await getJSON('/api/realtime-status');
    renderRealtimeStatus(items);
  } catch (err) {
    document.getElementById('realtime-grid').innerHTML = '<p class="muted">实时路况暂不可用</p>';
  }
}

async function loadAlerts() {
  try {
    const data = await getJSON('/api/alerts?limit=20');
    renderAlerts(data);
  } catch (err) { /* ignore */ }
}

async function loadWatch() {
  try {
    watchedSegments = await getJSON('/api/watch');
    renderWatchList(watchedSegments);
  } catch (err) { /* ignore */ }
}

async function loadTrend() {
  try {
    const data = await getJSON('/api/realtime-trend?days=7');
    drawTrend(data.items || []);
  } catch (err) {
    drawTrend([]);
  }
}

async function loadWeather() {
  try {
    renderWeather(await getJSON('/api/weather/today'));
  } catch (err) { /* ignore */ }
}

async function loadRecentReports() {
  try {
    renderRecentReports(await getJSON('/api/reports/recent?limit=8'));
  } catch (err) { /* ignore */ }
}

async function loadAll() {
  try {
    allSegments = await getJSON('/api/road-segments');
  } catch (err) { allSegments = []; }
  await Promise.all([
    loadSummary(),
    loadRealtimeStatus(),
    loadAlerts(),
    loadWatch(),
    loadTrend(),
    loadWeather(),
    loadRecentReports(),
  ]);
}

/* ---------------- 交互 ---------------- */

document.querySelectorAll('.kpi-filter').forEach((card) => {
  const trigger = () => {
    const status = card.getAttribute('data-status-filter') || '';
    setStatusFilter(status, { scroll: true });
  };
  card.addEventListener('click', trigger);
  card.addEventListener('keydown', (event) => {
    if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      trigger();
    }
  });
});

document.getElementById('realtime-summary').addEventListener('click', (event) => {
  const btn = event.target.closest('.rt-filter');
  if (!btn) return;
  setStatusFilter(btn.getAttribute('data-status-filter') || '');
});

document.getElementById('realtime-grid').addEventListener('click', (event) => {
  if (event.target.id === 'rt-clear-filter') {
    setStatusFilter('', { force: true });
  }
});

document.getElementById('watch-add').addEventListener('click', async () => {
  const select = document.getElementById('watch-select');
  const id = Number(select.value);
  if (!id) return;
  try {
    await fetch('/api/watch', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ segment_id: id }),
    }).then(async (res) => {
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        throw new Error(body.error || `HTTP ${res.status}`);
      }
    });
    showToast('已添加关注');
    await loadWatch();
    await loadSummary();
  } catch (err) {
    showError('error', `添加关注失败：${err.message}`);
  }
});

document.getElementById('watch-list').addEventListener('click', async (event) => {
  const id = event.target.getAttribute('data-watch-del');
  if (!id) return;
  try {
    await fetch(`/api/watch/${id}`, { method: 'DELETE' }).then(async (res) => {
      if (!res.ok && res.status !== 204) {
        const body = await res.json().catch(() => ({}));
        throw new Error(body.error || `HTTP ${res.status}`);
      }
    });
    showToast('已取消关注');
    await loadWatch();
    await loadSummary();
  } catch (err) {
    showError('error', `取消关注失败：${err.message}`);
  }
});

document.getElementById('alert-list').addEventListener('click', async (event) => {
  const id = event.target.getAttribute('data-alert-read');
  if (!id) return;
  try {
    await fetch(`/api/alerts/${id}/read`, { method: 'POST' });
    await loadAlerts();
    await loadSummary();
  } catch (err) { /* ignore */ }
});

document.getElementById('alert-read-all').addEventListener('click', async () => {
  try {
    await fetch('/api/alerts/read-all', { method: 'POST' });
    await loadAlerts();
    await loadSummary();
  } catch (err) { /* ignore */ }
});

let resizeTimer = null;
window.addEventListener('resize', () => {
  clearTimeout(resizeTimer);
  resizeTimer = setTimeout(() => trendCharts.forEach((c) => c.resize()), 150);
});

const darkQuery = window.matchMedia('(prefers-color-scheme: dark)');
darkQuery.addEventListener('change', () => {
  loadTrend();
});

loadAll();
setInterval(() => {
  loadSummary();
  loadRealtimeStatus();
  loadAlerts();
  loadRecentReports();
}, 60 * 1000);
