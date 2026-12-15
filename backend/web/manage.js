const $ = (id) => document.getElementById(id);

let segments = [];
let checkpoints = [];

async function sendJSON(method, url, payload) {
  const res = await fetch(url, {
    method,
    headers: { 'Content-Type': 'application/json' },
    body: payload === undefined ? undefined : JSON.stringify(payload),
  });
  if (res.status === 204) return null;
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(body.error || `HTTP ${res.status}`);
  return body;
}

/* ---------------- 下拉数据 ---------------- */

async function loadRegions() {
  try {
    const items = await getJSON('/api/regions');
    const districts = items.filter((r) => r.region_type === '区');
    const streets = items.filter((r) => r.region_type === '街道' || r.region_type === '乡镇');
    // 按区分组,街道作为 optgroup 的选项
    $('seg-region').innerHTML = districts.map((d) => {
      const kids = streets.filter((s) => s.parent_region_id === d.region_id);
      return `<optgroup label="${escapeHtml(d.region_name)}">` +
        kids.map((s) => `<option value="${s.region_id}">${escapeHtml(s.region_name)}</option>`).join('') +
        '</optgroup>';
    }).join('');
  } catch (err) {
    showError('error', `区域加载失败：${err.message}`);
  }
}

async function loadSegmentOptions() {
  try {
    const items = await getJSON('/api/road-segments');
    $('cp-segment').innerHTML = items
      .map((s) => `<option value="${s.road_segment_id}">${escapeHtml(s.road_segment_name)}</option>`)
      .join('');
  } catch (err) {
    showError('error', `路段下拉加载失败：${err.message}`);
  }
}

/* ---------------- 路段列表 ---------------- */

function renderSegments() {
  const tbody = $('segment-rows');
  if (segments.length === 0) {
    tbody.innerHTML = '<tr><td colspan="9" class="muted">暂无路段</td></tr>';
  } else {
    tbody.innerHTML = segments.map((s) => `
      <tr>
        <td class="num">${s.road_segment_id}</td>
        <td>${escapeHtml(s.road_segment_name)}</td>
        <td>${escapeHtml(s.region_name)}</td>
        <td>${escapeHtml(s.start_point || '—')}</td>
        <td>${escapeHtml(s.end_point || '—')}</td>
        <td class="num">${fmtNum(s.length_m)}</td>
        <td class="num">${s.speed_limit}</td>
        <td class="num">${s.lane_count}</td>
        <td>
          <button class="btn secondary btn-sm" data-edit-seg="${s.road_segment_id}">编辑</button>
          <button class="btn danger btn-sm" data-del-seg="${s.road_segment_id}">删除</button>
        </td>
      </tr>`).join('');
  }
  $('seg-summary').textContent = `共 ${segments.length} 条路段`;
}

async function loadSegments() {
  try {
    segments = await getJSON('/api/segments');
    renderSegments();
    await loadSegmentOptions();
  } catch (err) {
    showError('error', `路段加载失败：${err.message}`);
  }
}

function resetSegmentForm() {
  $('seg-id').value = '';
  $('seg-name').value = '';
  $('seg-start').value = '';
  $('seg-end').value = '';
  $('seg-length').value = '1000';
  $('seg-speed').value = '60';
  $('seg-lanes').value = '4';
  $('seg-submit').textContent = '新增路段';
  $('seg-cancel').hidden = true;
}

$('segment-form').addEventListener('submit', async (event) => {
  event.preventDefault();
  showError('error', '');

  const payload = {
    region_id: Number($('seg-region').value),
    road_segment_name: $('seg-name').value.trim(),
    start_point: $('seg-start').value.trim(),
    end_point: $('seg-end').value.trim(),
    length_m: Number($('seg-length').value),
    speed_limit: Number($('seg-speed').value),
    lane_count: Number($('seg-lanes').value),
  };

  const id = $('seg-id').value;
  const btn = $('seg-submit');
  btn.disabled = true;
  try {
    if (id) {
      await sendJSON('PUT', `/api/segments/${id}`, payload);
    } else {
      await sendJSON('POST', '/api/segments', payload);
    }
    resetSegmentForm();
    await loadSegments();
    showToast(id ? '路段已更新' : '路段已新增');
  } catch (err) {
    showError('error', `保存路段失败：${err.message}`);
  } finally {
    btn.disabled = false;
  }
});

$('seg-cancel').addEventListener('click', resetSegmentForm);

/* ---------------- 卡口列表 ---------------- */

function renderCheckpoints() {
  const tbody = $('checkpoint-rows');
  if (checkpoints.length === 0) {
    tbody.innerHTML = '<tr><td colspan="7" class="muted">暂无卡口</td></tr>';
  } else {
    tbody.innerHTML = checkpoints.map((c) => `
      <tr>
        <td class="num">${c.checkpoint_id}</td>
        <td>${escapeHtml(c.checkpoint_name)}</td>
        <td>${escapeHtml(c.road_segment_name)}</td>
        <td>${escapeHtml(c.direction)}</td>
        <td class="num">${c.lane_count}</td>
        <td>${escapeHtml(c.install_date || '—')}</td>
        <td>
          <button class="btn secondary btn-sm" data-edit-cp="${c.checkpoint_id}">编辑</button>
          <button class="btn danger btn-sm" data-del-cp="${c.checkpoint_id}">删除</button>
        </td>
      </tr>`).join('');
  }
  $('cp-summary').textContent = `共 ${checkpoints.length} 个卡口`;
}

async function loadCheckpoints() {
  try {
    checkpoints = await getJSON('/api/checkpoints');
    renderCheckpoints();
  } catch (err) {
    showError('error', `卡口加载失败：${err.message}`);
  }
}

function resetCheckpointForm() {
  $('cp-id').value = '';
  $('cp-name').value = '';
  $('cp-direction').value = '双向';
  $('cp-lanes').value = '2';
  $('cp-date').value = '';
  $('cp-submit').textContent = '新增卡口';
  $('cp-cancel').hidden = true;
}

$('checkpoint-form').addEventListener('submit', async (event) => {
  event.preventDefault();
  showError('error', '');

  const payload = {
    road_segment_id: Number($('cp-segment').value),
    checkpoint_name: $('cp-name').value.trim(),
    direction: $('cp-direction').value,
    lane_count: Number($('cp-lanes').value),
    install_date: $('cp-date').value,
  };

  const id = $('cp-id').value;
  const btn = $('cp-submit');
  btn.disabled = true;
  try {
    if (id) {
      await sendJSON('PUT', `/api/checkpoints/${id}`, payload);
    } else {
      await sendJSON('POST', '/api/checkpoints', payload);
    }
    resetCheckpointForm();
    await loadCheckpoints();
    showToast(id ? '卡口已更新' : '卡口已新增');
  } catch (err) {
    showError('error', `保存卡口失败：${err.message}`);
  } finally {
    btn.disabled = false;
  }
});

$('cp-cancel').addEventListener('click', resetCheckpointForm);

/* ---------------- 行内操作 ---------------- */

$('segment-rows').addEventListener('click', async (event) => {
  const editId = event.target.getAttribute('data-edit-seg');
  const delId = event.target.getAttribute('data-del-seg');

  if (editId) {
    const s = segments.find((item) => item.road_segment_id === Number(editId));
    if (!s) return;
    $('seg-id').value = s.road_segment_id;
    $('seg-region').value = s.region_id;
    $('seg-name').value = s.road_segment_name;
    $('seg-start').value = s.start_point;
    $('seg-end').value = s.end_point;
    $('seg-length').value = s.length_m;
    $('seg-speed').value = s.speed_limit;
    $('seg-lanes').value = s.lane_count;
    $('seg-submit').textContent = '保存修改';
    $('seg-cancel').hidden = false;
    window.scrollTo({ top: 0, behavior: 'smooth' });
  }

  if (delId) {
    if (!window.confirm('确定删除这个路段吗？')) return;
    try {
      const res = await fetch(`/api/segments/${delId}`, { method: 'DELETE' });
      if (!res.ok && res.status !== 204) {
        const body = await res.json().catch(() => ({}));
        throw new Error(body.error || `HTTP ${res.status}`);
      }
      await loadSegments();
      showToast('路段已删除');
    } catch (err) {
      showError('error', `删除路段失败：${err.message}`);
    }
  }
});

$('checkpoint-rows').addEventListener('click', async (event) => {
  const editId = event.target.getAttribute('data-edit-cp');
  const delId = event.target.getAttribute('data-del-cp');

  if (editId) {
    const c = checkpoints.find((item) => item.checkpoint_id === Number(editId));
    if (!c) return;
    $('cp-id').value = c.checkpoint_id;
    $('cp-segment').value = c.road_segment_id;
    $('cp-name').value = c.checkpoint_name;
    $('cp-direction').value = c.direction;
    $('cp-lanes').value = c.lane_count;
    $('cp-date').value = c.install_date || '';
    $('cp-submit').textContent = '保存修改';
    $('cp-cancel').hidden = false;
    $('checkpoint-form').scrollIntoView({ behavior: 'smooth', block: 'center' });
  }

  if (delId) {
    if (!window.confirm('确定删除这个卡口吗？')) return;
    try {
      const res = await fetch(`/api/checkpoints/${delId}`, { method: 'DELETE' });
      if (!res.ok && res.status !== 204) {
        const body = await res.json().catch(() => ({}));
        throw new Error(body.error || `HTTP ${res.status}`);
      }
      await loadCheckpoints();
      showToast('卡口已删除');
    } catch (err) {
      showError('error', `删除卡口失败：${err.message}`);
    }
  }
});

/* ---------------- 启动 ---------------- */

loadRegions();
loadSegments().then(loadCheckpoints);
