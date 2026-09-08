(function () {
    const search = document.getElementById('friendSearch');
    const grid = document.getElementById('friendsGrid');
    const status = document.getElementById('friendsStatus');
    let people = [];
    let timer = null;
    let eventSource = null;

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
        if (person.relationship === 'friend') return `<button class="button" disabled aria-label="Already friends with ${escapeHTML(person.display_name)}">✓ Friends</button><button class="button friend-remove" data-action="delete">Remove</button>`;
        if (person.relationship === 'incoming') return '<button class="button primary" data-action="accept">Accept request</button><button class="button friend-remove" data-action="delete">Decline</button>';
        if (person.relationship === 'outgoing') return '<button class="button" disabled>Request sent</button><button class="button friend-remove" data-action="delete">Cancel</button>';
        if (!person.allow_friend_requests) return '<button class="button" disabled title="This user is not accepting requests">Requests off</button>';
        return '<button class="button" data-action="add" title="Send friend request">＋ Add friend</button>';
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
                    <div class="friend-name-row"><div class="friend-identity"><h2 class="friend-name">${escapeHTML(person.display_name)}</h2>${person.is_demo ? '<span class="demo-badge">Demo</span>' : ''}</div><span class="friend-rank" aria-label="Total-time rank ${Number(person.rank).toLocaleString()}">#${Number(person.rank).toLocaleString()}</span></div>
                    ${person.relationship === 'friend' ? `<div class="friend-progress"><span class="friend-balance">${formatTime(currentBalance(person))}</span><span class="friend-mode ${person.mode}">${person.mode === 'working' ? 'Working' : person.mode === 'playing' ? 'Playing' : 'Ready'}</span></div>` : ''}
                    <div class="friend-actions"><a class="button" href="/profile/${person.user_id}">View profile</a>${actionMarkup(person)}</div>
                </div>
            </article>`).join('');
    }

    async function load() {
        status.textContent = search.value.trim() ? 'Searching…' : 'Loading friends…';
        try {
            const response = await window.TimeBankAuth.api(`/api/friends?q=${encodeURIComponent(search.value.trim())}`);
            if (response.status === 401) { window.location.replace('/login'); return; }
            const result = await response.json();
            if (!response.ok) throw new Error(result.error || 'Could not load friends.');
            people = result.people || [];
            status.textContent = search.value.trim() ? `${people.length} search result${people.length === 1 ? '' : 's'}` : `${people.filter(person => person.relationship === 'friend').length} friend${people.filter(person => person.relationship === 'friend').length === 1 ? '' : 's'}`;
            render();
        } catch (error) { status.textContent = error.message; }
    }

    async function act(userID, action) {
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
        button.disabled = true;
        act(card.dataset.userId, button.dataset.action);
    });

    search.addEventListener('input', () => { clearTimeout(timer); timer = setTimeout(load, 250); });
    setInterval(() => { if (people.some(person => person.mode !== 'idle')) render(); }, 1000);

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
    }

    function escapeHTML(value) { const element = document.createElement('span'); element.textContent = value; return element.innerHTML; }
    window.addEventListener('pagehide', () => { if (eventSource) eventSource.close(); });
    load(); startEvents();
})();
