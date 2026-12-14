/* global echarts */

const FONT = 'system-ui, -apple-system, "Segoe UI", "Microsoft YaHei", sans-serif';
const API = {
  hourlyFlow: '/api/hourly-flow',
  hourlySpeed: '/api/hourly-speed',
  dayType: '/api/day-type-comparison',
  monthly: '/api/monthly-trend',
  congestionTop: '/api/congestion-top',
  congestionCauses: '/api/congestion-causes',
  weather: '/api/weather-speed',
  district: '/api/district-ranking',
  vehicle: '/api/vehicle-types',
  checkpoint: '/api/checkpoint-top',
};

let DATA = null;
const CHARTS = [];

/* ---------------- 工具 ---------------- */

const fmt = (n) => Number(n).toLocaleString('zh-CN', { maximumFractionDigits: 1 });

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

function hexToRgba(hex, alpha) {
  const h = hex.replace('#', '');
  const r = parseInt(h.slice(0, 2), 16);
  const g = parseInt(h.slice(2, 4), 16);
  const b = parseInt(h.slice(4, 6), 16);
  return `rgba(${r}, ${g}, ${b}, ${alpha})`;
}

function escapeHtml(value) {
  return String(value)
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;');
}

async function getJSON(url) {
  const res = await fetch(url);
  if (!res.ok) throw new Error(`${url} 返回 HTTP ${res.status}`);
  return res.json();
}

/* ---------------- 图表配置 ---------------- */

function tooltipStyle(t) {
  return {
    backgroundColor: t.surface,
    borderColor: t.border,
    textStyle: { color: t.text, fontFamily: FONT, fontSize: 12 },
  };
}

function lineOption(t, categories, values, color, { area = false, suffix = '' } = {}) {
  return {
    textStyle: { fontFamily: FONT },
    grid: { left: 56, right: 24, top: 20, bottom: 34 },
    tooltip: {
      ...tooltipStyle(t),
      trigger: 'axis',
      axisPointer: { type: 'line', lineStyle: { color: t.axis } },
      valueFormatter: (v) => fmt(v) + suffix,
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
      showSymbol: false,
      lineStyle: { width: 2, color },
      itemStyle: { color },
      areaStyle: area ? { color: hexToRgba(color, 0.10) } : undefined,
      emphasis: { focus: 'series' },
    }],
  };
}

function barOption(t, categories, values, color, { suffix = '', showLabels = false } = {}) {
  return {
    textStyle: { fontFamily: FONT },
    grid: { left: 56, right: 24, top: 24, bottom: 36 },
    tooltip: { ...tooltipStyle(t), trigger: 'item', valueFormatter: (v) => fmt(v) + suffix },
    xAxis: {
      type: 'category',
      data: categories,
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
      type: 'bar',
      data: values,
      barMaxWidth: 26,
      itemStyle: { color, borderRadius: [4, 4, 0, 0] },
      label: { show: showLabels, position: 'top', color: t.sub, fontSize: 11, formatter: (p) => fmt(p.value) + suffix },
    }],
  };
}

function hBarOption(t, categories, values, color, { suffix = '', left = 120, labelOf = null } = {}) {
  return {
    textStyle: { fontFamily: FONT },
    grid: { left, right: 76, top: 8, bottom: 24 },
    tooltip: {
      ...tooltipStyle(t),
      trigger: 'item',
      formatter: (p) => `${escapeHtml(p.name)}<br/>${labelOf ? labelOf(p.data) : fmt(p.value) + suffix}`,
    },
    xAxis: {
      type: 'value',
      splitLine: { lineStyle: { color: t.grid } },
      axisLine: { show: false },
      axisTick: { show: false },
      axisLabel: { show: false }, // 数值已在条形末端直接标注
    },
    yAxis: {
      type: 'category',
      data: categories,
      inverse: true,
      axisLine: { lineStyle: { color: t.axis } },
      axisTick: { show: false },
      axisLabel: { color: t.sub, fontSize: 12 },
    },
    series: [{
      type: 'bar',
      data: values,
      barMaxWidth: 18,
      itemStyle: { color, borderRadius: [0, 4, 4, 0] },
      label: {
        show: true,
        position: 'right',
        color: t.sub,
        fontSize: 11,
        formatter: (p) => (labelOf ? labelOf(p.data) : fmt(p.value) + suffix),
      },
    }],
  };
}

/* ---------------- 渲染 ---------------- */

function mount(id, option) {
  const el = document.getElementById(id);
  if (!el) return;
  const chart = echarts.init(el);
  chart.setOption(option);
  CHARTS.push(chart);
}

function renderKPIs() {
  const { monthly, hourlySpeed, congestionCauses, district } = DATA;

  const total = monthly.reduce((sum, item) => sum + item.pass_count, 0);
  const speedWeight = hourlySpeed.reduce((sum, item) => sum + item.avg_speed * item.pass_count, 0);
  const speedCount = hourlySpeed.reduce((sum, item) => sum + item.pass_count, 0);
  const events = congestionCauses.reduce((sum, item) => sum + item.event_count, 0);
  const avgSpeed = speedCount ? speedWeight / speedCount : 0;

  document.getElementById('kpi-total').textContent = fmt(total);
  document.getElementById('kpi-speed').textContent = avgSpeed.toFixed(1);
  document.getElementById('kpi-events').textContent = fmt(events);
  document.getElementById('kpi-districts').textContent = fmt(district.length);
}

function renderDayType() {
  const rows = DATA.dayType;
  const max = Math.max(...rows.map((r) => r.pass_count), 1);
  const container = document.getElementById('day-type-compare');

  container.innerHTML = rows.map((r) => `
    <div class="cmp-row">
      <div class="cmp-top">
        <span>${escapeHtml(r.day_type)}</span>
        <span class="cmp-num">${fmt(r.pass_count)} 辆次 · 均速 ${fmt(r.avg_speed)} km/h</span>
      </div>
      <div class="cmp-track" role="img" aria-label="${escapeHtml(r.day_type)}${fmt(r.pass_count)}辆次">
        <div class="cmp-fill" style="width:${(r.pass_count / max) * 100}%"></div>
      </div>
    </div>`).join('');
}

function renderCharts() {
  CHARTS.forEach((chart) => chart.dispose());
  CHARTS.length = 0;

  const t = tokens();
  const hours = DATA.hourlyFlow.map((item) => item.hour_of_day);

  mount('chart-hourly-flow',
    lineOption(t, hours.map((h) => `${h}时`), DATA.hourlyFlow.map((item) => item.pass_count), t.blue,
      { area: true, suffix: ' 辆次' }));

  mount('chart-hourly-speed',
    lineOption(t, hours.map((h) => `${h}时`), DATA.hourlySpeed.map((item) => item.avg_speed), t.orange,
      { suffix: ' km/h' }));

  mount('chart-monthly',
    barOption(t, DATA.monthly.map((item) => item.month.slice(5) + '月'),
      DATA.monthly.map((item) => item.pass_count), t.blue, { suffix: ' 辆次' }));

  mount('chart-congestion-top',
    hBarOption(t, DATA.congestionTop.map((item) => item.road_segment_name),
      DATA.congestionTop.map((item) => item.event_count), t.blue,
      { suffix: ' 次', left: 110 }));

  mount('chart-congestion-causes',
    hBarOption(t, DATA.congestionCauses.map((item) => item.cause),
      DATA.congestionCauses.map((item) => ({ value: item.event_count, pct: item.pct })),
      t.blue, { left: 90, labelOf: (d) => `${fmt(d.value)} 起（${fmt(d.pct)}%）` }));

  mount('chart-weather',
    barOption(t, DATA.weather.map((item) => item.condition),
      DATA.weather.map((item) => item.avg_speed), t.orange,
      { suffix: ' km/h', showLabels: true }));

  mount('chart-district',
    hBarOption(t, DATA.district.map((item) => item.district_name),
      DATA.district.map((item) => item.pass_count), t.blue, { left: 80 }));

  mount('chart-vehicle',
    hBarOption(t, DATA.vehicle.map((item) => item.vehicle_type),
      DATA.vehicle.map((item) => ({ value: item.pass_count, pct: item.pct })),
      t.blue, { left: 80, labelOf: (d) => `${fmt(d.value)}（${fmt(d.pct)}%）` }));

  mount('chart-checkpoint',
    hBarOption(t, DATA.checkpoint.map((item) => item.checkpoint_name),
      DATA.checkpoint.map((item) => item.pass_count), t.blue, { left: 150 }));
}

function fillTable(cardId, headers, rows) {
  const card = document.getElementById(cardId);
  const wrap = card && card.querySelector('.table-wrap');
  if (!wrap) return;

  const thead = `<thead><tr>${headers.map((h) => `<th>${escapeHtml(h)}</th>`).join('')}</tr></thead>`;
  const tbody = `<tbody>${rows.map((row) => `<tr>${row.map((cell) => `<td>${escapeHtml(cell)}</td>`).join('')}</tr>`).join('')}</tbody>`;
  wrap.innerHTML = `<table>${thead}${tbody}</table>`;
}

function renderTables() {
  fillTable('card-day-type', ['类型', '过车量', '平均车速 (km/h)'],
    DATA.dayType.map((r) => [r.day_type, fmt(r.pass_count), fmt(r.avg_speed)]));

  fillTable('card-hourly-flow', ['小时', '过车量'],
    DATA.hourlyFlow.map((r) => [`${r.hour_of_day} 时`, fmt(r.pass_count)]));

  fillTable('card-hourly-speed', ['小时', '平均车速 (km/h)', '过车量'],
    DATA.hourlySpeed.map((r) => [`${r.hour_of_day} 时`, fmt(r.avg_speed), fmt(r.pass_count)]));

  fillTable('card-monthly', ['月份', '过车量'],
    DATA.monthly.map((r) => [r.month, fmt(r.pass_count)]));

  fillTable('card-congestion-top', ['路段', '事件数', '平均等级', '平均时长 (分钟)'],
    DATA.congestionTop.map((r) => [r.road_segment_name, fmt(r.event_count), fmt(r.avg_level), fmt(r.avg_duration_min)]));

  fillTable('card-congestion-causes', ['原因', '事件数', '占比'],
    DATA.congestionCauses.map((r) => [r.cause, fmt(r.event_count), `${fmt(r.pct)}%`]));

  fillTable('card-weather', ['天气', '过车量', '平均车速 (km/h)'],
    DATA.weather.map((r) => [r.condition, fmt(r.pass_count), fmt(r.avg_speed)]));

  fillTable('card-district', ['行政区', '过车量', '平均车速 (km/h)'],
    DATA.district.map((r) => [r.district_name, fmt(r.pass_count), fmt(r.avg_speed)]));

  fillTable('card-vehicle', ['车型', '过车量', '占比'],
    DATA.vehicle.map((r) => [r.vehicle_type, fmt(r.pass_count), `${fmt(r.pct)}%`]));

  fillTable('card-checkpoint', ['卡口', '所属路段', '过车量'],
    DATA.checkpoint.map((r) => [r.checkpoint_name, r.road_segment_name, fmt(r.pass_count)]));
}

/* ---------------- 启动 ---------------- */

function showError(message) {
  const box = document.getElementById('error');
  box.textContent = message;
  box.hidden = false;
}

async function load() {
  try {
    const [
      hourlyFlow, hourlySpeed, dayType, monthly, congestionTop,
      congestionCauses, weather, district, vehicle, checkpoint,
    ] = await Promise.all([
      getJSON(API.hourlyFlow),
      getJSON(API.hourlySpeed),
      getJSON(API.dayType),
      getJSON(API.monthly),
      getJSON(API.congestionTop),
      getJSON(API.congestionCauses),
      getJSON(API.weather),
      getJSON(API.district),
      getJSON(API.vehicle),
      getJSON(API.checkpoint),
    ]);

    DATA = {
      hourlyFlow, hourlySpeed, dayType, monthly, congestionTop,
      congestionCauses, weather, district, vehicle, checkpoint,
    };

    renderKPIs();
    renderDayType();
    renderCharts();
    renderTables();
  } catch (err) {
    showError(`数据加载失败：${err.message}（确认后端已启动、数据库可连接）`);
  }
}

let resizeTimer = null;
window.addEventListener('resize', () => {
  clearTimeout(resizeTimer);
  resizeTimer = setTimeout(() => CHARTS.forEach((chart) => chart.resize()), 150);
});

const darkQuery = window.matchMedia('(prefers-color-scheme: dark)');
darkQuery.addEventListener('change', () => {
  if (DATA) renderCharts();
});

load();
