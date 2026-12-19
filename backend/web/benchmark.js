(function () {
  const btn = document.getElementById('bench-run');
  const planEl = document.getElementById('bench-plan');
  const statusEl = document.getElementById('bench-status');
  const monthEl = document.getElementById('bench-month');
  if (!btn) return;

  btn.addEventListener('click', async () => {
    const month = monthEl.value || '2026-03';
    btn.disabled = true;
    statusEl.textContent = '执行中…';
    planEl.textContent = '';
    try {
      const res = await fetch(`/api/benchmark/partition?month=${encodeURIComponent(month)}`);
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
      planEl.textContent = data.plan || '（无执行计划）';
      statusEl.textContent = `已执行 ${data.month}`;
    } catch (err) {
      planEl.textContent = '';
      statusEl.textContent = `失败：${err.message}`;
    } finally {
      btn.disabled = false;
    }
  });
})();
