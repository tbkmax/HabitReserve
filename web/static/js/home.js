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
    const GUEST_V2_KEY = 'timeBankGuestData_v2';
    const HISTORY_KEY = 'timeBankGuestHistory_v1';
    const HISTORY_LIMIT = 2000;
    let timeBank = 0; // total banked seconds (can be negative)
    let mode = 'idle'; // 'idle' | 'working' | 'playing'
    let displayedMode = null;
    let activityMode = null; // last activity whose elapsed time is displayed
    let activityElapsed = 0; // elapsed seconds for the displayed activity
    let timerInterval = null;
    let lastTickTimestamp = null;
    let activeAnchorTimestamp = null;
    let actionInFlight = false;
    let stateVersion = 0;
    let lastServerNowTimestamp = 0;
    let serverClockSampleMs = null;
    let serverClockSampleMono = null;
    let v2Snapshot = null;
    let v2BoundaryMono = null;
    let v2CommittedState = null;
    let v2CommittedBoundaryMono = null;
    let v2ActionQueue = [];
    let v2WorkerRunning = false;
    let deferredV2State = null;
    let guestSnapshot = null;
    let guestBoundaryMono = null;
    let audioCtx = null;
    let toastTimeout = null;
	let signedIn = false;
	let authResolved = false;
	let connectionState = 'connecting';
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
		applyV2ServerState(state, announce);
	}
	function readGuestSnapshot() {
		try {
			const value = JSON.parse(localStorage.getItem(GUEST_V2_KEY) || 'null');
			if (!value || !Number.isFinite(value.balance_ms_at_boundary) ||
				!Number.isFinite(value.activity_ms_at_boundary) || value.activity_ms_at_boundary < 0 ||
				!Number.isFinite(value.boundary_at) || !Number.isFinite(value.revision) || value.revision < 0 ||
				!['idle', 'working', 'playing'].includes(value.mode) ||
				(value.activity_mode && !['working', 'playing'].includes(value.activity_mode))) return null;
			return value;
		} catch (_) { return null; }
	}

	function isGuestSnapshotNewer(incoming, current) {
		if (!current) return true;
		if (incoming.revision !== current.revision) return incoming.revision > current.revision;
		// Equal revisions can result from simultaneous tabs. The value currently
		// in storage wins, so both tabs converge after the storage event.
		return incoming.writer_id !== current.writer_id;
	}

	function guestProjectedMilliseconds(at = monotonicNow()) {
		const elapsed = guestSnapshot.mode === 'idle' ? 0 : Math.max(0, Math.floor(at - guestBoundaryMono));
		return {
			balance: guestSnapshot.balance_ms_at_boundary +
				(guestSnapshot.mode === 'working' ? elapsed : guestSnapshot.mode === 'playing' ? -elapsed : 0),
			activity: guestSnapshot.activity_ms_at_boundary + elapsed,
		};
	}

	function renderGuest(at = monotonicNow()) {
		if (!guestSnapshot) return;
		const projected = guestProjectedMilliseconds(at);
		timeBank = Math.trunc(projected.balance / 1000);
		activityElapsed = Math.floor(projected.activity / 1000);
		mode = guestSnapshot.mode;
		activityMode = guestSnapshot.activity_mode || null;
		updateDisplay();
	}

	function applyGuestSnapshot(snapshot) {
		stopInterval();
		guestSnapshot = snapshot;
		guestBoundaryMono = monotonicNow() - Math.max(0, Date.now() - snapshot.boundary_at);
		renderGuest();
		if (snapshot.mode !== 'idle') startInterval();
	}

	function initializeGuestSnapshot() {
		const saved = readGuestSnapshot();
		if (saved) { applyGuestSnapshot(saved); return; }
		loadAndReconcileState();
		const snapshot = {
			balance_ms_at_boundary: timeBank * 1000,
			activity_ms_at_boundary: activityElapsed * 1000,
			mode, activity_mode: activityMode,
			boundary_at: Date.now(), revision: 1, writer_id: newActionID(),
		};
		try { localStorage.setItem(GUEST_V2_KEY, JSON.stringify(snapshot)); } catch (_) {}
		applyGuestSnapshot(snapshot);
	}

	function guestAction(action, clickedAt = Date.now(), clickedMono = monotonicNow()) {
		const latest = readGuestSnapshot();
		if (latest && isGuestSnapshotNewer(latest, guestSnapshot)) applyGuestSnapshot(latest);
		const projected = guestProjectedMilliseconds(clickedMono);
		let nextMode = 'idle';
		let nextActivityMode = guestSnapshot.activity_mode || null;
		if (action === 'work' || action === 'play') {
			nextMode = action === 'work' ? 'working' : 'playing';
			if (nextActivityMode !== nextMode) {
				nextActivityMode = nextMode;
				projected.activity = 0;
			}
		} else if (action === 'reset_activity') {
			if (nextActivityMode === 'working') projected.balance -= projected.activity;
			if (nextActivityMode === 'playing') projected.balance += projected.activity;
			nextActivityMode = null;
			projected.activity = 0;
		}
		stopInterval();
		guestSnapshot = {
			balance_ms_at_boundary: projected.balance,
			activity_ms_at_boundary: projected.activity,
			mode: nextMode, activity_mode: nextActivityMode,
			boundary_at: clickedAt,
			revision: guestSnapshot.revision + 1, writer_id: newActionID(),
		};
		guestBoundaryMono = clickedMono;
		try { localStorage.setItem(GUEST_V2_KEY, JSON.stringify(guestSnapshot)); } catch (_) {}
		renderGuest();
		if (nextMode !== 'idle') startInterval();
		recordHistoryPoint(clickedAt);
	}

	function monotonicNow() {
		return window.performance && typeof window.performance.now === 'function'
			? window.performance.now() : Date.now();
	}

	function v2ProjectedMilliseconds(at = monotonicNow()) {
		const elapsed = v2Snapshot && v2Snapshot.mode !== 'idle'
			? Math.max(0, Math.floor(at - v2BoundaryMono)) : 0;
		return {
			balance: v2Snapshot.balance_ms_at_boundary +
				(v2Snapshot.mode === 'working' ? elapsed : v2Snapshot.mode === 'playing' ? -elapsed : 0),
			activity: v2Snapshot.activity_ms_at_boundary + elapsed,
		};
	}

	function renderV2(at = monotonicNow()) {
		if (!v2Snapshot) return;
		const projected = v2ProjectedMilliseconds(at);
		timeBank = Math.trunc(projected.balance / 1000);
		activityElapsed = Math.floor(projected.activity / 1000);
		mode = v2Snapshot.mode;
		activityMode = v2Snapshot.activity_mode || null;
		updateDisplay();
	}

	function applyV2ServerState(state, announce = true, options = {}) {
		if (!state || !Number.isFinite(state.balance_ms_at_boundary)) return;
		if (actionInFlight && !options.force) {
			if (!deferredV2State || state.version > deferredV2State.version ||
				(state.version === deferredV2State.version && state.sampled_at > deferredV2State.sampled_at)) {
				deferredV2State = state;
			}
			return;
		}
		if (state.version < stateVersion) return;
		const incomingSample = Date.parse(state.sampled_at || '');
		if (!options.force && state.version === stateVersion &&
			Number.isFinite(incomingSample) && incomingSample <= lastServerNowTimestamp) return;
		const serverBoundary = Date.parse(state.boundary_at || '');
		const sameBoundary = v2Snapshot && v2Snapshot.version === state.version &&
			v2Snapshot.boundary_at === state.boundary_at && v2Snapshot.mode === state.mode;
		let boundaryMono = monotonicNow();
		if (options.localClickMono !== undefined) {
			boundaryMono = options.localClickMono;
		} else if (sameBoundary) {
			boundaryMono = v2BoundaryMono;
		} else if (Number.isFinite(serverBoundary) && serverClockSampleMs !== null) {
			const estimatedServerNow = serverClockSampleMs + monotonicNow() - serverClockSampleMono;
			boundaryMono -= Math.max(0, estimatedServerNow - serverBoundary);
		} else if (Number.isFinite(serverBoundary) && Number.isFinite(incomingSample)) {
			boundaryMono -= Math.max(0, incomingSample - serverBoundary);
		}
		stopInterval();
		v2Snapshot = state;
		v2BoundaryMono = boundaryMono;
		v2CommittedState = state;
		v2CommittedBoundaryMono = boundaryMono;
		stateVersion = state.version;
		if (Number.isFinite(incomingSample)) lastServerNowTimestamp = incomingSample;
		renderV2();
		if (state.mode !== 'idle') startInterval();
		if (announce && stateChannel) stateChannel.postMessage(state);
	}

	function previewV2Action(action, clickedAt, clickedMono) {
		const projected = v2ProjectedMilliseconds(clickedMono);
		let nextMode = 'idle';
		let nextActivityMode = v2Snapshot.activity_mode || null;
		if (action === 'work' || action === 'play') {
			nextMode = action === 'work' ? 'working' : 'playing';
			if (nextActivityMode !== nextMode) {
				nextActivityMode = nextMode;
				projected.activity = 0;
			}
		} else if (action === 'reset_activity') {
			if (nextActivityMode === 'working') projected.balance -= projected.activity;
			if (nextActivityMode === 'playing') projected.balance += projected.activity;
			nextActivityMode = null;
			projected.activity = 0;
		}
		stopInterval();
		v2Snapshot = {
			...v2Snapshot,
			balance_ms_at_boundary: projected.balance,
			activity_ms_at_boundary: projected.activity,
			mode: nextMode,
			activity_mode: nextActivityMode,
			boundary_at: new Date(clickedAt).toISOString(),
		};
		v2BoundaryMono = clickedMono;
		renderV2();
		if (nextMode !== 'idle') startInterval();
	}

	function newActionID() {
		if (window.crypto && typeof window.crypto.randomUUID === 'function') return window.crypto.randomUUID();
		return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, character => {
			const random = Math.floor(Math.random() * 16);
			return (character === 'x' ? random : (random & 3) | 8).toString(16);
		});
	}

	async function serverActionV2(action, clickedAt = Date.now(), clickedMono = monotonicNow()) {
		const entry = { action, clickedAt, clickedMono, id: newActionID() };
		v2ActionQueue.push(entry);
		actionInFlight = true;
		previewV2Action(action, entry.clickedAt, entry.clickedMono);
		if (v2WorkerRunning) return true;
		v2WorkerRunning = true;
		try {
			while (v2ActionQueue.length) {
				const current = v2ActionQueue[0];
				const body = {
					action: current.action,
					action_id: current.id,
					expected_version: stateVersion,
				};
				if (serverClockSampleMs !== null) {
					body.client_action_at = new Date(serverClockSampleMs + current.clickedMono - serverClockSampleMono).toISOString();
				}
				const requestOptions = { method: 'POST', body: JSON.stringify(body) };
				let response;
				try {
					response = await window.TimeBankAuth.api('/api/time-bank/v2', requestOptions);
				} catch (_) {
					response = await window.TimeBankAuth.api('/api/time-bank/v2', requestOptions);
				}
				if (!response.ok && response.status >= 500) {
					response = await window.TimeBankAuth.api('/api/time-bank/v2', requestOptions);
				}
				if (!response.ok) throw new Error(response.status === 409
					? 'This timer changed on another device. Loading its latest state.'
					: 'Could not sync that change. Check your connection and try again.');
				const result = await response.json();
				if (!Number.isFinite(result.time_bank?.balance_ms_at_boundary)) throw new Error('invalid v2 timer acknowledgement');
				if (result.action_id !== current.id) throw new Error('action acknowledgement mismatch');
				v2ActionQueue.shift();
				if (!v2ActionQueue.length) actionInFlight = false;
				applyV2ServerState(result.time_bank, true, {
					force: true,
					...((current.action === 'work' || current.action === 'play') && !result.clamped)
						? { localClickMono: current.clickedMono } : {},
				});
				for (const queued of v2ActionQueue) {
					previewV2Action(queued.action, queued.clickedAt, queued.clickedMono);
				}
				if (!v2ActionQueue.length && deferredV2State) {
					const deferred = deferredV2State;
					deferredV2State = null;
					applyV2ServerState(deferred);
				}
			}
			return true;
		} catch (error) {
			v2ActionQueue = [];
			actionInFlight = false;
			deferredV2State = null;
			if (v2CommittedState) applyV2ServerState(v2CommittedState, false, {
				force: true, localClickMono: v2CommittedBoundaryMono,
			});
			showToast(error.message || 'Could not sync that change. Check your connection and try again.', true);
			await syncFromServer();
			return false;
		} finally {
			v2WorkerRunning = false;
			updateButtonStates();
		}
	}

	async function syncFromServer() {
		if (syncInFlight || document.visibilityState === 'hidden') return;
		syncInFlight = true;
		const requestStartedMono = monotonicNow();
		try {
			const response = await window.TimeBankAuth.api('/api/time-bank/v2');
			if (response.status === 401) {
				if (!authResolved || signedIn) initializeGuestSnapshot();
				signedIn = false;
				authResolved = true;
				connectionState = 'guest';
				updateDisplay();
				return;
			}
			if (!response.ok) throw new Error('sync failed');
			const result = await response.json();
			if (!Number.isFinite(result.time_bank?.balance_ms_at_boundary)) throw new Error('invalid v2 timer state');
			const receivedMono = monotonicNow();
			const serverNow = Date.parse(result.time_bank?.sampled_at || result.time_bank?.server_now || '');
			const roundTripMs = receivedMono - requestStartedMono;
			if (Number.isFinite(serverNow) && roundTripMs >= 0 && roundTripMs <= 2000) {
				// Match the server's clock using a round-trip sample. A device's
				// wall clock can differ by seconds even on the same local network.
				serverClockSampleMs = serverNow;
				serverClockSampleMono = (requestStartedMono + receivedMono) / 2;
			}
			signedIn = true;
			authResolved = true;
			connectionState = 'connected';
			applyServerState(result.time_bank, false);
			if (!initialSyncPending) startEventStream();
		} catch (_) {
			connectionState = 'reconnecting';
			updateModeUI();
		} finally {
			syncInFlight = false;
		}
	}

	function startEventStream() {
		if (eventSource || !signedIn || !('EventSource' in window)) return;
		eventSource = new EventSource('/api/time-bank/v2/events');
		eventSource.addEventListener('state', event => {
			try { applyServerState(JSON.parse(event.data)); } catch (_) {}
		});
		// EventSource reconnects automatically after transient network failures.
	}

	async function serverAction(action, actionTimestamp = Date.now(), actionMono = monotonicNow()) {
		if (!v2Snapshot) return false;
		return serverActionV2(action, actionTimestamp, actionMono);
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
        toast.classList.add('visible');
        window.Alpine?.store('feedback')?.showNotification?.(toast);
        toastTimeout = setTimeout(() => {
            window.Alpine?.store('feedback')?.closeDialog?.(toast);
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
        const alpineTimer = window.Alpine?.$data?.(timerCard);
        if (typeof alpineTimer?.renderTimer === 'function') {
            let announce = false;
            if (authResolved) {
                const confirmedMode = signedIn ? v2CommittedState?.mode : mode;
                if (confirmedMode != null) {
                    announce = displayedMode !== null && displayedMode !== confirmedMode && mode === confirmedMode;
                    displayedMode = confirmedMode;
                }
            }
            const activityLabel = activityMode === 'working' ? 'Working Time' :
                activityMode === 'playing' ? 'Playing Time' : 'Activity Time';
            let modeText = mode === 'working' ? 'WORKING' : mode === 'playing' ? 'PLAYING' : 'READY';
            if (!authResolved) modeText = connectionState === 'reconnecting' ? 'RECONNECTING' : 'CONNECTING';
            else if (actionInFlight) modeText += ' · SAVING';
            else if (connectionState === 'reconnecting') modeText += ' · RECONNECTING';
            alpineTimer.renderTimer({
                balance: formatTime(timeBank),
                activityTime: formatTime(activityElapsed),
                activityLabel,
                activityMode: activityMode || 'idle',
                mode,
                modeText,
                inDebt: timeBank < 0,
                resetDisabled: !activityMode || activityElapsed <= 0 || (actionInFlight && !v2Snapshot),
                controlsDisabled: actionInFlight && !v2Snapshot,
                announce,
            });
            window.Alpine.nextTick(fitTimeDisplay);
            updatePageTitle();
            return;
        }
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
        // Optimistic previews remain immediate, but motion acknowledges only
        // committed state. Initial account hydration establishes the baseline.
        if (authResolved) {
            const confirmedMode = signedIn ? v2CommittedState?.mode : mode;
            if (confirmedMode != null) {
                if (displayedMode !== null && displayedMode !== confirmedMode && mode === confirmedMode) {
                    window.Alpine?.store('feedback')?.modeChange(modeIndicator);
                }
                displayedMode = confirmedMode;
            }
        }
        updateButtonStates();
        updatePageTitle();
    }

    function updateModeUI() {
        if (typeof window.Alpine?.$data?.(timerCard)?.renderTimer === 'function') {
            updateDisplay();
            return;
        }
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
		if (!authResolved) modeLabel.textContent = connectionState === 'reconnecting' ? 'RECONNECTING' : 'CONNECTING';
		else if (actionInFlight) modeLabel.textContent += ' · SAVING';
		else if (connectionState === 'reconnecting') modeLabel.textContent += ' · RECONNECTING';
    }

    function updateButtonStates() {
        if (typeof window.Alpine?.$data?.(timerCard)?.renderTimer === 'function') {
            updateDisplay();
            return;
        }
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
        if (actionInFlight && !v2Snapshot) {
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
		if (signedIn && v2Snapshot) {
			renderV2();
			return;
		}
		if (!signedIn && guestSnapshot) {
			renderGuest();
			return;
		}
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
        // Keep the balance readable; the debt color and message carry the alert.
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
		queuedInitialActions.push({ action, clickedAt, clickedMono: monotonicNow() });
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
		if (guestSnapshot) { guestAction(mode === 'working' ? 'stop' : 'work'); return; }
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
		if (guestSnapshot) { guestAction(mode === 'playing' ? 'stop' : 'play'); return; }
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
		if (guestSnapshot) { guestAction('stop'); return; }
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
		if (guestSnapshot) { guestAction('reset_activity'); return; }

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
		if (!signedIn && !guestSnapshot) { saveState(); recordHistoryPoint(); }
        if (timerInterval) clearInterval(timerInterval);
		if (syncInterval) clearInterval(syncInterval);
		if (eventSource) eventSource.close();
		if (stateChannel) stateChannel.close();
    });

    window.addEventListener('storage', (event) => {
		if (event.key === GUEST_V2_KEY && event.newValue && !signedIn) {
			const latest = readGuestSnapshot();
			if (latest && isGuestSnapshotNewer(latest, guestSnapshot)) applyGuestSnapshot(latest);
			return;
		}
        if (event.key === STORAGE_KEY && event.newValue) {
			if (guestSnapshot) return;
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
        updateDisplay();
		await syncFromServer();
		if (!authResolved) {
			setTimeout(init, 2000);
			return;
		}
		initialSyncPending = false;
		const actions = queuedInitialActions;
		queuedInitialActions = [];
		if (signedIn) {
			for (const { action, clickedAt, clickedMono } of actions) {
				if (!await serverAction(action, clickedAt, clickedMono)) break;
			}
		} else {
			for (const { action, clickedAt, clickedMono } of actions) {
				if (guestSnapshot) guestAction(action, clickedAt, clickedMono);
				else applyOptimisticServerAction(action, clickedAt);
			}
			if (actions.length && !guestSnapshot) { tick(); saveState(); recordHistoryPoint(); }
		}
		if (!signedIn && mode !== 'idle') startInterval();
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
