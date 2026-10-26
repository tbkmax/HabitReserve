(function () {
    const rows = document.getElementById('leaderboardRows');
    const status = document.getElementById('leaderboardStatus');
    const pageLabel = document.getElementById('pageLabel');
    const previous = document.getElementById('previousPage');
    const next = document.getElementById('nextPage');
    let metric = 'total';
    let direction = 'desc';
    let page = 1;
    let totalPages = 1;
    let requestVersion = 0;

    function escapeHTML(value) {
        const node = document.createElement('span'); node.textContent = value; return node.innerHTML;
    }
    function duration(seconds) {
        const value = Math.trunc(Number(seconds) || 0);
        const sign = value < 0 ? '−' : '';
        const absolute = Math.abs(value);
        const hours = Math.floor(absolute / 3600);
        const minutes = Math.floor((absolute % 3600) / 60);
        const remainder = absolute % 60;
        return `${sign}${hours.toLocaleString()}:${String(minutes).padStart(2, '0')}:${String(remainder).padStart(2, '0')}`;
    }
    function timeCell(seconds) {
        const value = Number(seconds) || 0;
        return `<td class="rank-time${value < 0 ? ' negative' : ''}">${duration(value)}</td>`;
    }
    function member(entry) {
        const content = `<span class="rank-avatar" style="--member-accent:${entry.accent_color}">${escapeHTML(entry.display_name.trim().charAt(0) || '?')}</span><span>${escapeHTML(entry.display_name)}</span>`;
        if (entry.visibility === 'public') return `<a class="rank-member" href="/profile/${entry.user_id}">${content}</a>`;
        return `<span class="rank-member locked">${content}<span class="privacy-mark">${escapeHTML(entry.visibility.replace('_', ' '))}</span></span>`;
    }
    async function load(animateRows = false) {
        const version = ++requestVersion;
        status.textContent = 'Updating standings…';
        try {
            const response = await fetch(`/api/leaderboard?metric=${metric}&direction=${direction}&page=${page}`, { cache: 'no-store' });
            const result = await response.json();
            if (version !== requestVersion) return;
            if (!response.ok) throw new Error(result.error || 'Could not load leaderboard.');
            totalPages = Math.max(1, result.total_pages || 1);
            rows.innerHTML = result.entries.map(entry => `<tr><td class="rank-number">#${entry.rank}</td><td>${member(entry)}</td>${timeCell(entry.work_seconds)}${timeCell(entry.play_seconds)}${timeCell(entry.total_seconds)}</tr>`).join('');
            if (!result.entries.length) rows.innerHTML = '<tr><td colspan="5">No members on this page.</td></tr>';
            if (animateRows && result.entries.length) window.Alpine?.store('feedback')?.revealItems(rows.querySelectorAll('tr'));
            status.textContent = `${Number(result.total_users).toLocaleString()} ranked member${result.total_users === 1 ? '' : 's'} · completed sessions only`;
            pageLabel.textContent = `Page ${page} of ${totalPages}`; previous.disabled = page <= 1; next.disabled = page >= totalPages;
        } catch (error) { if (version === requestVersion) status.textContent = error.message; }
    }
    document.querySelectorAll('.ranking-tab').forEach(tab => tab.addEventListener('click', () => {
        if (metric === tab.dataset.metric) return;
        metric = tab.dataset.metric; page = 1; document.querySelectorAll('.ranking-tab').forEach(item => item.classList.toggle('active', item === tab)); load(true);
    }));
    document.querySelectorAll('.ranking-order-button').forEach(button => button.addEventListener('click', () => {
        if (direction === button.dataset.direction) return;
        direction = button.dataset.direction;
        page = 1;
        document.querySelectorAll('.ranking-order-button').forEach(item => {
            const active = item === button;
            item.classList.toggle('active', active);
            item.setAttribute('aria-pressed', String(active));
        });
        load(true);
    }));
    previous.addEventListener('click', () => { if (page > 1) { page--; load(true); } });
    next.addEventListener('click', () => { if (page < totalPages) { page++; load(true); } });
    const events = new EventSource('/api/ranking/events'); events.addEventListener('ranking', () => load());
    load(true);
})();
