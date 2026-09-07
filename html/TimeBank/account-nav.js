(function () {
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
        return fetch(path, { ...options, headers, credentials: 'same-origin' });
    }

    window.TimeBankAuth = { token, setToken, api };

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
        const name = data?.profile?.display_name || data?.user?.email || 'Account';
        const initial = name.trim().charAt(0).toUpperCase();
        root.innerHTML = `
            <button class="account-trigger" type="button" aria-label="${signedIn ? 'Open account menu' : 'Open sign in menu'}" aria-expanded="false">
                ${signedIn ? escapeHTML(initial) : userIcon()}
            </button>
            <div class="account-menu" hidden>
                <div class="account-menu-label">${signedIn ? escapeHTML(name) : 'Continue as guest'}</div>
                ${signedIn
					? `<a href="/profile/${data.profile.user_id}">Profile</a><a href="/friends">Friends</a><a href="/settings">Settings</a><button class="account-logout" type="button">Log out</button>`
                    : '<a href="/register">Register</a><a href="/login">Log in</a>'}
            </div>`;
        const trigger = root.querySelector('.account-trigger');
        const menu = root.querySelector('.account-menu');
		const logout = root.querySelector('.account-logout');
		if (logout) logout.addEventListener('click', async () => {
			logout.disabled = true;
			try { await api('/api/logout', { method: 'POST' }); } finally { window.location.assign('/'); }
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
            if (event.key === 'Escape') {
                menu.hidden = true;
                trigger.setAttribute('aria-expanded', 'false');
                trigger.focus();
            }
        });
    }

    function escapeHTML(value) {
        const element = document.createElement('span');
        element.textContent = value;
        return element.innerHTML;
    }

    if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', render);
    else render();
})();
