(function () {
    const content = document.getElementById('profileContent');
    const empty = document.getElementById('profileEmpty');

    async function load() {
        const match = window.location.pathname.match(/^\/profile\/(\d+)\/?$/);
        const ownPage = window.location.pathname === '/me';
        if (!ownPage && !match) return showError('Profile not found', 'That profile address is not valid.');
        try {
            const response = await window.TimeBankAuth.api(ownPage ? '/api/me?include=stats' : `/api/profiles/${match[1]}`);
            const result = await response.json();
            if (!response.ok) {
                if (ownPage && response.status === 401) {
                    window.location.replace('/login');
                    return;
                }
                throw new Error(result.error || 'Profile could not be loaded.');
            }
            render(result.profile, result.stats || {}, result.ranking || {}, ownPage || result.is_owner, result);
        } catch (error) {
            showError('Profile unavailable', error.message);
        }
    }

    function render(profile, stats, ranking, isOwner, relationship) {
        document.title = `${profile.display_name} · HabitReserve`;
        document.documentElement.style.setProperty('--profile-accent', profile.accent_color);
        document.getElementById('profileCover').dataset.banner = profile.banner_preset;
        document.getElementById('profileName').textContent = profile.display_name;
        document.getElementById('profileAvatar').textContent = profile.display_name.trim().charAt(0) || '?';
        document.getElementById('profileBio').textContent = profile.bio || 'No introduction yet.';
        document.getElementById('profileJoined').textContent = `Joined ${new Intl.DateTimeFormat(undefined, { month: 'long', year: 'numeric' }).format(new Date(profile.joined_at))}`;
        document.getElementById('profileCountry').textContent = profile.country_code ? profile.country_code : 'Location not set';
        document.getElementById('profileVisibility').textContent = profile.visibility.replace('_', ' ');
		document.getElementById('ownerActions').hidden = !isOwner;
		const actions = document.getElementById('profileActions');
		const friendAction = document.getElementById('friendAction');
		const profileID = String(profile.user_id);
		const showFriendAction = !isOwner && (relationship.can_request_friend || relationship.is_friend);
		actions.hidden = !isOwner && !showFriendAction;
		friendAction.hidden = !showFriendAction;
		friendAction.textContent = relationship.is_friend ? 'Remove friend' : 'Add friend';
		friendAction.classList.toggle('danger', relationship.is_friend);
		friendAction.onclick = async () => {
			friendAction.disabled = true;
			try {
				const response = await window.TimeBankAuth.api(`/api/friends/${profileID}`, { method: relationship.is_friend ? 'DELETE' : 'POST' });
				const result = response.status === 204 ? {} : await response.json();
				if (!response.ok) throw new Error(result.error || 'Friend action failed.');
				if (relationship.is_friend) {
					relationship.is_friend = false;
					friendAction.textContent = 'Add friend';
					friendAction.classList.remove('danger');
				} else {
					friendAction.textContent = 'Request sent';
				}
			} catch (error) {
				friendAction.textContent = error.message;
			} finally {
				friendAction.disabled = false;
			}
		};
		document.getElementById('profileWork').textContent = formatDuration(stats.work_seconds);
		document.getElementById('profilePlay').textContent = formatDuration(stats.play_seconds);
		document.getElementById('profileSessions').textContent = Number(stats.session_count || 0).toLocaleString();
		document.getElementById('profileTotal').textContent = formatDuration(stats.total_seconds);
		document.getElementById('profileDay').textContent = formatDuration(stats.day?.total_seconds);
		document.getElementById('profileWeek').textContent = formatDuration(stats.week?.total_seconds);
		document.getElementById('profileMonth').textContent = formatDuration(stats.month?.total_seconds);
		document.getElementById('profileRank').textContent = ranking.rank ? `#${ranking.rank}` : '—';
		document.getElementById('profileScore').textContent = `${ranking.score_seconds >= 0 ? '+' : '−'}${formatDuration(Math.abs(ranking.score_seconds || 0))}`;
        content.hidden = false;
        empty.hidden = true;
		drawChart(stats.history || []);
    }

	function formatDuration(value) {
		const seconds = Math.max(0, Math.floor(Number(value) || 0));
		const hours = Math.floor(seconds / 3600);
		const minutes = Math.floor((seconds % 3600) / 60);
		return hours ? `${hours}h ${minutes}m` : `${minutes}m`;
	}

	function drawChart(history) {
		const canvas = document.getElementById('profileChart');
		const rect = canvas.getBoundingClientRect();
		const ratio = window.devicePixelRatio || 1;
		canvas.width = Math.max(1, Math.floor(rect.width * ratio));
		canvas.height = Math.max(1, Math.floor(rect.height * ratio));
		const ctx = canvas.getContext('2d');
		ctx.scale(ratio, ratio);
		const points = history.map(point => ({ t: Date.parse(point.timestamp), b: Number(point.balance_seconds), m: point.mode })).filter(point => Number.isFinite(point.t) && Number.isFinite(point.b));
		if (points.length < 2) {
			ctx.fillStyle = '#7d8187'; ctx.font = '13px JetBrains Mono'; ctx.textAlign = 'center';
			ctx.fillText('Complete a session to build your chart', rect.width / 2, rect.height / 2);
			return;
		}
		const pad = 24, minT = points[0].t, maxT = points[points.length - 1].t || minT + 1;
		let minB = Math.min(0, ...points.map(point => point.b)), maxB = Math.max(0, ...points.map(point => point.b));
		if (minB === maxB) maxB = minB + 1;
		const x = value => pad + ((value - minT) / Math.max(1, maxT - minT)) * (rect.width - pad * 2);
		const y = value => pad + ((maxB - value) / (maxB - minB)) * (rect.height - pad * 2);
		ctx.strokeStyle = '#2d3035'; ctx.lineWidth = 1; ctx.beginPath(); ctx.moveTo(pad, y(0)); ctx.lineTo(rect.width-pad, y(0)); ctx.stroke();
		ctx.lineWidth = 2; ctx.lineCap = 'round';
		for (let index = 1; index < points.length; index++) {
			ctx.strokeStyle = points[index - 1].m === 'working' ? '#a0c3ec' : points[index - 1].m === 'playing' ? '#ff7a17' : '#7d8187';
			ctx.beginPath(); ctx.moveTo(x(points[index - 1].t), y(points[index - 1].b)); ctx.lineTo(x(points[index].t), y(points[index].b)); ctx.stroke();
		}
	}

    function showError(title, message) {
        content.hidden = true;
        empty.hidden = false;
        empty.querySelector('h1').textContent = title;
        empty.querySelector('p').textContent = message;
    }

    load();
	const rankingEvents = new EventSource('/api/ranking/events');
	rankingEvents.addEventListener('ranking', load);
})();
