(function () {
  if (location.pathname === '/login') return;

  const body = document.body;

  async function init() {
    let user;
    try {
      const res = await fetch('/api/auth/me');
      if (!res.ok) {
        location.replace('/login');
        return;
      }
      user = await res.json();
    } catch (err) {
      location.replace('/login');
      return;
    }

    body.dataset.role = user.role;

    // 普通用户只能看仪表盘,访问其他页面时跳回首页
    const page = body.dataset.page;
    if (page && page !== 'dashboard' && user.role !== 'admin') {
      location.replace('/');
      return;
    }

    const chip = document.getElementById('user-chip');
    if (chip) {
      chip.textContent = `${user.username} · ${user.role === 'admin' ? '管理员' : '普通用户'}`;
    }

    const logout = document.getElementById('logout-btn');
    if (logout) {
      logout.addEventListener('click', async () => {
        try {
          await fetch('/api/auth/logout', { method: 'POST' });
        } catch (err) { /* ignore */ }
        location.replace('/login');
      });
    }
  }

  init();
})();
