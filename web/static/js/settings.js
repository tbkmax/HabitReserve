(function () {
    const form = document.getElementById('settingsForm');
    const message = document.getElementById('settingsMessage');
    const pageMessage = document.getElementById('settingsMessageFallback');
    const avatar = document.getElementById('avatarPreview');
    const accountForm = document.getElementById('accountForm');
    const accountMessage = document.getElementById('accountMessage');
    const deleteAccountForm = document.getElementById('deleteAccountForm');
    const deleteAccountMessage = document.getElementById('deleteAccountMessage');
    const deleteAccountButton = document.getElementById('deleteAccountButton');
    let currentUsername = '';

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
            currentUsername = profile.display_name;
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
            deleteAccountForm.hidden = result.user.can_self_delete !== true;
            document.getElementById('deleteUsernameHint').textContent = `Enter ${currentUsername} exactly.`;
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
            currentUsername = result.profile.display_name;
            deleteAccountForm.username.value = '';
            deleteAccountButton.disabled = true;
            document.getElementById('deleteUsernameHint').textContent = `Enter ${currentUsername} exactly.`;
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

    deleteAccountForm.username.addEventListener('input', () => {
        deleteAccountButton.disabled = deleteAccountForm.username.value.trim() !== currentUsername;
    });

    deleteAccountForm.addEventListener('submit', async event => {
        event.preventDefault();
        deleteAccountMessage.textContent = '';
        const username = deleteAccountForm.username.value.trim();
        if (username !== currentUsername) {
            deleteAccountMessage.style.color = '#ff7a17';
            deleteAccountMessage.textContent = 'Username does not match.';
            return;
        }
        if (!window.confirm(`Permanently delete the account ${currentUsername}? This cannot be undone.`)) return;
        deleteAccountButton.disabled = true;
        try {
            const response = await window.TimeBankAuth.api('/api/me/account', { method: 'DELETE', body: JSON.stringify({ username }) });
            if (!response.ok) {
                const result = await response.json();
                const error = new Error(result.error || 'Could not delete account.');
                error.status = response.status;
                throw error;
            }
            window.TimeBankAuth.setToken('');
            window.location.replace('/');
        } catch (error) {
            deleteAccountMessage.style.color = '#ff7a17';
            deleteAccountMessage.textContent = error.message;
            if (error.status === 403) {
                deleteAccountForm.hidden = true;
                pageMessage.textContent = 'Account deletion is no longer available for this account.';
            }
            deleteAccountButton.disabled = deleteAccountForm.username.value.trim() !== currentUsername;
        }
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
