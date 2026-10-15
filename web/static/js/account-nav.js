(function () {
    function isUnsafeMethod(method) {
        return !['GET', 'HEAD', 'OPTIONS'].includes(String(method || 'GET').toUpperCase());
    }

    function cookieValue(cookieText, name) {
        const prefix = `${encodeURIComponent(name)}=`;
        const item = String(cookieText || '').split(';').map(value => value.trim()).find(value => value.startsWith(prefix));
        if (!item) return '';
        try { return decodeURIComponent(item.slice(prefix.length)); } catch (_) { return ''; }
    }

    function browserSecurityHeaders(method, cookieText) {
        if (!isUnsafeMethod(method)) return {};
        const result = { 'X-TimeBank-Browser': '1' };
        const csrfToken = cookieValue(cookieText, 'timebank_csrf');
        if (csrfToken) result['X-CSRF-Token'] = csrfToken;
        return result;
    }

    if (typeof module !== 'undefined' && module.exports) {
        module.exports = { isUnsafeMethod, cookieValue, browserSecurityHeaders };
    }
    if (typeof window === 'undefined' || typeof document === 'undefined') return;

    let currentUserID = null;
    let dmEvents = null;
    let presenceTimer = null;
    let unreadTimer = null;
    let announcementTimer = null;
    const presenceClientID = globalThis.crypto?.randomUUID?.() || `tab_${Date.now()}_${Math.random().toString(36).slice(2)}`;
    const unreadByUser = new Map();

    function token() {
        return '';
    }

    function setToken(value) {
        // Clear tokens created by early development builds. Browser sessions
        // now use an HttpOnly cookie that JavaScript cannot read.
        localStorage.removeItem('timeBankAuthToken_v1');
    }

    async function api(path, options = {}) {
        const headers = new Headers(options.headers || {});
        if (options.body && !headers.has('Content-Type')) headers.set('Content-Type', 'application/json');
        for (const [name, value] of Object.entries(browserSecurityHeaders(options.method, document.cookie))) {
            headers.set(name, value);
        }
        return fetch(path, { ...options, headers, credentials: 'same-origin' });
    }

    window.TimeBankAuth = { token, setToken, api };

    function unreadCount(userID) {
        return unreadByUser.get(String(userID)) || 0;
    }

    function publishUnread() {
        const total = Array.from(unreadByUser.values()).reduce((sum, count) => sum + count, 0);
        const link = document.querySelector('.sidebar-link[data-nav-key="friends"]');
        const mark = link?.querySelector('[data-unread-count]');
        if (mark && link) {
            mark.hidden = total === 0;
            mark.textContent = total > 99 ? '99+' : String(total);
            link.setAttribute('aria-label', total ? `Friends, ${total} unread message${total === 1 ? '' : 's'}` : 'Friends');
        }
        document.dispatchEvent(new CustomEvent('timebank:dm-unread', { detail: { total } }));
    }

    async function refreshUnread() {
        if (!currentUserID) return;
        const response = await api('/api/dms');
        if (!response.ok) return;
        const result = await response.json();
        unreadByUser.clear();
        (result.conversations || []).forEach(conversation => {
            const count = Number(conversation.unread_count) || 0;
            if (count > 0) unreadByUser.set(String(conversation.user_id), count);
        });
        publishUnread();
    }

    async function refreshAnnouncementUnread() {
        if (!currentUserID) return;
        const response = await api('/api/announcements/unread-count');
        if (!response.ok) return;
        const result = await response.json();
        const count = Number(result.unread_count) || 0;
        const link = document.querySelector('.sidebar-link[data-nav-key="updates"]');
        const mark = link?.querySelector('[data-announcement-unread-count]');
        if (!link || !mark) return;
        mark.hidden = count === 0;
        mark.textContent = count > 99 ? '99+' : String(count);
        link.setAttribute('aria-label', count ? `Updates, ${count} unread announcement${count === 1 ? '' : 's'}` : 'Updates');
    }

    function startDMNotifications() {
        if (!('EventSource' in window) || !document.querySelector('.sidebar-link[data-nav-key="friends"]')) return;
        dmEvents = new EventSource('/api/dm-events');
        dmEvents.addEventListener('open', () => refreshUnread().catch(() => {}));
        dmEvents.addEventListener('dm', event => {
            try {
                const update = JSON.parse(event.data);
                if (update.type !== 'message' || !update.message || String(update.message.recipient_id) !== String(currentUserID)) return;
                const senderID = String(update.message.sender_id);
                unreadByUser.set(senderID, unreadCount(senderID) + 1);
                publishUnread();
            } catch (_) {}
        });
    }

    window.TimeBankNotifications = { unreadCount, refreshUnread, refreshAnnouncementUnread };

    async function account() {
        try {
            const response = await api('/api/me');
            if (!response.ok) {
                return null;
            }
            return response.json();
        } catch (_) {
            return null;
        }
    }

    async function heartbeatPresence() {
		await api('/api/presence', { method: 'POST', body: JSON.stringify({ client_id: presenceClientID }) });
	}

	function leavePresence() {
		if (!currentUserID) return;
		api(`/api/presence/leave?client_id=${encodeURIComponent(presenceClientID)}`, { method: 'POST', keepalive: true }).catch(() => {});
	}

    function userIcon() {
        return '<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="8" r="3.5"></circle><path d="M5.5 20c.6-4 2.8-6 6.5-6s5.9 2 6.5 6"></path></svg>';
    }

    async function render() {
        let root = document.querySelector('[data-account-menu]');
        if (!root) {
            root = document.createElement('div');
            root.dataset.accountMenu = '';
            document.body.appendChild(root);
        }
        root.classList.add('account-control');
        const data = await account();
        const signedIn = Boolean(data);
        currentUserID = data?.user?.id || null;
        const name = data?.profile?.display_name || data?.user?.email || 'Account';
        const initial = name.trim().charAt(0).toUpperCase();
        root.innerHTML = `
            <button class="account-trigger" type="button" aria-label="${signedIn ? 'Open account menu' : 'Open sign in menu'}" aria-expanded="false">
                ${signedIn ? escapeHTML(initial) : userIcon()}
            </button>
            <div class="account-menu" hidden>
                <div class="account-menu-label">${signedIn ? escapeHTML(name) : 'Continue as guest'}</div>
				${signedIn
					? `<a href="/profile/${data.profile.user_id}">Profile</a><a href="/settings">Settings</a><button class="account-logout" type="button">Log out</button>`
                    : '<a href="/register">Register</a><a href="/login">Log in</a>'}
            </div>`;
        const trigger = root.querySelector('.account-trigger');
        const menu = root.querySelector('.account-menu');
		const logout = root.querySelector('.account-logout');
		if (logout) logout.addEventListener('click', async () => {
			logout.disabled = true;
			try { await api('/api/logout', { method: 'POST' }); } finally { currentUserID = null; window.location.assign('/'); }
		});
        trigger.addEventListener('click', () => {
            const opening = menu.hidden;
            menu.hidden = !opening;
            trigger.setAttribute('aria-expanded', String(opening));
        });
        document.addEventListener('click', event => {
            if (!root.contains(event.target)) {
                menu.hidden = true;
                trigger.setAttribute('aria-expanded', 'false');
            }
        });
        document.addEventListener('keydown', event => {
            if (event.key === 'Escape' && !menu.hidden) {
                menu.hidden = true;
                trigger.setAttribute('aria-expanded', 'false');
                trigger.focus();
            }
        });
        if (signedIn) {
			heartbeatPresence().catch(() => {});
			presenceTimer = setInterval(() => heartbeatPresence().catch(() => {}), 60000);
            await Promise.all([refreshUnread(), refreshAnnouncementUnread()]);
            startDMNotifications();
            unreadTimer = setInterval(() => refreshUnread().catch(() => {}), 60000);
            announcementTimer = setInterval(() => refreshAnnouncementUnread().catch(() => {}), 60000);
        }
    }

    function escapeHTML(value) {
        const element = document.createElement('span');
        element.textContent = value;
        return element.innerHTML;
    }

    if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', render);
    else render();
    window.addEventListener('pagehide', () => { leavePresence(); if (dmEvents) dmEvents.close(); if (presenceTimer) clearInterval(presenceTimer); if (unreadTimer) clearInterval(unreadTimer); if (announcementTimer) clearInterval(announcementTimer); });
})();
