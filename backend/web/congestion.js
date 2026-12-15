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

function renderRows(items) {
  const tbody = $('event-rows');
  if (items.length === 0) {
    tbody.innerHTML = '<tr><td colspan="7" class="muted">没有符合条件的事件</td></tr>';
    return;
  }

  tbody.innerHTML = items.map((item) => {
    const open = item.status === 'open';
    const statusTag = open
      ? '<span class="tag open">进行中</span>'
      : '<span class="tag">已结束</span>';
    const actions = open
      ? `<button class="btn secondary btn-sm" data-close="${item.event_id}">结束</button>
         <button class="btn danger btn-sm" data-delete="${item.event_id}">删除</button>`
      : `<button class="btn danger btn-sm" data-delete="${item.event_id}">删除</button>`;

    return `
      <tr>
        <td>${escapeHtml(item.road_segment_name)}</td>
        <td>${formatDateTime(item.start_time)}</td>
        <td>${formatDateTime(item.end_time)}</td>
        <td class="num">${escapeHtml(LEVEL_LABELS[item.level] || item.level)}</td>
        <td>${escapeHtml(item.cause || '—')}</td>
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
    renderRows(data.items);
    renderPager();
    $('summary').textContent = `共 ${fmtNum(data.total)} 条`;
  } catch (err) {
    showError('error', `列表加载失败：${err.message}`);
  }
}

/* ---------------- 操作 ---------------- */

async function closeEvent(id) {
  try {
    await fetch(`/api/congestion-events/${id}/close`, { method: 'PATCH' })
      .then(async (res) => {
        if (!res.ok) {
          const body = await res.json().catch(() => ({}));
          throw new Error(body.error || `HTTP ${res.status}`);
        }
      });
    await loadList();
    showToast('事件已结束');
  } catch (err) {
    showError('error', `结束失败：${err.message}`);
  }
}

async function deleteEvent(id) {
  if (!window.confirm('确定删除这条拥堵事件吗？')) return;
  try {
    const res = await fetch(`/api/congestion-events/${id}`, { method: 'DELETE' });
    if (!res.ok && res.status !== 204) {
      const body = await res.json().catch(() => ({}));
      throw new Error(body.error || `HTTP ${res.status}`);
    }
    await loadList();
    showToast('事件已删除');
  } catch (err) {
    showError('error', `删除失败：${err.message}`);
  }
}

/* ---------------- 事件绑定 ---------------- */

$('create-form').addEventListener('submit', async (event) => {
  event.preventDefault();
  showError('error', '');

  const payload = {
    road_segment_id: Number($('segment').value),
    level: Number($('level').value),
    cause: $('cause').value.trim(),
  };

  const submitBtn = $('create-form').querySelector('button[type="submit"]');
  submitBtn.disabled = true;
  try {
    const res = await fetch('/api/congestion-events', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    if (!res.ok) {
      const body = await res.json().catch(() => ({}));
      throw new Error(body.error || `HTTP ${res.status}`);
    }
    $('cause').value = '';
    await loadList(true);
    showToast('事件已新增');
  } catch (err) {
    showError('error', `新增失败：${err.message}`);
  } finally {
    submitBtn.disabled = false;
  }
});

$('event-rows').addEventListener('click', (event) => {
  const closeId = event.target.getAttribute('data-close');
  const deleteId = event.target.getAttribute('data-delete');
  if (closeId) closeEvent(closeId);
  if (deleteId) deleteEvent(deleteId);
});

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

loadSegments();
loadList();
