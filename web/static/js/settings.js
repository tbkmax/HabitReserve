(function () {
    const form = document.getElementById('settingsForm');
    const message = document.getElementById('settingsMessage');
    const pageMessage = document.getElementById('settingsMessageFallback');
    const avatar = document.getElementById('avatarPreview');
    const accountForm = document.getElementById('accountForm');
    const accountMessage = document.getElementById('accountMessage');

    async function load() {
        try {
            const response = await window.TimeBankAuth.api('/api/me/settings');
            if (response.status === 401) {
                window.location.replace('/login');
                return;
            }
            const result = await response.json();
            if (!response.ok) throw new Error(result.error || 'Could not load settings.');
            const profile = result.profile;
            form.display_name.value = profile.display_name;
            form.bio.value = profile.bio;
            form.country_code.value = profile.country_code || '';
            form.accent_color.value = profile.accent_color;
            form.banner_preset.value = profile.banner_preset;
            form.visibility.value = profile.visibility;
            form.allow_friend_requests.checked = profile.allow_friend_requests;
            accountForm.email.value = result.user.email;
            avatar.textContent = profile.display_name.trim().charAt(0) || '?';
            avatar.style.backgroundColor = profile.accent_color;
            document.getElementById('bannerPreview').dataset.banner = profile.banner_preset;
            document.getElementById('viewProfile').href = `/profile/${profile.user_id}`;
            form.hidden = false;
            accountForm.hidden = false;
        } catch (error) {
            pageMessage.textContent = error.message;
        }
    }

    form.addEventListener('submit', async event => {
        event.preventDefault();
        message.textContent = '';
        const values = Object.fromEntries(new FormData(form));
        values.allow_friend_requests = form.allow_friend_requests.checked;
        try {
            const response = await window.TimeBankAuth.api('/api/me/settings', { method: 'PATCH', body: JSON.stringify(values) });
            const result = await response.json();
            if (!response.ok) throw new Error(result.error || 'Could not save settings.');
            message.style.color = '#a0c3ec';
            message.textContent = 'Settings saved.';
            avatar.textContent = result.profile.display_name.trim().charAt(0) || '?';
            avatar.style.backgroundColor = result.profile.accent_color;
            document.getElementById('bannerPreview').dataset.banner = result.profile.banner_preset;
        } catch (error) {
            message.style.color = '#ff7a17';
            message.textContent = error.message;
        }
    });

    accountForm.addEventListener('submit', async event => {
        event.preventDefault(); accountMessage.textContent = '';
        const values = Object.fromEntries(new FormData(accountForm));
        try {
            const response = await window.TimeBankAuth.api('/api/me/account', { method: 'PATCH', body: JSON.stringify(values) });
            const result = await response.json();
            if (!response.ok) throw new Error(result.error || 'Could not update account.');
            accountMessage.style.color = '#a0c3ec'; accountMessage.textContent = 'Account updated.';
            accountForm.current_password.value = ''; accountForm.new_password.value = '';
        } catch (error) { accountMessage.style.color = '#ff7a17'; accountMessage.textContent = error.message; }
    });

    form.accent_color.addEventListener('input', () => { avatar.style.backgroundColor = form.accent_color.value; });
    form.banner_preset.addEventListener('change', () => { document.getElementById('bannerPreview').dataset.banner = form.banner_preset.value; });
    document.getElementById('logoutButton').addEventListener('click', async () => {
        await window.TimeBankAuth.api('/api/logout', { method: 'POST' });
        window.TimeBankAuth.setToken('');
        window.location.assign('/');
    });
    load();
})();
