(function () {
  const $ = (id) => document.getElementById(id);

  const modal = $('nl2sql-modal');
  if (!modal) return;

  const questionEl = $('nl2sql-question');
  const submitBtn = $('nl2sql-submit');
  const errorEl = $('nl2sql-error');
  const loadingEl = $('nl2sql-loading');
  const resultEl = $('nl2sql-result');
  const sqlEl = $('nl2sql-sql');
  const countEl = $('nl2sql-count');
  const tableEl = $('nl2sql-table');

  function esc(v) {
    return String(v)
      .replaceAll('&', '&amp;')
      .replaceAll('<', '&lt;')
      .replaceAll('>', '&gt;')
      .replaceAll('"', '&quot;');
  }

  function showError(msg, sql) {
    errorEl.textContent = msg;
    errorEl.hidden = !msg;
    if (sql) {
      sqlEl.textContent = sql;
      resultEl.hidden = false;
      tableEl.innerHTML = '';
      countEl.textContent = '';
    } else {
      resultEl.hidden = true;
    }
  }

  function openModal() {
    modal.hidden = false;
    showError('');
    loadingEl.hidden = true;
    resultEl.hidden = true;
    setTimeout(() => questionEl.focus(), 50);
  }

  function closeModal() {
    modal.hidden = true;
  }

  function renderResult(data) {
    sqlEl.textContent = data.sql || '';
    countEl.textContent = `共 ${data.rows.length} 行` + (data.rows.length >= 100 ? '（已截断，最多显示 100 行）' : '');

    const head = `<thead><tr>${data.columns.map((c) => `<th>${esc(c)}</th>`).join('')}</tr></thead>`;
    const body = `<tbody>${data.rows.map((row) => `<tr>${row.map((cell) => {
      if (cell === null || cell === undefined) return '<td class="muted">NULL</td>';
      return `<td>${esc(cell)}</td>`;
    }).join('')}</tr>`).join('')}</tbody>`;

    tableEl.innerHTML = data.rows.length === 0
      ? `<thead><tr>${data.columns.map((c) => `<th>${esc(c)}</th>`).join('')}</tr></thead><tbody><tr><td class="muted" colspan="${Math.max(1, data.columns.length)}">查询没有返回数据</td></tr></tbody>`
      : head + body;

    resultEl.hidden = false;
  }

  $('nl2sql-open').addEventListener('click', openModal);
  $('nl2sql-close').addEventListener('click', closeModal);
  modal.addEventListener('click', (event) => {
    if (event.target === modal) closeModal();
  });
  document.addEventListener('keydown', (event) => {
    if (event.key === 'Escape' && !modal.hidden) closeModal();
  });

  document.querySelectorAll('[data-example]').forEach((btn) => {
    btn.addEventListener('click', () => {
      questionEl.value = btn.getAttribute('data-example');
      questionEl.focus();
    });
  });

  $('nl2sql-form').addEventListener('submit', async (event) => {
    event.preventDefault();
    const question = questionEl.value.trim();
    if (!question) {
      showError('请输入问题');
      return;
    }

    showError('');
    resultEl.hidden = true;
    loadingEl.hidden = false;
    submitBtn.disabled = true;

    try {
      const res = await fetch('/api/nl2sql', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ question }),
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) {
        showError(data.error || `HTTP ${res.status}`, data.sql);
        return;
      }
      renderResult(data);
    } catch (err) {
      showError(`请求失败：${err.message}`);
    } finally {
      loadingEl.hidden = true;
      submitBtn.disabled = false;
    }
  });
})();
