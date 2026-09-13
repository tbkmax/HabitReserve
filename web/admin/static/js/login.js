(() => {
  'use strict';
  const form = document.getElementById('loginForm');
  const status = document.getElementById('loginStatus');
  form.addEventListener('submit', async event => {
    event.preventDefault();
    const button = form.querySelector('button[type="submit"]');
    status.textContent = '';
    button.disabled = true;
    button.textContent = 'Signing in…';
    try {
      const response = await fetch('/api/session', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({email: form.email.value, password: form.password.value})});
      const data = await response.json().catch(() => ({}));
      if (!response.ok) throw new Error(data.error || 'Sign-in failed.');
      window.location.assign('/overview');
    } catch (error) {
      status.textContent = error.message === 'Failed to fetch' ? 'The private service is unavailable. Try again.' : error.message;
      button.disabled = false;
      button.textContent = 'Continue to dashboard';
    }
  });
})();
