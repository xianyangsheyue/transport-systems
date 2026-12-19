const LEVEL_LABELS = {
  1: '1 · 轻微',
  2: '2 · 一般',
  3: '3 · 较严重',
  4: '4 · 严重',
  5: '5 · 极严重',
};

const state = {
  page: 1,
  size: 20,
  total: 0,
  items: [],
  myId: 0,
  isAdmin: false,
};

const $ = (id) => document.getElementById(id);

/* ---------------- 路段下拉 ---------------- */

async function loadSegments() {
  try {
    const items = await getJSON('/api/road-segments');
    $('segment').innerHTML = items
      .map((item) => `<option value="${item.road_segment_id}">${escapeHtml(item.road_segment_name)}</option>`)
      .join('');
  } catch (err) {
    showError('error', `路段加载失败：${err.message}`);
  }
}

async function loadMe() {
  try {
    const me = await getJSON('/api/auth/me');
    state.myId = me.user_id || 0;
    state.isAdmin = me.role === 'admin';
  } catch (err) { /* auth.js 会处理跳转 */ }
}

/* ---------------- 列表 ---------------- */

function listParams() {
  const params = new URLSearchParams({
    page: String(state.page),
    size: String(state.size),
  });
  const status = $('status').value;
  const level = $('filter-level').value;
  if (status) params.set('status', status);
  if (level !== '0') params.set('level', level);
  return params.toString();
}

function canManage(item) {
  return state.isAdmin || (item.reporter_id && item.reporter_id === state.myId);
}

function renderRows(items) {
  const tbody = $('event-rows');
  if (items.length === 0) {
    tbody.innerHTML = '<tr><td colspan="9" class="muted">没有符合条件的事件</td></tr>';
    return;
  }

  tbody.innerHTML = items.map((item) => {
    const open = item.status === 'open';
    const statusTag = open
      ? '<span class="tag open">进行中</span>'
      : '<span class="tag">已结束</span>';
    let actions = '';
    if (canManage(item)) {
      actions += `<button class="btn secondary btn-sm" data-edit="${item.event_id}">编辑</button> `;
      if (open) {
        actions += `<button class="btn secondary btn-sm" data-close="${item.event_id}">结束</button> `;
      }
      actions += `<button class="btn danger btn-sm" data-delete="${item.event_id}">删除</button>`;
    } else {
      actions = '<span class="muted">—</span>';
    }

    return `
      <tr>
        <td>${formatDateTime(item.start_time)}</td>
        <td>${formatDateTime(item.end_time) || '—'}</td>
        <td>${escapeHtml(item.road_segment_name)}</td>
        <td>${escapeHtml(item.cause || '—')}</td>
        <td class="num">${escapeHtml(LEVEL_LABELS[item.level] || item.level)}</td>
        <td>${escapeHtml(item.description || '—')}</td>
        <td>${escapeHtml(item.reporter_name || '系统/历史')}</td>
        <td>${statusTag}</td>
        <td>${actions}</td>
      </tr>`;
  }).join('');
}

function renderPager() {
  const pages = Math.max(1, Math.ceil(state.total / state.size));
  $('page-info').textContent = `第 ${state.page} / ${pages} 页 · 共 ${fmtNum(state.total)} 条`;
  $('prev').disabled = state.page <= 1;
  $('next').disabled = state.page >= pages;
}

async function loadList(resetPage = false) {
  if (resetPage) state.page = 1;
  showError('error', '');
  try {
    const data = await getJSON(`/api/congestion-events?${listParams()}`);
    // 删除/结束后当前页可能变空,自动回到上一页
    if (data.items.length === 0 && state.page > 1) {
      state.page -= 1;
      return loadList();
    }
    state.total = data.total;
    state.items = data.items;
    renderRows(data.items);
    renderPager();
    $('summary').textContent = `共 ${fmtNum(data.total)} 条`;
  } catch (err) {
    showError('error', `列表加载失败：${err.message}`);
  }
}

/* ---------------- 上报 / 编辑 ---------------- */

function resetForm() {
  $('event-id').value = '';
  $('cause').value = '';
  $('description').value = '';
  $('level').value = '3';
  $('form-title').textContent = '上报事故 / 拥堵';
  $('submit-btn').textContent = '提交上报';
  $('cancel-edit').hidden = true;
}

async function sendJSON(method, url, payload) {
  const res = await fetch(url, {
    method,
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  if (res.status === 204) return null;
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(body.error || `HTTP ${res.status}`);
  return body;
}

$('create-form').addEventListener('submit', async (event) => {
  event.preventDefault();
  showError('error', '');

  const payload = {
    road_segment_id: Number($('segment').value),
    level: Number($('level').value),
    cause: $('cause').value.trim(),
    description: $('description').value.trim(),
  };

  const id = $('event-id').value;
  const btn = $('submit-btn');
  btn.disabled = true;
  try {
    if (id) {
      await sendJSON('PUT', `/api/congestion-events/${id}`, payload);
      showToast('事件已更新');
    } else {
      await sendJSON('POST', '/api/congestion-events', payload);
      showToast('上报成功');
    }
    resetForm();
    await loadList(id ? false : true);
  } catch (err) {
    showError('error', `${id ? '保存修改' : '提交上报'}失败：${err.message}`);
  } finally {
    btn.disabled = false;
  }
});

$('cancel-edit').addEventListener('click', resetForm);

/* ---------------- 行内操作 ---------------- */

$('event-rows').addEventListener('click', async (event) => {
  const editId = event.target.getAttribute('data-edit');
  const closeId = event.target.getAttribute('data-close');
  const deleteId = event.target.getAttribute('data-delete');

  if (editId) {
    const item = state.items.find((x) => x.event_id === Number(editId));
    if (!item) return;
    $('event-id').value = item.event_id;
    $('segment').value = item.road_segment_id;
    $('level').value = item.level;
    $('cause').value = item.cause || '';
    $('description').value = item.description || '';
    $('form-title').textContent = `编辑上报 #${item.event_id}`;
    $('submit-btn').textContent = '保存修改';
    $('cancel-edit').hidden = false;
    $('create-form').scrollIntoView({ behavior: 'smooth', block: 'center' });
    return;
  }

  if (closeId) {
    try {
      await sendJSON('PATCH', `/api/congestion-events/${closeId}/close`);
      await loadList();
      showToast('事件已结束');
    } catch (err) {
      showError('error', `结束失败：${err.message}`);
    }
    return;
  }

  if (deleteId) {
    if (!window.confirm('确定删除这条上报记录吗？')) return;
    try {
      await sendJSON('DELETE', `/api/congestion-events/${deleteId}`);
      await loadList();
      showToast('事件已删除');
    } catch (err) {
      showError('error', `删除失败：${err.message}`);
    }
  }
});

/* ---------------- 筛选 / 分页 / 导出 ---------------- */

$('status').addEventListener('change', () => loadList(true));
$('filter-level').addEventListener('change', () => loadList(true));
$('refresh').addEventListener('click', () => loadList());

$('prev').addEventListener('click', () => {
  if (state.page > 1) {
    state.page -= 1;
    loadList();
  }
});

$('next').addEventListener('click', () => {
  const pages = Math.max(1, Math.ceil(state.total / state.size));
  if (state.page < pages) {
    state.page += 1;
    loadList();
  }
});

$('export').addEventListener('click', () => {
  window.location.href = '/api/export/congestion-events.csv';
});

/* ---------------- 启动 ---------------- */

loadMe().then(() => {
  loadSegments();
  loadList();
});
