(function () {
  const form = document.getElementById('login-form');
  const errorEl = document.getElementById('login-error');
  const submitBtn = document.getElementById('login-submit');

  function showError(msg) {
    errorEl.textContent = msg;
    errorEl.hidden = !msg;
  }

  // 已登录直接进首页
  fetch('/api/auth/me').then((res) => {
    if (res.ok) location.replace('/');
  }).catch(() => {});

  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    showError('');

    const username = document.getElementById('username').value.trim();
    const password = document.getElementById('password').value;
    if (!username || !password) {
      showError('请输入用户名和密码');
      return;
    }

    submitBtn.disabled = true;
    try {
      const res = await fetch('/api/auth/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ username, password }),
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) {
        showError(data.error || `登录失败(HTTP ${res.status})`);
        return;
      }
      location.replace('/');
    } catch (err) {
      showError(`请求失败：${err.message}`);
    } finally {
      submitBtn.disabled = false;
    }
  });
})();
