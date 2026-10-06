(function() {
    // ─── DOM References ───
    const timeDisplay = document.getElementById('timeDisplay');
    const activityTimer = document.getElementById('activityTimer');
    const activityTimerLabel = document.getElementById('activityTimerLabel');
    const activityTimeDisplay = document.getElementById('activityTimeDisplay');
    const modeDot = document.getElementById('modeDot');
    const modeLabel = document.getElementById('modeLabel');
    const modeIndicator = document.getElementById('modeIndicator');
    const timerCard = document.getElementById('timerCard');
    const toast = document.getElementById('toast');
    const btnWork = document.getElementById('btnWork');
    const btnPlay = document.getElementById('btnPlay');
    const btnStop = document.getElementById('btnStop');
    const btnResetActivity = document.getElementById('btnResetActivity');

    // ─── State ───
    const STORAGE_KEY = 'timeBankGuestData_v1';
    const HISTORY_KEY = 'timeBankGuestHistory_v1';
    const HISTORY_LIMIT = 2000;
    let timeBank = 0; // total banked seconds (can be negative)
    let mode = 'idle'; // 'idle' | 'working' | 'playing'
    let activityMode = null; // last activity whose elapsed time is displayed
    let activityElapsed = 0; // elapsed seconds for the displayed activity
    let timerInterval = null;
    let lastTickTimestamp = null;
    let activeAnchorTimestamp = null;
    let pendingActionAnchorTimestamp = null;
    let actionInFlight = false;
    let previousActionState = null;
    let stateVersion = 0;
    let lastServerNowTimestamp = 0;
    let serverClockOffsetMs = null;
    let audioCtx = null;
    let toastTimeout = null;
	let signedIn = false;
	let initialSyncPending = true;
	let queuedInitialActions = [];
	let syncInFlight = false;
	let syncInterval = null;
	let eventSource = null;
	const stateChannel = 'BroadcastChannel' in window ? new BroadcastChannel('time-bank-state') : null;

    // ─── Persistence ───
    function saveState() {
        const data = {
            timeBank: timeBank,
            mode: mode,
            activityMode: activityMode,
            activityElapsed: activityElapsed,
            // An idle timer must never carry a timestamp that can be
            // mistaken for the beginning of another running session.
            lastTickTimestamp: mode === 'idle'
                ? null
                : (lastTickTimestamp || Date.now()),
            updatedAt: Date.now(),
        };
        try {
            localStorage.setItem(STORAGE_KEY, JSON.stringify(data));
        } catch (e) {
            // localStorage unavailable or full — silently fail
        }
    }

    function loadAndReconcileState() {
        try {
            const raw = localStorage.getItem(STORAGE_KEY);
            if (!raw) return;
            const saved = JSON.parse(raw);
            let savedTimeBank = typeof saved.timeBank === 'number' ? Math.floor(saved.timeBank) : 0;
            const savedMode = saved.mode;
            const savedActivityMode = saved.activityMode === 'working' || saved.activityMode === 'playing'
                ? saved.activityMode
                : null;
            let savedActivityElapsed = typeof saved.activityElapsed === 'number'
                ? Math.max(0, Math.floor(saved.activityElapsed))
                : 0;
            const savedTimestamp = typeof saved.lastTickTimestamp === 'number' ? saved.lastTickTimestamp : null;

            if (savedTimestamp && (savedMode === 'working' || savedMode === 'playing')) {
                const elapsedSeconds = Math.floor((Date.now() - savedTimestamp) / 1000);
                if (elapsedSeconds > 0) {
                    if (savedMode === 'working') {
                        savedTimeBank += elapsedSeconds;
                    } else if (savedMode === 'playing') {
                        savedTimeBank -= elapsedSeconds;
                    }
                    if (savedActivityMode === savedMode) {
                        savedActivityElapsed += elapsedSeconds;
                    }
                }
            }
            timeBank = savedTimeBank;
            mode = savedMode === 'working' || savedMode === 'playing' ? savedMode : 'idle';
            activityMode = savedActivityMode;
            activityElapsed = savedActivityElapsed;
        } catch (e) {
            // Corrupted data — reset
            timeBank = 0;
            mode = 'idle';
            activityMode = null;
            activityElapsed = 0;
        }
	lastTickTimestamp = mode === 'idle' ? null : Date.now();
        activeAnchorTimestamp = lastTickTimestamp;
        saveState();
    }

	function applyServerState(state, announce = true) {
		if (!state || !Number.isFinite(state.balance_seconds)) return;
		const incomingVersion = Number.isFinite(state.version) ? Math.floor(state.version) : 0;
		const serverNowTimestamp = Date.parse(state.server_now || '');
		if (actionInFlight && incomingVersion <= stateVersion) return;
		if (incomingVersion < stateVersion) return;
		if (incomingVersion === stateVersion && Number.isFinite(serverNowTimestamp)
			&& serverNowTimestamp <= lastServerNowTimestamp) return;
		if (mode !== 'idle') tick();
		const keepLocalProgress = !initialSyncPending && mode === state.mode
			&& (actionInFlight || incomingVersion === stateVersion);
		const localBalance = timeBank;
		const localActivityElapsed = activityElapsed;
		stopInterval();
		timeBank = Math.floor(state.balance_seconds);
		mode = state.mode === 'working' || state.mode === 'playing' ? state.mode : 'idle';
		activityMode = state.activity_mode === 'working' || state.activity_mode === 'playing'
			? state.activity_mode : null;
		activityElapsed = Number.isFinite(state.activity_elapsed_seconds)
			? Math.max(0, Math.floor(state.activity_elapsed_seconds)) : 0;
		const serverAnchorTimestamp = Date.parse(state.anchor_at || '');
		const projectedServerNow = serverClockOffsetMs === null
			? serverNowTimestamp
			: Math.max(serverNowTimestamp, Date.now() + serverClockOffsetMs);
		const elapsedAtSnapshot = mode !== 'idle'
			&& Number.isFinite(serverAnchorTimestamp)
			&& Number.isFinite(projectedServerNow)
			? Math.max(0, Math.floor((projectedServerNow - serverAnchorTimestamp) / 1000))
			: 0;
		if (mode === 'working') timeBank += elapsedAtSnapshot;
		if (mode === 'playing') timeBank -= elapsedAtSnapshot;
		if (mode !== 'idle') activityElapsed += elapsedAtSnapshot;
		// A delayed response or refresh can describe an earlier instant than
		// the one already displayed. Keep the locally elapsed part of the same
		// running session; a different mode/version still uses server state.
		if (keepLocalProgress && mode === 'working') timeBank = Math.max(timeBank, localBalance);
		if (keepLocalProgress && mode === 'playing') timeBank = Math.min(timeBank, localBalance);
		if (keepLocalProgress && mode !== 'idle') activityElapsed = Math.max(activityElapsed, localActivityElapsed);
		stateVersion = incomingVersion;
		if (Number.isFinite(serverNowTimestamp)) lastServerNowTimestamp = serverNowTimestamp;
		lastTickTimestamp = mode === 'idle' ? null : Date.now();
		activeAnchorTimestamp = mode === 'idle'
			? null
			: lastTickTimestamp - elapsedAtSnapshot * 1000;
		if (!signedIn) { saveState(); recordHistoryPoint(); }
		updateDisplay();
		if (mode !== 'idle') startInterval();
		if (announce && stateChannel) stateChannel.postMessage(state);
	}

	async function syncFromServer() {
		if (syncInFlight || document.visibilityState === 'hidden') return;
		syncInFlight = true;
		const requestStartedAt = Date.now();
		try {
			const response = await window.TimeBankAuth.api('/api/time-bank');
			if (response.status === 401) { signedIn = false; return; }
			if (!response.ok) throw new Error('sync failed');
			const result = await response.json();
			const receivedAt = Date.now();
			const serverNow = Date.parse(result.time_bank?.server_now || '');
			const roundTripMs = receivedAt - requestStartedAt;
			if (Number.isFinite(serverNow) && roundTripMs >= 0 && roundTripMs <= 2000) {
				// Match the server's clock using a round-trip sample. A device's
				// wall clock can differ by seconds even on the same local network.
				serverClockOffsetMs = serverNow - (requestStartedAt + receivedAt) / 2;
			}
			signedIn = true;
			applyServerState(result.time_bank, false);
		} catch (_) {
			// Keep the cached timer usable during a temporary network interruption.
		} finally {
			syncInFlight = false;
		}
	}

	function startEventStream() {
		if (eventSource || !signedIn || !('EventSource' in window)) return;
		eventSource = new EventSource('/api/time-bank/events');
		eventSource.addEventListener('state', event => {
			try { applyServerState(JSON.parse(event.data)); } catch (_) {}
		});
		// EventSource reconnects automatically after transient network failures.
	}

	async function serverAction(action, actionTimestamp = Date.now()) {
		if (actionInFlight) return false;
		const previous = {
			timeBank,
			mode,
			activityMode,
			activityElapsed,
			lastTickTimestamp,
			activeAnchorTimestamp,
			stateVersion,
			lastServerNowTimestamp,
		};
		const clickTimestamp = actionTimestamp;
		const body = {
			action,
			expected_version: stateVersion,
		};
		if (serverClockOffsetMs !== null) {
			body.client_action_at = new Date(clickTimestamp + serverClockOffsetMs).toISOString();
		}
		pendingActionAnchorTimestamp = clickTimestamp;
		previousActionState = previous;
		actionInFlight = true;
		applyOptimisticServerAction(action, clickTimestamp);
		try {
			const response = await window.TimeBankAuth.api('/api/time-bank', {
				method: 'POST', body: JSON.stringify(body),
			});
			if (!response.ok) throw new Error('update failed');
			const result = await response.json();
			applyServerState(result.time_bank);
			pendingActionAnchorTimestamp = null;
			previousActionState = null;
			actionInFlight = false;
			updateButtonStates();
			return true;
		} catch (_) {
			pendingActionAnchorTimestamp = null;
			actionInFlight = false;
			if (previousActionState) {
				stopInterval();
				timeBank = previousActionState.timeBank;
				mode = previousActionState.mode;
				activityMode = previousActionState.activityMode;
				activityElapsed = previousActionState.activityElapsed;
				lastTickTimestamp = previousActionState.lastTickTimestamp;
				activeAnchorTimestamp = previousActionState.activeAnchorTimestamp;
				stateVersion = previousActionState.stateVersion;
				lastServerNowTimestamp = previousActionState.lastServerNowTimestamp;
				const rollbackElapsed = mode !== 'idle' && lastTickTimestamp !== null
					? Math.max(0, Math.floor((Date.now() - lastTickTimestamp) / 1000)) : 0;
				if (mode === 'working') {
					timeBank += rollbackElapsed;
					activityElapsed += rollbackElapsed;
				} else if (mode === 'playing') {
					timeBank -= rollbackElapsed;
					activityElapsed += rollbackElapsed;
				}
				if (lastTickTimestamp !== null) lastTickTimestamp += rollbackElapsed * 1000;
				if (mode !== 'idle') startInterval();
			}
			previousActionState = null;
			updateDisplay();
			showToast('Could not sync that change. Check your connection and try again.', true);
			syncFromServer();
			return false;
		}
	}

	function applyOptimisticServerAction(action, clickTimestamp) {
		if (mode !== 'idle') tick(clickTimestamp);
		if (action === 'work' || action === 'play') {
			stopInterval();
			prepareActivity(action === 'work' ? 'working' : 'playing');
			mode = action === 'work' ? 'working' : 'playing';
			activeAnchorTimestamp = clickTimestamp;
			lastTickTimestamp = clickTimestamp;
			startInterval();
		} else if (action === 'stop') {
			stopInterval();
			mode = 'idle';
			activeAnchorTimestamp = null;
		} else if (action === 'reset_activity') {
			stopInterval();
			if (activityMode === 'working') timeBank -= activityElapsed;
			if (activityMode === 'playing') timeBank += activityElapsed;
			mode = 'idle';
			activeAnchorTimestamp = null;
			activityMode = null;
			activityElapsed = 0;
		}
		updateDisplay();
	}

    // ─── Audio ───
    function getAudioContext() {
        if (!audioCtx) {
            audioCtx = new(window.AudioContext || window.webkitAudioContext)();
        }
        if (audioCtx.state === 'suspended') {
            audioCtx.resume().catch(() => {});
        }
        return audioCtx;
    }

    function playAlarm() {
        try {
            const ctx = getAudioContext();
            const now = ctx.currentTime;
            const frequencies = [880, 660, 880, 660, 880]; // A5, E5 alternating
            const beepDuration = 0.18;
            const gap = 0.12;
            const totalBeep = beepDuration + gap;

            frequencies.forEach((freq, i) => {
                const osc = ctx.createOscillator();
                const gain = ctx.createGain();
                osc.type = 'sine';
                osc.frequency.setValueAtTime(freq, now + i * totalBeep);
                gain.gain.setValueAtTime(0, now + i * totalBeep);
                gain.gain.linearRampToValueAtTime(0.35, now + i * totalBeep + 0.02);
                gain.gain.exponentialRampToValueAtTime(0.001, now + i * totalBeep + beepDuration);
                osc.connect(gain);
                gain.connect(ctx.destination);
                osc.start(now + i * totalBeep);
                osc.stop(now + i * totalBeep + beepDuration + 0.05);
            });
        } catch (e) {
            // Audio not available — fail silently
        }
    }

    // ─── Notifications ───
    function showBrowserNotification() {
        if (!('Notification' in window)) return;
        if (Notification.permission === 'granted') {
            try {
                new Notification('HabitReserve', {
                    body: 'You have entered Time Debt! ⏰ You are now borrowing future time.',
                    icon: 'data:image/svg+xml,<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><circle cx="50" cy="50" r="45" fill="%23f43f5e"/><text x="50" y="62" text-anchor="middle" font-size="40" fill="%230a0a0a">⏰</text></svg>',
                    tag: 'timebank-alarm',
                    requireInteraction: true,
                });
            } catch (e) {
                // Notification failed
            }
        }
    }

    function requestNotificationPermission() {
        if ('Notification' in window && Notification.permission === 'default') {
            Notification.requestPermission().catch(() => {});
        }
    }

    function showToast(message, isAlert = false) {
        if (toastTimeout) clearTimeout(toastTimeout);
        toast.textContent = message;
        toast.className = 'toast';
        if (isAlert) {
            toast.classList.add('alert-toast');
        }
        void toast.offsetWidth;
        toast.classList.add('visible');
        toastTimeout = setTimeout(() => {
            toast.classList.remove('visible');
            toastTimeout = null;
        }, isAlert ? 4000 : 2200);
    }

    // ─── Display ───
    function formatTime(totalSeconds) {
        const isNegative = totalSeconds < 0;
        const sec = Math.abs(Math.floor(totalSeconds));
        const hours = Math.floor(sec / 3600);
        const minutes = Math.floor((sec % 3600) / 60);
        const seconds = sec % 60;
        const hh = String(hours).padStart(2, '0');
        const mm = String(minutes).padStart(2, '0');
        const ss = String(seconds).padStart(2, '0');
        return `${isNegative ? '-' : ''}${hh}:${mm}:${ss}`;
    }

    // Keep long balances on one line. The normal responsive font size
    // remains the upper limit; only values that need more room shrink.
    function fitTimeDisplay() {
        timeDisplay.style.removeProperty('font-size');

        const availableWidth = timeDisplay.clientWidth;
        const naturalWidth = timeDisplay.scrollWidth;
        const maximumFontSize = parseFloat(getComputedStyle(timeDisplay).fontSize);

        if (availableWidth > 0 && naturalWidth > availableWidth) {
            const fittedFontSize = Math.max(
                24,
                Math.floor(maximumFontSize * (availableWidth / naturalWidth) * 100) / 100
            );
            timeDisplay.style.fontSize = `${fittedFontSize}px`;
        }
    }

    function updateDisplay() {
        timeDisplay.textContent = formatTime(timeBank);
        fitTimeDisplay();
        activityTimeDisplay.textContent = formatTime(activityElapsed);
        activityTimer.classList.remove('working', 'playing');

        if (activityMode === 'working') {
            activityTimerLabel.textContent = 'Working Time';
            activityTimer.classList.add('working');
        } else if (activityMode === 'playing') {
            activityTimerLabel.textContent = 'Playing Time';
            activityTimer.classList.add('playing');
        } else {
            activityTimerLabel.textContent = 'Activity Time';
        }
        activityTimeDisplay.setAttribute('aria-label', `${activityTimerLabel.textContent}: ${formatTime(activityElapsed)}`);
        btnResetActivity.disabled = !activityMode || activityElapsed <= 0;
        btnResetActivity.setAttribute('aria-label', activityMode
            ? `Undo ${activityTimerLabel.textContent.toLowerCase()} and reset its time`
            : 'No activity time to reset');
        
        // Toggle Debt styling
        if (timeBank < 0) {
            timeDisplay.classList.add('negative');
            timerCard.classList.add('in-debt');
        } else {
            timeDisplay.classList.remove('negative');
            timerCard.classList.remove('in-debt');
        }

        updateModeUI();
        updateButtonStates();
        updatePageTitle();
    }

    function updateModeUI() {
        modeDot.classList.remove('idle', 'working', 'playing');
        modeIndicator.classList.remove('working', 'playing');
        modeLabel.textContent = 'READY';
        modeDot.classList.add('idle');

        if (mode === 'working') {
            modeDot.classList.remove('idle');
            modeDot.classList.add('working');
            modeIndicator.classList.add('working');
            modeLabel.textContent = 'WORKING';
        } else if (mode === 'playing') {
            modeDot.classList.remove('idle');
            modeDot.classList.add('playing');
            modeIndicator.classList.add('playing');
            modeLabel.textContent = 'PLAYING';
        }
    }

    function updateButtonStates() {
        if (mode === 'working') {
            btnWork.textContent = 'Working…';
            btnWork.classList.add('primary');
            btnPlay.textContent = 'Start Playing';
            btnPlay.classList.remove('primary');
            btnPlay.disabled = false;
            btnStop.disabled = false;
        } else if (mode === 'playing') {
            btnPlay.textContent = 'Playing…';
            btnPlay.classList.add('primary');
            btnWork.textContent = 'Start Working';
            btnWork.classList.remove('primary');
            btnWork.disabled = false;
            btnStop.disabled = false;
        } else {
            // idle
            btnWork.textContent = 'Start Working';
            btnWork.classList.remove('primary');
            btnPlay.textContent = 'Start Playing';
            btnPlay.classList.remove('primary');
            btnPlay.disabled = false; // Always enabled to allow playing into debt
            btnStop.disabled = true;
            btnWork.disabled = false;
        }
        if (actionInFlight) {
            btnWork.disabled = true;
            btnPlay.disabled = true;
            btnStop.disabled = true;
            btnResetActivity.disabled = true;
        } else {
            btnResetActivity.disabled = !activityMode || activityElapsed <= 0;
        }
    }

    function updatePageTitle() {
        const timeStr = formatTime(timeBank);
        if (mode === 'working') {
            document.title = `↑ ${timeStr} · Working · HabitReserve`;
        } else if (mode === 'playing') {
            document.title = `↓ ${timeStr} · Playing · HabitReserve`;
        } else {
            document.title = `${timeStr} · HabitReserve`;
        }
    }

    // ─── Timer Logic ───
    function startInterval() {
        stopInterval();
        if (lastTickTimestamp === null) lastTickTimestamp = Date.now();
        if (activeAnchorTimestamp === null) activeAnchorTimestamp = lastTickTimestamp;
        timerInterval = setInterval(tick, 1000);
        tick();
    }

    function stopInterval() {
        if (timerInterval) {
            clearInterval(timerInterval);
            timerInterval = null;
        }
    }

    function tick(now = Date.now()) {
        if (lastTickTimestamp === null || mode === 'idle') return;
        const elapsed = Math.max(0, Math.floor((now - lastTickTimestamp) / 1000));
        if (!elapsed) return;
        if (mode === 'working') {
            const clearedDebt = timeBank < 0 && timeBank + elapsed >= 0;
            timeBank += elapsed;
            activityElapsed += elapsed;
            if (clearedDebt) {
                showToast('🎉 Time Debt cleared! You are earning free time again.');
            }
        } else if (mode === 'playing') {
            const crossedZero = timeBank > 0 && timeBank - elapsed <= 0;
            timeBank -= elapsed;
            activityElapsed += elapsed;
            if (crossedZero) {
                handleZeroCrossing();
            }
        }
		lastTickTimestamp += elapsed * 1000;
		if (!signedIn) saveState();
        updateDisplay();
    }

    function handleZeroCrossing() {
        // Flash warning effects without stopping timer
        timerCard.classList.add('alarm-flash');
        timeDisplay.classList.add('warning-pulse');
        setTimeout(() => {
            timerCard.classList.remove('alarm-flash');
            timeDisplay.classList.remove('warning-pulse');
        }, 2000);

        // Alert user they are borrowing time
        playAlarm();
        showBrowserNotification();
        showToast('⏰ Balance at zero! Continuing will borrow future time (Time Debt).', true);
    }

    // ─── Actions ───
    function prepareActivity(nextMode) {
        if (activityMode !== nextMode) {
            activityMode = nextMode;
            activityElapsed = 0;
        }
    }

	function queueDuringInitialSync(action) {
		if (!initialSyncPending) return false;
		const clickedAt = Date.now();
		queuedInitialActions.push({ action, clickedAt });
		applyOptimisticServerAction(action, clickedAt);
		return true;
	}

    function recordHistoryPoint(timestamp = Date.now()) {
        try {
            const raw = localStorage.getItem(HISTORY_KEY);
            const parsed = raw ? JSON.parse(raw) : [];
            const history = Array.isArray(parsed) ? parsed.filter(point =>
                point && Number.isFinite(point.t) && Number.isFinite(point.b) &&
                (point.m === 'idle' || point.m === 'working' || point.m === 'playing')
            ) : [];
            const point = { t: Math.floor(timestamp), b: Math.floor(timeBank), m: mode };
            const last = history[history.length - 1];

            if (last && last.b === point.b && last.m === point.m) return;
            if (last && last.t === point.t) {
                history[history.length - 1] = point;
            } else {
                history.push(point);
            }
            localStorage.setItem(HISTORY_KEY, JSON.stringify(history.slice(-HISTORY_LIMIT)));
        } catch (e) {
            // History is optional; the timer keeps working if storage is unavailable
        }
    }

    async function startWorking() {
        requestNotificationPermission();
		if (queueDuringInitialSync(mode === 'working' ? 'stop' : 'work')) return;
		if (signedIn) {
			await serverAction(mode === 'working' ? 'stop' : 'work');
			return;
		}
        if (mode === 'working') {
            tick();
            stopInterval();
            mode = 'idle';
            saveState();
		if (!signedIn) recordHistoryPoint();
            updateDisplay();
            return;
        }
        if (mode !== 'idle') tick();
        stopInterval();
        prepareActivity('working');
        mode = 'working';
        activeAnchorTimestamp = Date.now();
        lastTickTimestamp = Date.now();
        saveState();
        recordHistoryPoint();
        updateDisplay();
        startInterval();
    }

    async function startPlaying() {
        requestNotificationPermission();
		if (queueDuringInitialSync(mode === 'playing' ? 'stop' : 'play')) return;
		if (signedIn) {
			await serverAction(mode === 'playing' ? 'stop' : 'play');
			return;
		}
        if (mode === 'playing') {
            tick();
            stopInterval();
            mode = 'idle';
            saveState();
            recordHistoryPoint();
            updateDisplay();
            return;
        }
        if (timeBank <= 0 && mode === 'idle') {
            showToast('⚠️ Playing below zero will borrow against your future work.', true);
        }
        if (mode !== 'idle') tick();
        stopInterval();
        prepareActivity('playing');
        mode = 'playing';
        activeAnchorTimestamp = Date.now();
        lastTickTimestamp = Date.now();
        saveState();
        recordHistoryPoint();
        updateDisplay();
        startInterval();
    }

	async function stopTimer() {
		if (queueDuringInitialSync('stop')) return;
		if (signedIn) {
			await serverAction('stop');
			return;
		}
        tick();
        stopInterval();
        mode = 'idle';
        activeAnchorTimestamp = null;
        saveState();
        recordHistoryPoint();
        updateDisplay();
    }

    async function resetActivity() {
        if (!activityMode || activityElapsed <= 0) return;
		if (queueDuringInitialSync('reset_activity')) return;
		if (signedIn) {
			await serverAction('reset_activity');
			return;
		}

        tick();
        stopInterval();
        const resetMode = activityMode;
        const resetSeconds = activityElapsed;

        // Reverse the balance effect so it is as if this displayed
        // activity never happened.
        if (resetMode === 'working') {
            timeBank -= resetSeconds;
        } else {
            timeBank += resetSeconds;
        }

        mode = 'idle';
        activeAnchorTimestamp = null;
        activityMode = null;
        activityElapsed = 0;
        saveState();
        recordHistoryPoint();
        updateDisplay();

        const activityName = resetMode === 'working' ? 'Working' : 'Playing';
        showToast(`↶ ${activityName} time reset. ${formatTime(resetSeconds)} reversed.`);
    }

    // ─── Event Listeners ───
    btnWork.addEventListener('click', startWorking);
    btnPlay.addEventListener('click', startPlaying);
    btnStop.addEventListener('click', stopTimer);
    btnResetActivity.addEventListener('click', resetActivity);

    document.addEventListener('click', function firstInteraction() {
        requestNotificationPermission();
    }, { once: true });

    document.addEventListener('visibilitychange', () => {
		if (document.visibilityState === 'visible') syncFromServer();
        if (document.visibilityState === 'visible') tick();
    });

    window.addEventListener('beforeunload', () => {
		tick();
		if (!signedIn) { saveState(); recordHistoryPoint(); }
        if (timerInterval) clearInterval(timerInterval);
		if (syncInterval) clearInterval(syncInterval);
		if (eventSource) eventSource.close();
		if (stateChannel) stateChannel.close();
    });

    window.addEventListener('storage', (event) => {
        if (event.key === STORAGE_KEY && event.newValue) {
            try {
                const saved = JSON.parse(event.newValue);
                if (saved && typeof saved.timeBank === 'number') {
                    const savedMode = saved.mode === 'working' || saved.mode === 'playing'
                        ? saved.mode
                        : 'idle';

                    // Keep every open timer tab in the same state. In
                    // particular, a tab that is still ticking must not
                    // overwrite a Stop action made in another tab.
                    stopInterval();
                    timeBank = Math.floor(saved.timeBank);
                    mode = savedMode;
                    activityMode = saved.activityMode === 'working' || saved.activityMode === 'playing'
                        ? saved.activityMode
                        : null;
                    activityElapsed = typeof saved.activityElapsed === 'number'
                        ? Math.max(0, Math.floor(saved.activityElapsed))
                        : 0;
                    lastTickTimestamp = mode === 'idle' ? null : Date.now();
                    updateDisplay();
                    if (mode !== 'idle') startInterval();
                }
            } catch (e) {
                // ignore
            }
        }
    });

	if (stateChannel) stateChannel.addEventListener('message', event => {
		if (signedIn) applyServerState(event.data, false);
	});

    window.addEventListener('resize', fitTimeDisplay);
    if (document.fonts && document.fonts.ready) {
        document.fonts.ready.then(fitTimeDisplay);
    }

    // Keyboard shortcuts
    document.addEventListener('keydown', (e) => {
        if (e.target.tagName === 'INPUT' || e.target.tagName === 'TEXTAREA' || e.target.isContentEditable) {
            return;
        }
        switch (e.key.toLowerCase()) {
            case 'w':
                if (!e.ctrlKey && !e.metaKey && !e.altKey) {
                    e.preventDefault();
                    startWorking();
                }
                break;
            case 'p':
                if (!e.ctrlKey && !e.metaKey && !e.altKey) {
                    e.preventDefault();
                    startPlaying();
                }
                break;
            case 's':
                if (!e.ctrlKey && !e.metaKey && !e.altKey) {
                    e.preventDefault();
                    stopTimer();
                }
                break;
            case ' ':
                if (!e.ctrlKey && !e.metaKey && !e.altKey) {
                    e.preventDefault();
                    if (mode === 'idle') {
                        startPlaying();
                    } else {
                        stopTimer();
                    }
                }
                break;
        }
    });

    // ─── Initialize ───
    async function init() {
        loadAndReconcileState();
        recordHistoryPoint();
        updateDisplay();
        if (mode !== 'idle') startInterval();
		await syncFromServer();
		initialSyncPending = false;
		const actions = queuedInitialActions;
		queuedInitialActions = [];
		if (signedIn) {
			for (const { action, clickedAt } of actions) {
				if (!await serverAction(action, clickedAt)) break;
			}
		} else if (actions.length) {
			tick();
			saveState();
		}
		startEventStream();
		// A low-frequency fallback heals state if a proxy blocks event streams.
		syncInterval = setInterval(syncFromServer, 300000);
    }

    init();

    console.log('%c🕐 HabitReserve Ready %c· %cWork to earn, play to spend %c· %c[W]ork [P]lay [S]top [Space]Toggle',
        'color: #a0c3ec; font-weight: 400;',
        'color: #7d8187;',
        'color: #dadbdf;',
        'color: #7d8187;',
        'color: #7d8187; font-family: monospace; font-size: 11px;');
})();
