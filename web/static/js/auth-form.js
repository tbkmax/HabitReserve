(function () {
    const form = document.querySelector('[data-auth-form]');
    if (!form) return;
    const message = form.querySelector('.form-message');
    const submit = form.querySelector('[type="submit"]');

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

    form.addEventListener('submit', async event => {
        event.preventDefault();
        message.textContent = '';
        submit.disabled = true;
        const values = Object.fromEntries(new FormData(form));
		let accountCreated = false;
		if (form.dataset.endpoint === '/api/register') values.time_bank = localTimeBank();
        try {
            let response = await window.TimeBankAuth.api(form.dataset.endpoint, {
                method: 'POST',
                body: JSON.stringify(values),
            });
            let result = await response.json();
            if (!response.ok) throw responseError(response, result, 'Something went wrong');

            if (form.dataset.endpoint === '/api/register') {
				accountCreated = true;
                response = await window.TimeBankAuth.api('/api/login', {
                    method: 'POST',
                    body: JSON.stringify({ email: values.email, password: values.password }),
                });
                result = await response.json();
                if (!response.ok) throw responseError(response, result, 'Account created. Please log in.');
            }
            window.TimeBankAuth.setToken('');
			const next = new URLSearchParams(window.location.search).get('next');
			window.location.assign(next && next.startsWith('/') && !next.startsWith('//') ? next : '/');
        } catch (error) {
			message.textContent = accountCreated ? `Account created. ${error.message} Use “Already registered?” to continue.` : error.message;
			if (accountCreated) return;
			if (error.retryAfter > 0) {
				window.setTimeout(() => { submit.disabled = false; }, error.retryAfter * 1000);
			} else {
				submit.disabled = false;
			}
        }
    });
})();
