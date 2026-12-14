const state = {
  plate: '',
  page: 1,
  size: 20,
  total: 0,
};

const $ = (id) => document.getElementById(id);

function queryParams() {
  const params = new URLSearchParams({
    page: String(state.page),
    size: String(state.size),
  });
  const from = $('from').value;
  const to = $('to').value;
  if (from) params.set('from', from);
  if (to) params.set('to', to);
  return params.toString();
}

function renderVehicle(vehicle) {
  $('vehicle-info').innerHTML = `
    车牌 <strong>${escapeHtml(vehicle.plate_no)}</strong> ·
    ${escapeHtml(vehicle.vehicle_type)} ·
    ${escapeHtml(vehicle.usage_type || '未知')}`;
}

function renderRows(items) {
  const tbody = $('pass-rows');
  if (items.length === 0) {
    tbody.innerHTML = '<tr><td colspan="5" class="muted">没有符合条件的过车记录</td></tr>';
    return;
  }
  tbody.innerHTML = items.map((item) => `
    <tr>
      <td>${formatDateTime(item.pass_time)}</td>
      <td>${escapeHtml(item.checkpoint_name)}</td>
      <td>${escapeHtml(item.road_segment_name)}</td>
      <td class="num">${fmtNum(item.speed)}</td>
      <td class="num">${item.lane_no}</td>
    </tr>`).join('');
}

function renderPager() {
  const pages = Math.max(1, Math.ceil(state.total / state.size));
  $('page-info').textContent = `第 ${state.page} / ${pages} 页 · 共 ${fmtNum(state.total)} 条`;
  $('prev').disabled = state.page <= 1;
  $('next').disabled = state.page >= pages;
}

async function search(resetPage = true) {
  const plate = $('plate').value.trim();
  if (!plate) {
    showError('error', '请输入车牌号');
    return;
  }
  state.plate = plate;
  if (resetPage) state.page = 1;
  showError('error', '');

  try {
    const data = await getJSON(`/api/vehicles/${encodeURIComponent(plate)}/passes?${queryParams()}`);
    state.total = data.total;

    $('result-card').hidden = false;
    renderVehicle(data.vehicle);
    $('summary').textContent = `共 ${fmtNum(data.total)} 条过车记录`;
    renderRows(data.items);
    renderPager();
  } catch (err) {
    $('result-card').hidden = true;
    $('vehicle-info').textContent = '';
    showError('error', err.message);
  }
}

$('search-form').addEventListener('submit', (event) => {
  event.preventDefault();
  search(true);
});

$('prev').addEventListener('click', () => {
  if (state.page > 1) {
    state.page -= 1;
    search(false);
  }
});

$('next').addEventListener('click', () => {
  const pages = Math.max(1, Math.ceil(state.total / state.size));
  if (state.page < pages) {
    state.page += 1;
    search(false);
  }
});

// 支持 /vehicles?plate=黑A00001 直接查询
const initialPlate = new URLSearchParams(window.location.search).get('plate');
if (initialPlate) {
  $('plate').value = initialPlate;
  search(true);
}

$('export').addEventListener('click', () => {
  const plate = $('plate').value.trim();
  if (!plate) {
    showError('error', '先输入车牌号再导出');
    return;
  }
  const params = new URLSearchParams({ plate });
  const from = $('from').value;
  const to = $('to').value;
  if (from) params.set('from', from);
  if (to) params.set('to', to);
  window.location.href = `/api/export/pass-records.csv?${params.toString()}`;
});
