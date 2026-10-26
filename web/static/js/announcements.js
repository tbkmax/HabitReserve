(function () {
    const feed = document.getElementById('updatesFeed');
    const status = document.getElementById('updatesStatus');
    const loadMore = document.getElementById('loadMoreUpdates');
    let oldestID = 0;
    let loading = false;
    let loadedOnce = false;

    function formatDate(value) {
        const date = new Date(value);
        return Number.isNaN(date.getTime()) ? '' : new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(date);
    }

    function updateCard(value) {
        const article = document.createElement('article');
        article.className = `update-card${value.read_at ? '' : ' unread'}`;
        article.dataset.announcementId = value.id;
        const meta = document.createElement('div');
        meta.className = 'update-meta';
        const label = document.createElement('span');
        label.className = 'update-label';
        label.textContent = value.read_at ? 'HabitReserve update' : 'New · HabitReserve update';
        const time = document.createElement('time');
        time.dateTime = value.created_at;
        time.textContent = formatDate(value.created_at);
        const body = document.createElement('p');
        body.className = 'update-body';
        body.textContent = value.body;
        meta.append(label, time);
        article.append(meta, body);
        return article;
    }

    async function markRead(values) {
        const unread = values.filter(value => !value.read_at);
        if (!unread.length || document.visibilityState !== 'visible') return;
        const upToID = Math.max(...unread.map(value => Number(value.id)));
        const response = await window.TimeBankAuth.api('/api/announcements/read', {
            method: 'POST', body: JSON.stringify({ up_to_announcement_id: upToID }),
        });
        if (!response.ok) return;
        feed.querySelectorAll('.update-card').forEach(card => card.classList.remove('unread'));
        window.TimeBankNotifications?.refreshAnnouncementUnread().catch(() => {});
    }

    async function load(append = false) {
        if (loading) return;
        loading = true;
        loadMore.disabled = true;
        if (!append) status.textContent = 'Loading updates…';
        try {
            const query = append && oldestID ? `?before=${oldestID}` : '';
            const response = await window.TimeBankAuth.api(`/api/announcements${query}`);
            if (response.status === 401) { window.location.replace('/login'); return; }
            const result = await response.json();
            if (!response.ok) throw new Error(result.error || 'Could not load updates.');
            const values = result.announcements || [];
            if (!append) feed.replaceChildren();
            const newCards = values.slice().reverse().map(updateCard);
            newCards.forEach(card => feed.append(card));
            if (append || !loadedOnce) window.Alpine?.store('feedback')?.revealItems(newCards);
            loadedOnce = true;
            if (values.length) oldestID = Math.min(...values.map(value => Number(value.id)));
            loadMore.hidden = values.length < 50;
            status.textContent = result.unread_count ? `${result.unread_count} unread update${result.unread_count === 1 ? '' : 's'}` : 'You are up to date';
            if (!feed.children.length) feed.innerHTML = '<div class="updates-empty">No updates have been published yet.</div>';
            await markRead(values);
            if (values.length) status.textContent = 'You are up to date';
        } catch (error) {
            status.textContent = error.message;
        } finally {
            loading = false;
            loadMore.disabled = false;
        }
    }

    loadMore.addEventListener('click', () => load(true));
    document.addEventListener('visibilitychange', () => { if (document.visibilityState === 'visible') load(false); });
    load();
})();
