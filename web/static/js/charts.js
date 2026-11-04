(function() {
    const STORAGE_KEY = 'timeBankGuestData_v1';
    const GUEST_V2_KEY = 'timeBankGuestData_v2';
    const HISTORY_KEY = 'timeBankGuestHistory_v1';
    const SETTINGS_KEY = 'timeBankChartSettings_v1';
    const HISTORY_LIMIT = 2000;
    const UNITS = { seconds: 1, minutes: 60, hours: 3600, days: 86400 };
    const RANGE_MS = {
        quarterHour: 15 * 60 * 1000,
        hour: 60 * 60 * 1000,
        sixHours: 6 * 60 * 60 * 1000,
        day: 24 * 60 * 60 * 1000,
        week: 7 * 24 * 60 * 60 * 1000,
        month: 30 * 24 * 60 * 60 * 1000,
        year: 365 * 24 * 60 * 60 * 1000,
    };

    const canvas = document.getElementById('balanceChart');
    const ctx = canvas.getContext('2d');
    const tooltip = document.getElementById('chartTooltip');
    const selectionChange = document.getElementById('selectionChange');
    const currentBalance = document.getElementById('currentBalance');
    const viewChange = document.getElementById('viewChange');
    const status = document.getElementById('chartStatus');
    const statusLabel = document.getElementById('chartStatusLabel');
    const rangeButtons = Array.from(document.querySelectorAll('[data-range]'));
    const unitSelect = document.getElementById('chartUnit');
    const styleSelect = document.getElementById('chartStyle');
    const measureButton = document.getElementById('measureButton');
    const resetViewButton = document.getElementById('resetViewButton');
    const chartSummary = document.getElementById('chartSummary');
    const settings = readSettings();
    unitSelect.value = settings.unit;
    styleSelect.value = settings.style;

    let baseState = readState();
    let history = readHistory();
    let selectedRange = 'day';
    let hoverPoint = null;
    let selectionStart = null;
    let selectionEnd = null;
    let isSelecting = false;
    let isPanning = false;
    let panStartX = 0;
    let panStartWindow = null;
    let manualWindow = null;
    let lastPlot = null;
    let liveInterval = null;
	let serverSyncInterval = null;
	let eventSource = null;
	let signedIn = false;
	let serverClockOffsetMs = null;
	const stateChannel = 'BroadcastChannel' in window ? new BroadcastChannel('time-bank-state') : null;

    function readSettings() {
        try {
            const value = JSON.parse(localStorage.getItem(SETTINGS_KEY) || '{}');
            return {
                unit: value.unit === 'auto' || Object.hasOwn(UNITS, value.unit) ? value.unit : 'auto',
                style: value.style === 'area' ? 'area' : 'line',
            };
        } catch (_) {
            return { unit: 'auto', style: 'line' };
        }
    }

    function saveSettings() {
        try { localStorage.setItem(SETTINGS_KEY, JSON.stringify(settings)); } catch (_) {}
    }

    function readState() {
        const fallback = {
            timeBank: 0,
            mode: 'idle',
            activityMode: null,
            activityElapsed: 0,
            lastTickTimestamp: Date.now(),
        };
        try {
            const guestV2 = JSON.parse(localStorage.getItem(GUEST_V2_KEY) || 'null');
            if (guestV2 && Number.isFinite(guestV2.balance_ms_at_boundary) &&
                Number.isFinite(guestV2.activity_ms_at_boundary) && Number.isFinite(guestV2.boundary_at)) {
                return {
                    timeBank: guestV2.balance_ms_at_boundary / 1000,
                    mode: guestV2.mode === 'working' || guestV2.mode === 'playing' ? guestV2.mode : 'idle',
                    activityMode: guestV2.activity_mode || null,
                    activityElapsed: guestV2.activity_ms_at_boundary / 1000,
                    lastTickTimestamp: guestV2.boundary_at,
                };
            }
            const parsed = JSON.parse(localStorage.getItem(STORAGE_KEY));
            if (!parsed || !Number.isFinite(parsed.timeBank)) return fallback;
            return {
                timeBank: Math.floor(parsed.timeBank),
                mode: parsed.mode === 'working' || parsed.mode === 'playing' ? parsed.mode : 'idle',
                activityMode: parsed.activityMode === 'working' || parsed.activityMode === 'playing'
                    ? parsed.activityMode
                    : null,
                activityElapsed: Number.isFinite(parsed.activityElapsed)
                    ? Math.max(0, Math.floor(parsed.activityElapsed))
                    : 0,
                lastTickTimestamp: Number.isFinite(parsed.lastTickTimestamp)
                    ? parsed.lastTickTimestamp
                    : Date.now(),
            };
        } catch (e) {
            return fallback;
        }
    }

    function readHistory() {
        try {
            const parsed = JSON.parse(localStorage.getItem(HISTORY_KEY));
            if (!Array.isArray(parsed)) return [];
            return parsed.filter(point =>
                point && Number.isFinite(point.t) && Number.isFinite(point.b) &&
                (point.m === 'idle' || point.m === 'working' || point.m === 'playing')
            ).map(point => ({
                t: Math.floor(point.t),
                b: Math.floor(point.b),
                m: point.m,
            })).sort((a, b) => a.t - b.t).slice(-HISTORY_LIMIT);
        } catch (e) {
            return [];
        }
    }

	function applyServerState(state) {
		if (state && Number.isFinite(state.balance_ms_at_boundary)) {
			const boundary = Date.parse(state.boundary_at || '');
			const sampled = Date.parse(state.sampled_at || '');
			baseState = {
				timeBank: state.balance_ms_at_boundary / 1000,
				mode: state.mode === 'working' || state.mode === 'playing' ? state.mode : 'idle',
				activityMode: state.activity_mode || null,
				activityElapsed: state.activity_ms_at_boundary / 1000,
				lastTickTimestamp: Number.isFinite(boundary) && serverClockOffsetMs !== null
					? boundary - serverClockOffsetMs
					: Date.now() - Math.max(0, sampled - boundary),
			};
			drawChart();
			return;
		}
		if (!state || !Number.isFinite(state.balance_seconds)) return;
		baseState = {
			timeBank: Math.floor(state.balance_seconds),
			mode: state.mode === 'working' || state.mode === 'playing' ? state.mode : 'idle',
			activityMode: state.activity_mode === 'working' || state.activity_mode === 'playing' ? state.activity_mode : null,
			activityElapsed: Number.isFinite(state.activity_elapsed_seconds) ? Math.max(0, Math.floor(state.activity_elapsed_seconds)) : 0,
			lastTickTimestamp: Date.now(),
		};
		drawChart();
	}

	async function syncFromServer() {
		if (document.visibilityState === 'hidden' || !window.TimeBankAuth) return;
		const requestStartedAt = Date.now();
		try {
			const response = await window.TimeBankAuth.api('/api/time-bank/v2');
			if (response.status === 401) { signedIn = false; baseState = readState(); drawChart(); return; }
			if (!response.ok) return;
			const result = await response.json();
			const receivedAt = Date.now();
			const sampled = Date.parse(result.time_bank?.sampled_at || '');
			if (Number.isFinite(sampled) && receivedAt - requestStartedAt <= 2000) {
				serverClockOffsetMs = sampled - (requestStartedAt + receivedAt) / 2;
			}
			signedIn = true;
			applyServerState(result.time_bank);
			try {
				const profileResponse = await window.TimeBankAuth.api('/api/me?include=stats');
				if (profileResponse.ok) {
					const profileResult = await profileResponse.json();
					history = (profileResult.stats?.history || []).map(point => ({
						t: Date.parse(point.timestamp), b: point.balance_seconds, m: point.mode,
					})).filter(point => Number.isFinite(point.t) && Number.isFinite(point.b));
					drawChart();
				}
			} catch (_) {}
			startEventStream();
		} catch (_) {}
	}

	function startEventStream() {
		if (eventSource || !('EventSource' in window)) return;
		eventSource = new EventSource('/api/time-bank/v2/events');
		eventSource.addEventListener('state', event => {
			try { applyServerState(JSON.parse(event.data)); } catch (_) {}
		});
	}

    function getCurrentState(now = Date.now()) {
        const current = { ...baseState };
        if (current.mode === 'working' || current.mode === 'playing') {
            const elapsed = Math.max(0, Math.floor((now - current.lastTickTimestamp) / 1000));
            current.timeBank += current.mode === 'working' ? elapsed : -elapsed;
            current.activityElapsed += elapsed;
        }
        current.timeBank = Math.trunc(current.timeBank);
        return current;
    }

    function appendHistoryPoint(point, persist = false) {
        const last = history[history.length - 1];
        if (last && last.t === point.t) {
            history[history.length - 1] = point;
        } else if (!last || last.b !== point.b || last.m !== point.m) {
            history.push(point);
        }
        history = history.slice(-HISTORY_LIMIT);
        if (persist) {
            try {
                localStorage.setItem(HISTORY_KEY, JSON.stringify(history));
            } catch (e) {
                // The live chart can continue without saving another checkpoint
            }
        }
    }

    function formatClock(totalSeconds) {
        const negative = totalSeconds < 0;
        const seconds = Math.abs(Math.floor(totalSeconds));
        const hours = Math.floor(seconds / 3600);
        const minutes = Math.floor((seconds % 3600) / 60);
        const remainder = seconds % 60;
        return `${negative ? '-' : ''}${String(hours).padStart(2, '0')}:${String(minutes).padStart(2, '0')}:${String(remainder).padStart(2, '0')}`;
    }

    function resolveUnit(points) {
        if (settings.unit !== 'auto') return settings.unit;
        const magnitude = Math.max(...points.map(point => Math.abs(point.b)), 0);
        if (magnitude >= 86400) return 'days';
        if (magnitude >= 3600) return 'hours';
        if (magnitude >= 60) return 'minutes';
        return 'seconds';
    }

    function formatAxisValue(seconds, unit) {
        const value = seconds / UNITS[unit];
        const magnitude = Math.abs(value);
        const digits = magnitude >= 100 ? 0 : magnitude >= 10 ? 1 : 2;
        const suffix = { seconds: 's', minutes: 'm', hours: 'h', days: 'd' }[unit];
        const rounded = Number(value.toFixed(digits));
        return `${rounded.toLocaleString(undefined, { maximumFractionDigits: digits })}${suffix}`;
    }

    function formatTimeTick(timestamp, span) {
        const options = span > 3 * 24 * 60 * 60 * 1000
            ? { month: 'short', day: 'numeric' }
            : { hour: 'numeric', minute: '2-digit' };
        return new Intl.DateTimeFormat(undefined, options).format(new Date(timestamp));
    }

    function calculatePercentage(startBalance, endBalance) {
        if (Math.abs(startBalance) < 1) return null;
        return ((endBalance - startBalance) / Math.abs(startBalance)) * 100;
    }

    function formatPercentage(value) {
        if (value === null || !Number.isFinite(value)) return '—%';
        const absolute = Math.abs(value);
        const digits = absolute >= 100 ? 1 : 2;
        const formatted = absolute.toLocaleString(undefined, {
            minimumFractionDigits: digits,
            maximumFractionDigits: digits,
        });
        return `${value > 0 ? '+' : value < 0 ? '-' : ''}${formatted}%`;
    }

    function updateStatus(current) {
        currentBalance.textContent = formatClock(current.timeBank);
        currentBalance.style.color = current.timeBank < 0 ? '#f43f5e' : '';
        status.classList.remove('idle', 'working', 'playing');
        status.classList.add(current.mode);
        statusLabel.textContent = current.mode === 'working'
            ? 'Working'
            : current.mode === 'playing' ? 'Playing' : 'Ready';
    }

    function prepareSeries(current, now, xStart, xEnd) {
        const currentPoint = { t: now, b: current.timeBank, m: current.mode };
        let points = history.slice();
        const last = points[points.length - 1];
        if (last && last.t === currentPoint.t) {
            points[points.length - 1] = currentPoint;
        } else {
            points.push(currentPoint);
        }
        points.sort((a, b) => a.t - b.t);
        const first = points[0];
        const lastPoint = points[points.length - 1];
        const visible = points.filter(point => point.t >= xStart && point.t <= xEnd);
        if (xStart > first.t && xStart < lastPoint.t) visible.unshift(getValueAtTime(points, xStart));
        if (xEnd > first.t && xEnd < lastPoint.t) visible.push(getValueAtTime(points, xEnd));
        return visible.length ? visible : [currentPoint];
    }

    function getColors() {
        const styles = getComputedStyle(document.documentElement);
        return {
            ink: styles.getPropertyValue('--ink').trim(),
            body: styles.getPropertyValue('--body').trim(),
            mute: styles.getPropertyValue('--mute').trim(),
            hairline: styles.getPropertyValue('--hairline').trim(),
            working: styles.getPropertyValue('--accent-breeze').trim(),
            playing: styles.getPropertyValue('--accent-sunset').trim(),
            baseline: styles.getPropertyValue('--accent-dusk').trim(),
        };
    }

    function getTodayBaseline(points, now) {
        const dayStart = new Date(now);
        dayStart.setHours(0, 0, 0, 0);
        const target = dayStart.getTime();
        const afterIndex = points.findIndex(point => point.t >= target);

        if (afterIndex === -1) return points[points.length - 1].b;
        if (afterIndex === 0) return points[0].b;

        const before = points[afterIndex - 1];
        const after = points[afterIndex];
        if (after.t === before.t) return after.b;
        const progress = (target - before.t) / (after.t - before.t);
        return before.b + (after.b - before.b) * progress;
    }

    function getValueAtTime(points, timestamp) {
        const afterIndex = points.findIndex(point => point.t >= timestamp);
        if (afterIndex === -1) return { ...points[points.length - 1], t: timestamp };
        if (afterIndex === 0) return { ...points[0], t: timestamp };

        const before = points[afterIndex - 1];
        const after = points[afterIndex];
        const duration = after.t - before.t;
        const progress = duration > 0 ? (timestamp - before.t) / duration : 1;
        return {
            t: timestamp,
            b: before.b + (after.b - before.b) * progress,
            m: before.m,
        };
    }

    function drawChart() {
        const now = Date.now();
        const current = getCurrentState(now);
        const xEnd = manualWindow ? manualWindow.end : now;
        let xStart = manualWindow ? manualWindow.start : selectedRange === 'all'
            ? Math.min(history[0]?.t ?? now, now - 15 * 60 * 1000)
            : now - RANGE_MS[selectedRange];
        if (xEnd - xStart < 15 * 1000) xStart = xEnd - 15 * 1000;
        const points = prepareSeries(current, now, xStart, xEnd);
        const unit = resolveUnit(points);
        const rect = canvas.getBoundingClientRect();
        if (!rect.width || !rect.height) return;

        const dpr = Math.min(window.devicePixelRatio || 1, 2);
        canvas.width = Math.round(rect.width * dpr);
        canvas.height = Math.round(rect.height * dpr);
        ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
        ctx.clearRect(0, 0, rect.width, rect.height);

        const colors = getColors();
        const margin = {
            top: 24,
            right: 84,
            bottom: 48,
            left: 16,
        };
        const plot = {
            x: margin.left,
            y: margin.top,
            width: Math.max(10, rect.width - margin.left - margin.right),
            height: Math.max(10, rect.height - margin.top - margin.bottom),
        };

        const balances = points.map(point => point.b);
        let yMin = Math.min(...balances);
        let yMax = Math.max(...balances);
        if (yMin === yMax) {
            const focusPadding = Math.max(60, Math.abs(yMin) * 0.005);
            yMin -= focusPadding;
            yMax += focusPadding;
        } else {
            const padding = Math.max(1, (yMax - yMin) * 0.1);
            yMin -= padding;
            yMax += padding;
        }

        const xScale = value => plot.x + ((value - xStart) / (xEnd - xStart)) * plot.width;
        const yScale = value => plot.y + plot.height - ((value - yMin) / (yMax - yMin)) * plot.height;

        ctx.font = "11px 'JetBrains Mono', monospace";
        ctx.textBaseline = 'middle';
        ctx.lineWidth = 1;

        const yTicks = [];
        for (let index = 0; index <= 4; index++) yTicks.push(yMin + ((yMax - yMin) * index) / 4);
        const uniqueYTicks = yTicks.sort((a, b) => a - b).filter((value, index, values) =>
            index === 0 || Math.abs(value - values[index - 1]) > (yMax - yMin) * 0.025
        );

        uniqueYTicks.forEach(value => {
            const y = yScale(value);
            ctx.strokeStyle = colors.hairline;
            ctx.lineWidth = 1;
            ctx.beginPath();
            ctx.moveTo(plot.x, y);
            ctx.lineTo(plot.x + plot.width, y);
            ctx.stroke();
            ctx.fillStyle = colors.mute;
            ctx.textAlign = 'left';
            ctx.fillText(formatAxisValue(value, unit), plot.x + plot.width + 10, y);
        });

        const todayBaseline = getTodayBaseline([...history, { t: now, b: current.timeBank, m: current.mode }], now);
        const baselineY = yScale(todayBaseline);
        const todayStart = new Date(now).setHours(0, 0, 0, 0);
        if (xEnd >= todayStart && baselineY >= plot.y && baselineY <= plot.y + plot.height) {
            ctx.strokeStyle = colors.baseline;
            ctx.lineWidth = 2;
            ctx.beginPath();
            ctx.moveTo(plot.x, baselineY);
            ctx.lineTo(plot.x + plot.width, baselineY);
            ctx.stroke();
            ctx.fillStyle = colors.baseline;
            ctx.textAlign = 'left';
            const labelY = baselineY < plot.y + 20 ? baselineY + 12 : baselineY - 10;
            ctx.fillText(`TODAY START  ${formatAxisValue(todayBaseline, unit)}`, plot.x + 8, labelY);
        }

        const xTickCount = rect.width < 520 ? 3 : 4;
        const span = xEnd - xStart;
        for (let index = 0; index < xTickCount; index++) {
            const value = xStart + (span * index) / (xTickCount - 1);
            const x = xScale(value);
            ctx.fillStyle = colors.mute;
            ctx.textAlign = index === 0 ? 'left' : index === xTickCount - 1 ? 'right' : 'center';
            ctx.fillText(formatTimeTick(value, span), x, plot.y + plot.height + 24);
        }

        ctx.save();
        ctx.beginPath();
        ctx.rect(plot.x, plot.y, plot.width, plot.height);
        ctx.clip();
        ctx.lineWidth = 2;
        ctx.lineJoin = 'round';
        ctx.lineCap = 'round';

        for (let index = 1; index < points.length; index++) {
            const previous = points[index - 1];
            const point = points[index];
            ctx.strokeStyle = previous.m === 'working'
                ? colors.working
                : previous.m === 'playing' ? colors.playing : colors.mute;
            if (settings.style === 'area') {
                ctx.save();
                ctx.globalAlpha = 0.16;
                ctx.fillStyle = ctx.strokeStyle;
                ctx.beginPath();
                ctx.moveTo(xScale(previous.t), yScale(previous.b));
                ctx.lineTo(xScale(point.t), yScale(point.b));
                ctx.lineTo(xScale(point.t), plot.y + plot.height);
                ctx.lineTo(xScale(previous.t), plot.y + plot.height);
                ctx.closePath();
                ctx.fill();
                ctx.restore();
            }
            ctx.beginPath();
            ctx.moveTo(xScale(previous.t), yScale(previous.b));
            ctx.lineTo(xScale(point.t), yScale(point.b));
            ctx.stroke();
        }

        const finalPoint = points[points.length - 1];
        const finalColor = finalPoint.m === 'working'
            ? colors.working
            : finalPoint.m === 'playing' ? colors.playing : colors.ink;
        ctx.fillStyle = finalColor;
        ctx.beginPath();
        ctx.arc(xScale(finalPoint.t), yScale(finalPoint.b), 4, 0, Math.PI * 2);
        ctx.fill();

        if (selectionStart && selectionEnd) {
            const startX = xScale(selectionStart.t);
            const endX = xScale(selectionEnd.t);
            const left = Math.min(startX, endX);
            const width = Math.abs(endX - startX);

            ctx.globalAlpha = 0.1;
            ctx.fillStyle = colors.baseline;
            ctx.fillRect(left, plot.y, width, plot.height);
            ctx.globalAlpha = 1;
            ctx.strokeStyle = colors.baseline;
            ctx.lineWidth = 1;
            [startX, endX].forEach(x => {
                ctx.beginPath();
                ctx.moveTo(x, plot.y);
                ctx.lineTo(x, plot.y + plot.height);
                ctx.stroke();
            });
            ctx.fillStyle = colors.baseline;
            [selectionStart, selectionEnd].forEach(point => {
                ctx.beginPath();
                ctx.arc(xScale(point.t), yScale(point.b), 4, 0, Math.PI * 2);
                ctx.fill();
            });
        }

        if (!selectionStart && hoverPoint) {
            const hovered = hoverPoint;
            const hoverX = xScale(hovered.t);
            const hoverY = yScale(hovered.b);
            ctx.strokeStyle = colors.body;
            ctx.lineWidth = 1;
            ctx.beginPath();
            ctx.moveTo(hoverX, plot.y);
            ctx.lineTo(hoverX, plot.y + plot.height);
            ctx.stroke();
            ctx.beginPath();
            ctx.moveTo(plot.x, hoverY);
            ctx.lineTo(plot.x + plot.width, hoverY);
            ctx.stroke();
            ctx.fillStyle = colors.ink;
            ctx.beginPath();
            ctx.arc(hoverX, hoverY, 4, 0, Math.PI * 2);
            ctx.fill();
        }
        ctx.restore();

        updateStatus(current);
        const difference = points[points.length - 1].b - points[0].b;
        viewChange.classList.remove('positive', 'negative');
        if (difference > 0) viewChange.classList.add('positive');
        if (difference < 0) viewChange.classList.add('negative');
        const percentage = calculatePercentage(points[0].b, points[points.length - 1].b);
        const displayedChange = `${difference > 0 ? '+' : ''}${formatAxisValue(difference, unit)}`;
        viewChange.textContent = `Visible change ${displayedChange}${percentage === null ? '' : ` (${formatPercentage(percentage)})`}`;
        chartSummary.textContent = `Visible balance: ${formatAxisValue(points[0].b, unit)} to ${formatAxisValue(points[points.length - 1].b, unit)} · Change ${displayedChange} (${formatClock(difference)}) · Scale ${unit}`;
        canvas.setAttribute('aria-label', `HabitReserve history. ${chartSummary.textContent}. Current balance ${formatClock(current.timeBank)}. Status ${statusLabel.textContent}.`);
        lastPlot = { points, plot, xScale, yScale, xStart, xEnd };
        updateTooltip();
        updateSelectionChange();
    }

    function updateTooltip() {
        if (selectionStart || !lastPlot || !hoverPoint) {
            tooltip.hidden = true;
            return;
        }
        const point = hoverPoint;
        const x = lastPlot.xScale(point.t);
        const y = lastPlot.yScale(point.b);
        tooltip.innerHTML = `<strong>${formatClock(point.b)}</strong><span>${new Date(point.t).toLocaleString()} · ${point.m === 'idle' ? 'Ready' : point.m}</span>`;
        tooltip.style.left = `${Math.max(72, Math.min(canvas.clientWidth - 72, x))}px`;
        tooltip.style.top = `${Math.max(62, y)}px`;
        tooltip.hidden = false;
    }

    function updateSelectionChange() {
        if (!lastPlot || !selectionStart || !selectionEnd) {
            selectionChange.hidden = true;
            return;
        }

        const percentage = calculatePercentage(selectionStart.b, selectionEnd.b);
        const difference = selectionEnd.b - selectionStart.b;
        const startX = lastPlot.xScale(selectionStart.t);
        const endX = lastPlot.xScale(selectionEnd.t);
        const centerX = (startX + endX) / 2;
        selectionChange.classList.remove('positive', 'negative');
        if (difference > 0) selectionChange.classList.add('positive');
        if (difference < 0) selectionChange.classList.add('negative');
        selectionChange.innerHTML = `<strong>${formatPercentage(percentage)}</strong><span>${formatClock(difference)}</span>`;
        selectionChange.style.left = `${Math.max(64, Math.min(canvas.clientWidth - 64, centerX))}px`;
        selectionChange.style.top = `${lastPlot.plot.y + 10}px`;
        selectionChange.hidden = false;
    }

    function getSelectionPoint(event) {
        if (!lastPlot) return null;
        const rect = canvas.getBoundingClientRect();
        const pointerX = event.clientX - rect.left;
        const pointerY = event.clientY - rect.top;
        const plot = lastPlot.plot;
        if (pointerY < plot.y || pointerY > plot.y + plot.height) return null;
        const clampedX = Math.max(plot.x, Math.min(plot.x + plot.width, pointerX));
        const progress = (clampedX - plot.x) / plot.width;
        const timestamp = lastPlot.xStart + (lastPlot.xEnd - lastPlot.xStart) * progress;
        if (timestamp < lastPlot.points[0].t || timestamp > lastPlot.points[lastPlot.points.length - 1].t) return null;
        return getValueAtTime(lastPlot.points, timestamp);
    }

    canvas.addEventListener('pointerdown', event => {
        const point = getSelectionPoint(event);
        if (!point) return;
        event.preventDefault();
        if (measureButton.getAttribute('aria-pressed') === 'true') {
            isSelecting = true;
            selectionStart = point;
            selectionEnd = point;
        } else {
            isPanning = true;
            panStartX = event.clientX;
            panStartWindow = { start: lastPlot.xStart, end: lastPlot.xEnd };
        }
        hoverPoint = null;
        tooltip.hidden = true;
        if (canvas.setPointerCapture) canvas.setPointerCapture(event.pointerId);
        drawChart();
    });

    canvas.addEventListener('pointermove', event => {
        if (!lastPlot) return;
        if (isSelecting) {
            const point = getSelectionPoint(event);
            if (point) selectionEnd = point;
            drawChart();
            return;
        }
        if (isPanning) {
            const span = panStartWindow.end - panStartWindow.start;
            const moved = (event.clientX - panStartX) / lastPlot.plot.width * span;
            const latestEnd = Date.now();
            const earliestStart = Math.min(history[0]?.t ?? latestEnd, latestEnd - span);
            const start = Math.max(earliestStart, Math.min(latestEnd - span, panStartWindow.start - moved));
            manualWindow = { start, end: start + span };
            drawChart();
            return;
        }
        hoverPoint = getSelectionPoint(event);
        drawChart();
    });

    function finishSelection(event) {
        if (!isSelecting && !isPanning) return;
        if (isSelecting) {
            const point = getSelectionPoint(event);
            if (point) selectionEnd = point;
        }
        isSelecting = false;
        isPanning = false;
        if (canvas.releasePointerCapture && canvas.hasPointerCapture && canvas.hasPointerCapture(event.pointerId)) {
            canvas.releasePointerCapture(event.pointerId);
        }
        drawChart();
    }

    canvas.addEventListener('pointerup', finishSelection);
    canvas.addEventListener('pointercancel', finishSelection);

    canvas.addEventListener('pointerleave', () => {
        if (isSelecting || isPanning) return;
        hoverPoint = null;
        tooltip.hidden = true;
        drawChart();
    });

    rangeButtons.forEach(button => {
        button.addEventListener('click', () => {
            selectedRange = button.dataset.range;
            manualWindow = null;
            rangeButtons.forEach(item => item.setAttribute('aria-pressed', String(item === button)));
            hoverPoint = null;
            selectionStart = null;
            selectionEnd = null;
            drawChart();
        });
    });

    canvas.addEventListener('wheel', event => {
        if (!lastPlot || event.ctrlKey) return;
        event.preventDefault();
        const currentSpan = lastPlot.xEnd - lastPlot.xStart;
        const earliest = history[0]?.t ?? Date.now();
        const maxSpan = Math.max(30 * RANGE_MS.day, Date.now() - earliest + 15 * 60 * 1000);
        const nextSpan = Math.max(60 * 1000, Math.min(maxSpan, currentSpan * (event.deltaY < 0 ? 0.8 : 1.25)));
        const rect = canvas.getBoundingClientRect();
        const fraction = Math.max(0, Math.min(1, (event.clientX - rect.left - lastPlot.plot.x) / lastPlot.plot.width));
        const anchor = lastPlot.xStart + fraction * currentSpan;
        const latestEnd = Date.now();
        const start = Math.max(Math.min(earliest, latestEnd - nextSpan),
            Math.min(latestEnd - nextSpan, anchor - fraction * nextSpan));
        manualWindow = { start, end: start + nextSpan };
        hoverPoint = null;
        selectionStart = null;
        selectionEnd = null;
        drawChart();
    }, { passive: false });

    unitSelect.addEventListener('change', () => {
        settings.unit = unitSelect.value;
        saveSettings();
        drawChart();
    });

    styleSelect.addEventListener('change', () => {
        settings.style = styleSelect.value;
        saveSettings();
        drawChart();
    });

    measureButton.addEventListener('click', () => {
        const enabled = measureButton.getAttribute('aria-pressed') !== 'true';
        measureButton.setAttribute('aria-pressed', String(enabled));
        selectionStart = null;
        selectionEnd = null;
        drawChart();
    });

    resetViewButton.addEventListener('click', () => {
        manualWindow = null;
        selectionStart = null;
        selectionEnd = null;
        drawChart();
    });

    document.addEventListener('keydown', event => {
        if (event.key === 'Escape' && selectionStart) {
            selectionStart = null;
            selectionEnd = null;
            isSelecting = false;
            drawChart();
        }
    });

    window.addEventListener('storage', event => {
        if ((event.key === STORAGE_KEY || event.key === GUEST_V2_KEY) && !signedIn) baseState = readState();
        if (event.key === HISTORY_KEY) history = readHistory();
        drawChart();
    });

    document.addEventListener('visibilitychange', () => {
        if (document.visibilityState === 'visible') {
            if (!signedIn) baseState = readState();
            if (!signedIn) history = readHistory();
            drawChart();
			syncFromServer();
        }
    });

	if (stateChannel) stateChannel.addEventListener('message', event => applyServerState(event.data));

    window.addEventListener('pagehide', () => {
        // The chart is a read-only view. Writing its cached copy here could
        // overwrite a newer Stop action from the timer page and resurrect a
        // running timer the next time the app is opened.
        if (liveInterval) clearInterval(liveInterval);
		if (serverSyncInterval) clearInterval(serverSyncInterval);
		if (stateChannel) stateChannel.close();
		if (eventSource) eventSource.close();
    });

    if ('ResizeObserver' in window) {
        new ResizeObserver(drawChart).observe(canvas);
    } else {
        window.addEventListener('resize', drawChart);
    }

    drawChart();
	syncFromServer();
	serverSyncInterval = setInterval(syncFromServer, 300000);
    liveInterval = setInterval(() => {
        if (document.visibilityState === 'visible') drawChart();
    }, 1000);
})();
