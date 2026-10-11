(function () {
    const form = document.querySelector('[data-auth-form]');
    if (!form) return;
    const message = form.querySelector('.form-message');
    const submit = form.querySelector('[type="submit"]');
    const isRegister = form.dataset.endpoint === '/api/register';
    const passkeyMode = document.getElementById('passkeyMode');
    const emailField = document.getElementById('legacyEmailField');
    const passkeyAdvice = document.getElementById('passkeyAdvice');
    const emailDetails = form.querySelector('details');

    if (emailDetails) {
        const updateLoginMethod = () => {
            form.querySelector('[name="username"]').required = !emailDetails.open;
            form.querySelector('[name="email"]').required = emailDetails.open;
        };
        emailDetails.addEventListener('toggle', updateLoginMethod);
        updateLoginMethod();
    }
    if (isRegister) {
        const updateSignupMode = () => {
            const passkey = passkeyMode.checked;
            emailField.hidden = passkey;
            emailField.querySelector('input').required = !passkey;
            passkeyAdvice.hidden = !passkey;
        };
        passkeyMode.addEventListener('change', updateSignupMode);
        window.TimeBankAuth.api('/api/security/config').then(response => response.json()).then(config => {
            if (config.signup_required) {
                passkeyMode.checked = true;
                passkeyMode.disabled = true;
                document.getElementById('passkeyModeLabel').hidden = true;
            }
            if (!config.available && !config.signup_required) {
                passkeyMode.disabled = true;
                document.getElementById('passkeyModeLabel').title = 'Passkey signup needs HTTPS.';
            }
            updateSignupMode();
        }).catch(() => { message.textContent = 'Could not load registration options. Refresh this page.'; submit.disabled = true; });
    }

	function responseError(response, result, fallback) {
		const retryAfter = Math.max(0, Number.parseInt(response.headers.get('Retry-After') || '0', 10) || 0);
		const error = new Error(response.status === 429 && retryAfter
			? `Too many attempts. Try again in about ${retryAfter} seconds.`
			: result.error || fallback);
		error.retryAfter = retryAfter;
		return error;
	}

    function localTimeBank() {
		const fallback = { balance_seconds: 0, mode: 'idle', activity_mode: '', activity_elapsed_seconds: 0 };
		try {
            const guestV2 = JSON.parse(localStorage.getItem('timeBankGuestData_v2') || 'null');
            if (guestV2 && Number.isFinite(guestV2.balance_ms_at_boundary) &&
                Number.isFinite(guestV2.activity_ms_at_boundary) && Number.isFinite(guestV2.boundary_at)) {
                const mode = guestV2.mode === 'working' || guestV2.mode === 'playing' ? guestV2.mode : 'idle';
                const elapsed = mode === 'idle' ? 0 : Math.max(0, Date.now() - guestV2.boundary_at);
                const balanceMs = guestV2.balance_ms_at_boundary +
                    (mode === 'working' ? elapsed : mode === 'playing' ? -elapsed : 0);
                return {
                    balance_seconds: Math.trunc(balanceMs / 1000),
                    balance_milliseconds: Math.trunc(balanceMs),
                    mode,
                    activity_mode: guestV2.activity_mode || '',
                    activity_elapsed_seconds: Math.floor((guestV2.activity_ms_at_boundary + elapsed) / 1000),
                    activity_elapsed_milliseconds: Math.trunc(guestV2.activity_ms_at_boundary + elapsed),
                    sessions: localSessions(),
                };
            }
            const saved = JSON.parse(localStorage.getItem('timeBankGuestData_v1'));
			if (!saved || !Number.isFinite(saved.timeBank)) return fallback;
			let balance = Math.floor(saved.timeBank);
			let activityElapsed = Number.isFinite(saved.activityElapsed) ? Math.max(0, Math.floor(saved.activityElapsed)) : 0;
			const mode = saved.mode === 'working' || saved.mode === 'playing' ? saved.mode : 'idle';
			const activityMode = saved.activityMode === 'working' || saved.activityMode === 'playing' ? saved.activityMode : '';
			if (mode !== 'idle' && Number.isFinite(saved.lastTickTimestamp)) {
				const elapsed = Math.max(0, Math.floor((Date.now() - saved.lastTickTimestamp) / 1000));
				balance += mode === 'working' ? elapsed : -elapsed;
				activityElapsed += elapsed;
			}
			return { balance_seconds: balance, mode, activity_mode: activityMode, activity_elapsed_seconds: activityElapsed, sessions: localSessions() };
		} catch (_) {
			return fallback;
		}
	}

	function localSessions() {
		try {
			const points = JSON.parse(localStorage.getItem('timeBankGuestHistory_v1'));
			if (!Array.isArray(points)) return [];
			const timeline = points.slice();
			const last = timeline[timeline.length - 1];
			if (last && (last.m === 'working' || last.m === 'playing')) {
				timeline.push({ t: Date.now(), m: 'idle', b: last.b });
			}
			const sessions = [];
			for (let index = 0; index < timeline.length - 1; index++) {
				const start = timeline[index];
				const end = timeline[index + 1];
				if (!start || !end || (start.m !== 'working' && start.m !== 'playing') || !Number.isFinite(start.t) || !Number.isFinite(end.t)) continue;
				const durationMilliseconds = Math.trunc(end.t - start.t);
				if (durationMilliseconds > 0) sessions.push({
					mode: start.m, started_at: new Date(start.t).toISOString(), ended_at: new Date(end.t).toISOString(),
					duration_seconds: Math.floor(durationMilliseconds / 1000), duration_milliseconds: durationMilliseconds,
				});
			}
			return sessions.slice(-2000);
		} catch (_) { return []; }
	}

    async function showRecoveryCodes(codes) {
        const card = document.getElementById('recoveryCodesCard');
        const text = document.getElementById('recoveryCodesText');
        const content = `HabitReserve recovery codes\nAccount username: ${form.username.value.trim()}\n\n${codes.join('\n')}\n`;
        window.HabitReservePasskey.renderRecoveryCodes(text, codes);
        form.hidden = true;
        card.hidden = false;
        document.getElementById('copyRecoveryCodes').onclick = () => navigator.clipboard.writeText(content);
        document.getElementById('downloadRecoveryCodes').onclick = () => {
            const url = URL.createObjectURL(new Blob([content], { type: 'text/plain' }));
            const link = document.createElement('a'); link.href = url; link.download = 'habitreserve-recovery-codes.txt'; link.click();
            window.setTimeout(() => URL.revokeObjectURL(url), 1000);
        };
        document.getElementById('printRecoveryCodes').onclick = () => window.print();
        await new Promise(resolve => { document.getElementById('savedRecoveryCodes').onclick = resolve; });
        text.replaceChildren();
        card.hidden = true;
    }

    form.addEventListener('submit', async event => {
        event.preventDefault();
        message.textContent = '';
        submit.disabled = true;
        const values = Object.fromEntries(new FormData(form));
		let accountCreated = false;
		let passkeyFinishSubmitted = false;
        if (isRegister) values.time_bank = localTimeBank();
        try {
            let response, result;
            if (isRegister && passkeyMode.checked) {
                delete values.email;
                response = await window.TimeBankAuth.api('/api/register/begin', { method: 'POST', body: JSON.stringify(values) });
                result = await response.json();
                if (!response.ok) throw responseError(response, result, 'Could not start passkey registration.');
                const credential = await window.HabitReservePasskey.create(result.options);
				passkeyFinishSubmitted = true;
                response = await window.TimeBankAuth.api('/api/register/finish', { method: 'POST', body: JSON.stringify({ pending_id: result.pending_id, credential }) });
                result = await response.json();
                if (!response.ok) throw responseError(response, result, 'Could not finish passkey registration. If the account exists, log in and regenerate recovery codes.');
                accountCreated = true;
                await showRecoveryCodes(result.recovery_codes);
            } else {
                if (!isRegister) {
                    const useEmail = emailDetails && emailDetails.open;
                    if (useEmail) delete values.username; else delete values.email;
                }
                response = await window.TimeBankAuth.api(form.dataset.endpoint, { method: 'POST', body: JSON.stringify(values) });
                result = await response.json();
                if (!response.ok) throw responseError(response, result, 'Something went wrong');
                if (isRegister) accountCreated = true;
            }
            if (isRegister) {
                response = await window.TimeBankAuth.api('/api/login', {
                    method: 'POST',
                    body: JSON.stringify(passkeyMode.checked
                        ? { username: values.username, password: values.password }
                        : { email: values.email, password: values.password }),
                });
                result = await response.json();
                if (!response.ok) throw responseError(response, result, 'Account created. Please log in.');
            }
            window.TimeBankAuth.setToken('');
			const next = new URLSearchParams(window.location.search).get('next');
			window.location.assign(next && next.startsWith('/') && !next.startsWith('//') ? next : '/');
        } catch (error) {
			message.textContent = accountCreated ? `Account created. ${error.message} Use “Already registered?” to continue.`
				: (passkeyFinishSubmitted
					? `${window.HabitReservePasskey.message(error)} If the account was created, sign in and regenerate recovery codes in Settings.`
					: (isRegister && passkeyMode.checked ? window.HabitReservePasskey.message(error) : error.message));
			if (accountCreated) return;
			if (error.retryAfter > 0) {
				window.setTimeout(() => { submit.disabled = false; }, error.retryAfter * 1000);
			} else {
				submit.disabled = false;
			}
        }
    });
})();
