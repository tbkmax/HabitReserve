(function () {
    const form = document.getElementById('settingsForm');
    if (!form) return;
    const message = document.getElementById('settingsMessage');
    const pageMessage = document.getElementById('settingsMessageFallback');
    const avatar = document.getElementById('avatarPreview');
    const accountForm = document.getElementById('accountForm');
    const accountMessage = document.getElementById('accountMessage');
    const deleteAccountForm = document.getElementById('deleteAccountForm');
    const deleteAccountMessage = document.getElementById('deleteAccountMessage');
    const deleteAccountButton = document.getElementById('deleteAccountButton');
    const passkeyCard = document.getElementById('passkeyCard');
    const passkeyList = document.getElementById('passkeyList');
    const passkeyMessage = document.getElementById('passkeyMessage');
    let currentUsername = '';
    let passkeys = [];

    async function api(path, method = 'GET', body) {
        const response = await window.TimeBankAuth.api(path, {
            method, ...(body === undefined ? {} : { body: JSON.stringify(body) }),
        });
        const result = response.status === 204 ? {} : await response.json();
        if (!response.ok) {
            const error = new Error(result.error || 'Request failed.');
            error.status = response.status;
            throw error;
        }
        return result;
    }

    async function stepUp(purpose) {
        const begin = await api('/api/me/security/step-up/begin', 'POST', { purpose });
        const credential = await window.HabitReservePasskey.get(begin.options);
        return api('/api/me/security/step-up/finish', 'POST', { purpose, challenge_id: begin.challenge_id, credential });
    }

    async function loadPasskeys() {
        const result = await api('/api/me/security/passkeys');
        passkeys = result.passkeys || [];
        passkeyList.replaceChildren();
        for (const key of passkeys) {
            const item = document.createElement('li');
            const title = document.createElement('span');
            title.textContent = `${key.name || `Passkey #${key.id}`} · ${key.tested_at ? 'tested' : 'use once before replacing another key'}`;
            const remove = document.createElement('button');
            remove.className = 'button'; remove.type = 'button'; remove.textContent = 'Remove';
            remove.addEventListener('click', async () => {
                passkeyMessage.textContent = '';
                if (!window.confirm(`Remove ${key.name || `passkey #${key.id}`}?`)) return;
                remove.disabled = true;
                try {
                    const proof = await stepUp('passkey-remove');
                    await api('/api/me/security/passkeys/remove', 'POST', { passkey_id: key.id, ...proof });
                    await loadPasskeys();
                    passkeyMessage.textContent = 'Passkey removed.';
                } catch (error) { passkeyMessage.textContent = window.HabitReservePasskey.message(error); remove.disabled = false; }
            });
            item.append(title, remove); passkeyList.append(item);
        }
        document.getElementById('initialPasskeyPasswordField').hidden = passkeys.length > 0;
        passkeyCard.hidden = false;
    }

    async function load() {
        try {
            const response = await window.TimeBankAuth.api('/api/me/settings');
            if (response.status === 401) { window.location.replace('/login'); return; }
            const result = await response.json();
            if (!response.ok) throw new Error(result.error || 'Could not load settings.');
            const profile = result.profile;
            currentUsername = result.user.login_name;
            form.display_name.value = profile.display_name;
            form.bio.value = profile.bio;
            form.country_code.value = profile.country_code || '';
            form.accent_color.value = profile.accent_color;
            form.banner_preset.value = profile.banner_preset;
            form.visibility.value = profile.visibility;
            form.allow_friend_requests.checked = profile.allow_friend_requests;
            accountForm.login_name.value = currentUsername;
            document.getElementById('legacyEmailStatus').textContent = result.user.email
                ? `Existing email: ${result.user.email} (unverified; not used for recovery)`
                : 'No email saved. Email is not needed for sign-in or recovery.';
            avatar.textContent = profile.display_name.trim().charAt(0) || '?';
            avatar.style.backgroundColor = profile.accent_color;
            document.getElementById('bannerPreview').dataset.banner = profile.banner_preset;
            document.getElementById('viewProfile').href = `/profile/${profile.user_id}`;
            form.hidden = false; accountForm.hidden = false;
            deleteAccountForm.hidden = result.user.can_self_delete !== true;
            document.getElementById('deleteUsernameHint').textContent = `Enter ${currentUsername} exactly.`;
            await loadPasskeys();
        } catch (error) { pageMessage.textContent = error.message; }
    }

    form.addEventListener('submit', async event => {
        event.preventDefault(); message.textContent = '';
        const values = Object.fromEntries(new FormData(form));
        values.allow_friend_requests = form.allow_friend_requests.checked;
        try {
            const result = await api('/api/me/settings', 'PATCH', values);
            message.style.color = '#a0c3ec'; message.textContent = 'Settings saved.';
            avatar.textContent = result.profile.display_name.trim().charAt(0) || '?';
            avatar.style.backgroundColor = result.profile.accent_color;
            document.getElementById('bannerPreview').dataset.banner = result.profile.banner_preset;
        } catch (error) { message.style.color = '#ff7a17'; message.textContent = error.message; }
    });

    accountForm.addEventListener('submit', async event => {
        event.preventDefault(); accountMessage.textContent = '';
        const values = Object.fromEntries(new FormData(accountForm));
        const changePassword = Boolean(values.new_password);
        const changeUsername = values.login_name.trim() !== currentUsername;
        if (changePassword === changeUsername) {
            accountMessage.textContent = changePassword ? 'Change your password and account username separately.' : 'Enter a different account username or a new password.';
            return;
        }
        if (changePassword) values.login_name = '';
        const button = accountForm.querySelector('[type="submit"]'); button.disabled = true;
        try {
            const proof = await stepUp(changePassword ? 'password-change' : 'username-change');
            await api('/api/me/account', 'PATCH', { ...values, ...proof });
            window.TimeBankAuth.setToken('');
            window.location.assign('/login');
        } catch (error) { accountMessage.textContent = window.HabitReservePasskey.message(error); button.disabled = false; }
    });

    document.getElementById('addPasskey').addEventListener('click', async event => {
        const button = event.currentTarget; button.disabled = true; passkeyMessage.textContent = '';
        try {
            let proof = {};
            if (passkeys.length) {
                const recoveryCodeInput = document.getElementById('managementRecoveryCode').value.trim();
                const recoveryCode = recoveryCodeInput
                    ? window.HabitReservePasskey.singleRecoveryCode(recoveryCodeInput) : '';
                proof = recoveryCode
                    ? await api('/api/me/security/recover-management', 'POST', { recovery_code: recoveryCode })
                    : await stepUp('passkey-add');
            }
            const begin = await api('/api/me/security/passkeys/begin', 'POST', {
                current_password: document.getElementById('initialPasskeyPassword').value, ...proof,
            });
            const credential = await window.HabitReservePasskey.create(begin.options);
            const completed = await api('/api/me/security/passkeys/finish', 'POST', {
                challenge_id: begin.challenge_id, initial: begin.initial, credential, name: document.getElementById('passkeyName').value.trim(),
            });
            document.getElementById('initialPasskeyPassword').value = '';
            document.getElementById('managementRecoveryCode').value = '';
            await loadPasskeys();
            if (completed.recovery_codes?.length) {
                passkeyMessage.textContent = 'Passkey added. Save the recovery codes now.';
                await showCodes(completed.recovery_codes);
            } else {
                passkeyMessage.textContent = 'Passkey added. Use it once before removing another passkey.';
            }
        } catch (error) { passkeyMessage.textContent = window.HabitReservePasskey.message(error); }
        finally { button.disabled = false; }
    });

    async function showCodes(codes) {
        const section = document.getElementById('settingsRecoveryCodes');
        const text = document.getElementById('settingsRecoveryCodesText');
        const content = `HabitReserve recovery codes\nAccount username: ${currentUsername}\n\n${codes.join('\n')}\n`;
        window.HabitReservePasskey.renderRecoveryCodes(text, codes); section.hidden = false;
        document.getElementById('copySettingsCodes').onclick = () => navigator.clipboard.writeText(content);
        document.getElementById('downloadSettingsCodes').onclick = () => {
            const url = URL.createObjectURL(new Blob([content], { type: 'text/plain' }));
            const link = document.createElement('a'); link.href = url; link.download = 'habitreserve-recovery-codes.txt'; link.click();
            window.setTimeout(() => URL.revokeObjectURL(url), 1000);
        };
        document.getElementById('printSettingsCodes').onclick = () => window.print();
        await new Promise(resolve => { document.getElementById('savedSettingsCodes').onclick = resolve; });
        text.replaceChildren(); section.hidden = true;
    }

    document.getElementById('regenerateCodes').addEventListener('click', async event => {
        const button = event.currentTarget; button.disabled = true; passkeyMessage.textContent = '';
        try {
            const proof = await stepUp('codes-regenerate');
            const result = await api('/api/me/security/recovery-codes', 'POST', proof);
            await showCodes(result.recovery_codes);
            passkeyMessage.textContent = 'Recovery codes regenerated. Older codes no longer work.';
        } catch (error) { passkeyMessage.textContent = window.HabitReservePasskey.message(error); }
        finally { button.disabled = false; }
    });

    deleteAccountForm.username.addEventListener('input', () => {
        deleteAccountButton.disabled = deleteAccountForm.username.value.trim() !== currentUsername;
    });
    deleteAccountForm.addEventListener('submit', async event => {
        event.preventDefault(); deleteAccountMessage.textContent = '';
        const username = deleteAccountForm.username.value.trim();
        if (username !== currentUsername) { deleteAccountMessage.textContent = 'Account username does not match.'; return; }
        if (!window.confirm(`Permanently delete the account ${currentUsername}? This cannot be undone.`)) return;
        deleteAccountButton.disabled = true;
        try {
            const proof = await stepUp('self-delete');
            await api('/api/me/account', 'DELETE', { username, ...proof });
            window.TimeBankAuth.setToken(''); window.location.replace('/');
        } catch (error) {
            deleteAccountMessage.textContent = window.HabitReservePasskey.message(error);
            deleteAccountButton.disabled = false;
        }
    });

    form.accent_color.addEventListener('input', () => { avatar.style.backgroundColor = form.accent_color.value; });
    form.banner_preset.addEventListener('change', () => { document.getElementById('bannerPreview').dataset.banner = form.banner_preset.value; });
    document.getElementById('logoutButton').addEventListener('click', async () => {
        await window.TimeBankAuth.api('/api/logout', { method: 'POST' });
        window.TimeBankAuth.setToken(''); window.location.assign('/');
    });
    load();
})();
