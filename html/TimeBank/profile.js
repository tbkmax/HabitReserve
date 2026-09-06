(function () {
    const content = document.getElementById('profileContent');
    const empty = document.getElementById('profileEmpty');

    async function load() {
        const match = window.location.pathname.match(/^\/profile\/(\d+)\/?$/);
        const ownPage = window.location.pathname === '/me';
        if (!ownPage && !match) return showError('Profile not found', 'That profile address is not valid.');
        try {
            const response = await window.TimeBankAuth.api(ownPage ? '/api/me' : `/api/profiles/${match[1]}`);
            const result = await response.json();
            if (!response.ok) {
                if (ownPage && response.status === 401) {
                    window.location.replace('/login');
                    return;
                }
                throw new Error(result.error || 'Profile could not be loaded.');
            }
            render(result.profile, ownPage || result.is_owner);
        } catch (error) {
            showError('Profile unavailable', error.message);
        }
    }

    function render(profile, isOwner) {
        document.title = `${profile.display_name} · Time Bank`;
        document.documentElement.style.setProperty('--profile-accent', profile.accent_color);
        document.getElementById('profileCover').dataset.banner = profile.banner_preset;
        document.getElementById('profileName').textContent = profile.display_name;
        document.getElementById('profileAvatar').textContent = profile.display_name.trim().charAt(0) || '?';
        document.getElementById('profileBio').textContent = profile.bio || 'No introduction yet.';
        document.getElementById('profileJoined').textContent = `Joined ${new Intl.DateTimeFormat(undefined, { month: 'long', year: 'numeric' }).format(new Date(profile.joined_at))}`;
        document.getElementById('profileCountry').textContent = profile.country_code ? profile.country_code : 'Location not set';
        document.getElementById('profileVisibility').textContent = profile.visibility.replace('_', ' ');
        document.getElementById('ownerActions').hidden = !isOwner;
        content.hidden = false;
        empty.hidden = true;
    }

    function showError(title, message) {
        content.hidden = true;
        empty.hidden = false;
        empty.querySelector('h1').textContent = title;
        empty.querySelector('p').textContent = message;
    }

    load();
})();
