(function () {
    const search = document.getElementById('friendSearch');
    const grid = document.getElementById('friendsGrid');
    const status = document.getElementById('friendsStatus');
    let people = [];
	let canSendMessages = false;
    let timer = null;
    let eventSource = null;
	let dmEvents = null;
	let activeDM = null;
	let typingSentAt = 0;
	let typingTimer = null;
	let typingIdleTimer = null;
	let typingActive = false;
	let currentUserID = null;
	let currentMessages = [];
	const typingHeartbeatMs = 5000;
	const typingIdleMs = 1600;
	const dmBackdrop = document.getElementById('dmBackdrop');
	const dmMessages = document.getElementById('dmMessages');
	const dmTitle = document.getElementById('dmTitle');
	const dmAccount = document.getElementById('dmAccount');
	const dmInput = document.getElementById('dmInput');
	const dmForm = document.getElementById('dmForm');
	const dmError = document.getElementById('dmError');
	const dmTyping = document.getElementById('dmTyping');
	const dmTypingName = document.getElementById('dmTypingName');
	const dmPanel = dmBackdrop.querySelector('.dm-panel');
	const dmClose = document.getElementById('dmClose');
	let focusBeforeDM = null;
	let dmReturnUserID = null;

    function formatTime(value) {
        const negative = value < 0;
        const seconds = Math.abs(Math.floor(value));
        return `${negative ? '-' : ''}${String(Math.floor(seconds / 3600)).padStart(2, '0')}:${String(Math.floor((seconds % 3600) / 60)).padStart(2, '0')}:${String(seconds % 60).padStart(2, '0')}`;
    }

    function currentBalance(person) {
        const elapsed = (person.mode === 'working' || person.mode === 'playing')
            ? Math.max(0, Math.floor((Date.now() - Date.parse(person.anchor_at)) / 1000)) : 0;
        return person.balance_seconds + (person.mode === 'working' ? elapsed : person.mode === 'playing' ? -elapsed : 0);
    }

	function actionMarkup(person) {
		const canMessage = canSendMessages && (person.visibility === 'public' || (person.visibility === 'friends_only' && person.relationship === 'friend'));
		const unread = window.TimeBankNotifications?.unreadCount(person.user_id) || 0;
		const unreadLabel = unread ? `, ${unread} unread message${unread === 1 ? '' : 's'}` : '';
		const mark = unread ? `<span class="dm-notification-mark" aria-hidden="true">${unread > 9 ? '9+' : unread}</span>` : '';
		const message = canMessage
			? `<button class="button friend-message" data-action="message" aria-label="Message ${escapeHTML(person.display_name)}${unreadLabel}">Message${mark}</button>`
			: !canSendMessages
				? `<button class="button friend-message" data-action="message" aria-label="View messages with ${escapeHTML(person.display_name)}${unreadLabel}">View messages${mark}</button>`
				: '';
		if (person.relationship === 'friend') return `${message}<button class="button" disabled aria-label="Already friends with ${escapeHTML(person.display_name)}">✓ Friends</button><button class="button friend-remove" data-action="delete">Remove</button>`;
		if (person.relationship === 'incoming') return `${message}<button class="button primary" data-action="accept">Accept request</button><button class="button friend-remove" data-action="delete">Decline</button>`;
		if (person.relationship === 'outgoing') return `${message}<button class="button" disabled>Request sent</button><button class="button friend-remove" data-action="delete">Cancel</button>`;
		if (!person.allow_friend_requests) return `${message}<button class="button" disabled title="This user is not accepting requests">Requests off</button>`;
		return `${message}<button class="button" data-action="add" title="Send friend request">＋ Add friend</button>`;
    }

	function presenceMarkup(person) {
		if (person.relationship !== 'friend') return '';
		if (person.online) return '<span class="friend-presence online">Online</span>';
		const days = Number(person.last_seen_days) || 0;
		const detail = days > 7 ? '7+ days ago' : days === 0 ? 'today' : `${days} day${days === 1 ? '' : 's'} ago`;
		return `<span class="friend-presence offline">Offline · ${detail}</span>`;
	}

    function render() {
        if (!people.length) {
            grid.innerHTML = `<div class="empty-friends">${search.value.trim() ? 'No usernames match this search.' : 'No friends or requests yet. Search for a username to get started.'}</div>`;
            return;
        }
        grid.innerHTML = people.map(person => `
            <article class="friend-card" data-user-id="${person.user_id}" style="--friend-accent:${person.accent_color}">
                <div class="friend-avatar" aria-hidden="true">${escapeHTML(person.display_name.trim().charAt(0) || '?')}</div>
                <div class="friend-main">
					<div class="friend-name-row"><div><div class="friend-identity"><h2 class="friend-name">${escapeHTML(person.display_name)}</h2>${person.is_demo ? '<span class="demo-badge">Demo</span>' : ''}</div>${presenceMarkup(person)}</div><span class="friend-rank" aria-label="Total-time rank ${Number(person.rank).toLocaleString()}">#${Number(person.rank).toLocaleString()}</span></div>
                    ${person.relationship === 'friend' ? `<div class="friend-progress"><span class="friend-balance">${formatTime(currentBalance(person))}</span><span class="friend-mode ${person.mode}">${person.mode === 'working' ? 'Working' : person.mode === 'playing' ? 'Playing' : 'Ready'}</span></div>` : ''}
                    <div class="friend-actions"><a class="button" href="/profile/${person.user_id}">View profile</a>${actionMarkup(person)}</div>
                </div>
            </article>`).join('');
    }

    async function load(quiet = false) {
        if (!quiet) status.textContent = search.value.trim() ? 'Searching…' : 'Loading friends…';
        try {
            const response = await window.TimeBankAuth.api(`/api/friends?q=${encodeURIComponent(search.value.trim())}`);
            if (response.status === 401) { window.location.replace('/login'); return; }
            const result = await response.json();
            if (!response.ok) throw new Error(result.error || 'Could not load friends.');
            people = result.people || [];
			canSendMessages = result.can_send_messages === true;
            status.textContent = search.value.trim() ? `${people.length} search result${people.length === 1 ? '' : 's'}` : `${people.filter(person => person.relationship === 'friend').length} friend${people.filter(person => person.relationship === 'friend').length === 1 ? '' : 's'}`;
            render();
        } catch (error) { status.textContent = error.message; }
    }

    async function act(userID, action) {
		if (action === 'message') { openDM(userID); return; }
        const path = action === 'accept' ? `/api/friends/${userID}/accept` : `/api/friends/${userID}`;
        const method = action === 'delete' ? 'DELETE' : 'POST';
        try {
            const response = await window.TimeBankAuth.api(path, { method });
            if (!response.ok) { const result = await response.json(); throw new Error(result.error || 'Could not update friend.'); }
            await load();
        } catch (error) { status.textContent = error.message; }
    }

    grid.addEventListener('click', event => {
        const button = event.target.closest('[data-action]');
        const card = event.target.closest('[data-user-id]');
        if (!button || !card) return;
		if (button.dataset.action !== 'message') button.disabled = true;
        act(card.dataset.userId, button.dataset.action);
    });

    search.addEventListener('input', () => { clearTimeout(timer); timer = setTimeout(load, 250); });
    document.addEventListener('timebank:dm-unread', render);
    setInterval(() => { if (people.some(person => person.mode !== 'idle')) render(); }, 1000);
	setInterval(() => load(true), 60000);

    function startEvents() {
        if (!('EventSource' in window)) return;
        eventSource = new EventSource('/api/friend-events');
        eventSource.addEventListener('progress', event => {
            try {
                const update = JSON.parse(event.data);
                const person = people.find(item => item.user_id === update.user_id);
                if (!person) return;
                person.balance_seconds = update.time_bank.balance_seconds;
                person.mode = update.time_bank.mode;
                person.anchor_at = update.time_bank.anchor_at;
                render();
            } catch (_) {}
        });
		eventSource.addEventListener('presence', event => {
			try {
				const update = JSON.parse(event.data);
				const person = people.find(item => item.user_id === update.user_id);
				if (!person) return;
				person.online = Boolean(update.online);
				person.last_seen_days = 0;
				render();
			} catch (_) {}
		});
    }

	function messageTime(value) {
		return new Intl.DateTimeFormat([], { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' }).format(new Date(value));
	}

	function renderMessages(messages) {
		if (!messages.length) { dmMessages.innerHTML = '<p class="dm-empty">No messages yet. Say hello.</p>'; return; }
		let previous = null;
		dmMessages.innerHTML = messages.map(message => {
			const outgoing = window.TimeBankDM.isOutgoing(message, currentUserID);
			const separated = !previous || new Date(message.created_at) - new Date(previous.created_at) > 5 * 60 * 1000;
			previous = message;
			return `${separated ? `<div class="dm-timestamp">${escapeHTML(messageTime(message.created_at))}</div>` : ''}<div class="dm-row ${outgoing ? 'outgoing' : 'incoming'}"><div class="dm-bubble">${escapeHTML(message.body)}</div>${outgoing ? `<span class="dm-read">${message.read_at ? 'Read' : 'Sent'}</span>` : ''}</div>`;
		}).join('');
		dmMessages.scrollTop = dmMessages.scrollHeight;
	}

	async function openDM(userID) {
		if (!window.Alpine.$data(dmBackdrop).visible) {
			focusBeforeDM = document.activeElement;
			dmReturnUserID = Number(userID);
		}
		activeDM = Number(userID); typingSentAt = 0; typingActive = false; dmError.textContent = ''; hideTyping(); window.Alpine.$data(dmBackdrop).show(); document.body.classList.add('dm-open');
		dmClose.focus();
		try {
			await refreshDM(activeDM, true);
		} catch (error) { dmError.textContent = error.message; }
	}

	async function refreshDM(conversationID, focusInput) {
		const response = await window.TimeBankAuth.api(`/api/dms/${conversationID}`); const result = await response.json();
		if (!response.ok) throw new Error(result.error || 'Could not open conversation.');
		if (activeDM !== conversationID) return;
		currentUserID = Number(result.current_user_id); currentMessages = result.messages || [];
		dmTitle.textContent = result.person.display_name; renderMessages(currentMessages);
		dmAccount.textContent = `Signed in as ${result.current_display_name}`;
		dmInput.disabled = !result.can_message; dmForm.querySelector('button').disabled = !result.can_message;
		dmInput.placeholder = result.can_message ? 'Write a message' : 'Messages are unavailable for this conversation';
		await markVisibleMessagesRead();
		if (focusInput && result.can_message && activeDM === conversationID) dmInput.focus();
	}

	function hideTyping() { clearTimeout(typingTimer); dmTyping.hidden = true; dmTypingName.textContent = ''; }
	function showTyping(typing) {
		const duration = window.TimeBankDM.typingDisplayDuration(typing);
		if (!duration) { hideTyping(); return; }
		dmTypingName.textContent = `${dmTitle.textContent} is typing`; dmTyping.hidden = false;
		clearTimeout(typingTimer); typingTimer = setTimeout(hideTyping, duration);
	}
	function closeDM() {
		stopTyping(); activeDM = null; currentMessages = []; hideTyping();
		window.Alpine.$data(dmBackdrop).hide(); document.body.classList.remove('dm-open');
		const returnTarget = focusBeforeDM?.isConnected ? focusBeforeDM :
			grid.querySelector(`[data-user-id="${dmReturnUserID}"] [data-action="message"]`);
		(returnTarget || search).focus();
		focusBeforeDM = null; dmReturnUserID = null;
	}
	dmClose.addEventListener('click', closeDM);
	dmBackdrop.addEventListener('click', event => { if (event.target === dmBackdrop) closeDM(); });
	document.addEventListener('keydown', event => {
		if (!activeDM) return;
		if (event.key === 'Escape') { closeDM(); return; }
		if (event.key !== 'Tab') return;
		const focusable = Array.from(dmPanel.querySelectorAll('a[href], button:not([disabled]), input:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'))
			.filter(element => element.getClientRects().length);
		if (!focusable.length) { event.preventDefault(); dmClose.focus(); return; }
		const first = focusable[0];
		const last = focusable[focusable.length - 1];
		if (!dmPanel.contains(document.activeElement)) { event.preventDefault(); first.focus(); return; }
		if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last.focus(); }
		else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first.focus(); }
	});

	dmForm.addEventListener('submit', async event => {
		event.preventDefault(); const body = dmInput.value.trim(); if (!body || !activeDM) return;
		const button = dmForm.querySelector('button'); button.disabled = true; dmError.textContent = '';
		stopTyping();
		try { const response = await window.TimeBankAuth.api(`/api/dms/${activeDM}`, { method: 'POST', body: JSON.stringify({ body }) }); const result = await response.json(); if (!response.ok) throw new Error(result.error || 'Could not send message.'); dmInput.value = ''; addMessage(result.message); }
		catch (error) { dmError.textContent = error.message; } finally { button.disabled = dmInput.disabled; dmInput.focus(); }
	});
	dmInput.addEventListener('keydown', event => { if (event.key === 'Enter' && !event.shiftKey) { event.preventDefault(); dmForm.requestSubmit(); } });
	dmInput.addEventListener('input', () => {
		clearTimeout(typingIdleTimer);
		if (!dmInput.value.trim()) { stopTyping(); return; }
		const now = Date.now();
		if (!typingActive || now - typingSentAt >= typingHeartbeatMs) sendTyping(true);
		typingIdleTimer = setTimeout(stopTyping, typingIdleMs);
	});
	dmInput.addEventListener('blur', stopTyping);
	document.addEventListener('visibilitychange', () => { if (document.visibilityState === 'visible') markVisibleMessagesRead().catch(() => {}); });

	function sendTyping(active) {
		if (!activeDM || (!active && !typingActive)) return;
		typingActive = active;
		if (active) typingSentAt = Date.now();
		window.TimeBankAuth.api(`/api/dms/${activeDM}/typing`, { method: 'POST', body: JSON.stringify({ active }) }).catch(() => {});
	}

	function stopTyping() {
		clearTimeout(typingIdleTimer);
		if (typingActive) sendTyping(false);
	}

	async function markReadThrough(messageID) {
		const response = await window.TimeBankAuth.api(`/api/dms/${activeDM}/read`, {
			method: 'POST', body: JSON.stringify({ up_to_message_id: Number(messageID) }),
		});
		if (response.ok) window.TimeBankNotifications?.refreshUnread().catch(() => {});
		return response;
	}

	async function markVisibleMessagesRead() {
		if (!activeDM || document.visibilityState !== 'visible') return;
		const readThrough = window.TimeBankDM.latestIncomingMessageID(currentMessages, activeDM);
		if (readThrough) await markReadThrough(readThrough);
	}

	function addMessage(message) {
		if (!message || currentMessages.some(existing => Number(existing.id) === Number(message.id))) return;
		currentMessages.push(message); currentMessages.sort((first, second) => Number(first.id) - Number(second.id)); renderMessages(currentMessages);
	}

	function startDMEvents() {
		if (!('EventSource' in window)) return; dmEvents = new EventSource('/api/dm-events');
		dmEvents.addEventListener('open', () => { if (activeDM) refreshDM(activeDM, false).catch(error => { dmError.textContent = error.message; }); });
		dmEvents.addEventListener('dm', event => { try {
			const update = JSON.parse(event.data);
			if (update.type === 'typing' && Number(update.from_id) === activeDM) showTyping(update.typing);
			if (update.type === 'message' && activeDM && (Number(update.message.sender_id) === activeDM || Number(update.message.recipient_id) === activeDM)) {
				addMessage(update.message);
				if (Number(update.message.sender_id) === activeDM && document.visibilityState === 'visible') markReadThrough(update.message.id).catch(() => {});
			}
			if (update.type === 'read' && Number(update.from_id) === activeDM && update.receipt) {
				window.TimeBankDM.applyReadReceipt(currentMessages, update.receipt, currentUserID); renderMessages(currentMessages);
			}
		} catch (_) {} });
	}

    function escapeHTML(value) { const element = document.createElement('span'); element.textContent = value; return element.innerHTML; }
    window.addEventListener('pagehide', () => { if (eventSource) eventSource.close(); if (dmEvents) dmEvents.close(); });
    load(); startEvents(); startDMEvents();
})();
