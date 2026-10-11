(function () {
    const username = document.getElementById('username');
    if (!username) return;
    const code = document.getElementById('recoveryCode');
    const message = document.getElementById('recoveryMessage');
    const check = document.getElementById('checkPasskey');
    const form = document.getElementById('resetForm');
    const password = document.getElementById('password');
    const confirmation = document.getElementById('confirmation');
    let grant = null;
    async function post(path, body) {
        const response = await window.TimeBankAuth.api(path, { method: 'POST', body: JSON.stringify(body) });
        const result = response.status === 204 ? {} : await response.json();
        if (!response.ok) throw new Error(result.error || 'Recovery failed.');
        return result;
    }
    check.addEventListener('click', async () => {
        message.textContent = '';
        if (!username.value.trim()) { message.textContent = 'Enter your account username first.'; return; }
        check.disabled = true;
        try {
            const begin = await post('/api/recovery/begin', { username: username.value.trim() });
            const credential = await window.HabitReservePasskey.get(begin.options);
            grant = await post('/api/recovery/finish', { username: username.value.trim(), challenge_id: begin.challenge_id, credential });
            code.value = '';
            message.textContent = 'Passkey confirmed. Enter a new password below.';
        } catch (error) { message.textContent = window.HabitReservePasskey.message(error); }
        finally { check.disabled = false; }
    });
    form.addEventListener('submit', async event => {
        event.preventDefault(); message.textContent = '';
        if (!username.value.trim()) { message.textContent = 'Enter your account username.'; return; }
        if (password.value !== confirmation.value) { message.textContent = 'Passwords do not match.'; return; }
        if (!grant && !code.value.trim()) { message.textContent = 'Use a passkey or enter a recovery code first.'; return; }
        const button = form.querySelector('[type="submit"]'); button.disabled = true;
        try {
            const recoveryCode = grant ? '' : window.HabitReservePasskey.singleRecoveryCode(code.value);
            await post('/api/recovery/reset', {
                username: username.value.trim(), recovery_code: recoveryCode,
                grant_id: grant?.grant_id || '', reset_token: grant?.reset_token || '',
                password: password.value, password_confirmation: confirmation.value,
            });
            grant = null;
            message.textContent = 'Password reset. Sign in with your account username and new password.';
            window.setTimeout(() => window.location.assign('/login'), 1200);
        } catch (error) { message.textContent = error.message; button.disabled = false; }
    });
})();
