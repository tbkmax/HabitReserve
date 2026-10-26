(function () {
    'use strict';

    const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)');
    const active = new Map();

    function visible(element) {
        return Boolean(element?.isConnected && element.getClientRects().length);
    }

    function inViewport(element) {
        if (!visible(element)) return false;
        const box = element.getBoundingClientRect();
        return box.top < window.innerHeight && box.bottom > 0 && box.left < window.innerWidth && box.right > 0;
    }

    function settle(element) {
        const cleanup = active.get(element);
        if (cleanup) cleanup();
    }

    function animate(element, className, delay = 0) {
        if (!visible(element) || reducedMotion.matches || document.visibilityState === 'hidden') return;
        settle(element);
        const ancestor = [...active.keys()].find(node => node !== element && node.contains?.(element));
        if (ancestor) settle(ancestor);
        const cleanup = () => {
            element.classList.remove(className);
            element.style.removeProperty('--alpine-motion-delay');
            element.removeEventListener('animationend', onEnd);
            active.delete(element);
        };
        const onEnd = event => { if (event.target === element) cleanup(); };
        active.set(element, cleanup);
        element.style.setProperty('--alpine-motion-delay', `${delay}ms`);
        element.classList.add(className);
        element.addEventListener('animationend', onEnd);
    }

    function revealPage() {
        const plans = [
            ['.charts-header', '.chart-card'],
            ['.friends-header', '.friend-search'],
            ['.updates-header', '.updates-summary'],
            ['.leaderboard-header', '.ranking-controls, .leaderboard-table-wrap'],
            ['.download-header', '.download-card'],
            ['.settings-header', '.settings-layout > .settings-card'],
        ];
        const plan = plans.find(([selector]) => document.querySelector(selector));
        if (plan) {
            const heading = document.querySelector(plan[0]);
            const headingVisible = inViewport(heading);
            if (headingVisible) animate(heading, 'alpine-page-heading');
            [...document.querySelectorAll(plan[1])].filter(inViewport).slice(0, 4)
                .forEach((card, index) => animate(card, 'alpine-page-card', (headingVisible ? 100 : 0) + index * 65));
            return;
        }
        const primary = document.querySelector('.timer-card, .auth-card, .profile-empty');
        if (inViewport(primary)) animate(primary, 'alpine-page-card');
    }

    function revealItems(items) {
        let count = 0;
        for (const item of items) {
            if (count >= 12) break;
            if (!inViewport(item) || [...active.keys()].some(parent => parent !== item && parent.contains?.(item))) continue;
            animate(item, 'alpine-list-item', count * 30);
            count++;
        }
    }

    const feedback = {
        revealPage,
        revealItems,
        modeChange(indicator) { animate(indicator, 'alpine-mode-change'); },
        openDialog(panel) { animate(panel, 'alpine-dialog-open'); },
        closeDialog(panel) { if (panel) settle(panel); },
        showNotification(notification) { animate(notification, 'alpine-toast-in'); },
    };

    const store = () => window.Alpine?.store?.('feedback');

    function timerGlyphs(value, previous = [], direction = 'up', animateChange = false, revision = 0) {
        const sameShape = value.length === previous.length;
        return [...value].map((character, index) => {
            const old = previous[index];
            if (old?.current === character) return old;
            const isDigit = /\d/.test(character);
            const rolling = animateChange && sameShape && isDigit && /\d/.test(old?.current || '');
            const kind = character === ':' ? 'timer-colon' : isDigit ? 'timer-digit' : 'timer-sign';
            return {
                key: `${index}-${revision}`,
                current: character,
                previous: rolling ? old.current : '',
                className: `timer-glyph ${kind}${rolling ? ` rolling-${direction}` : ''}`,
            };
        });
    }

    document.addEventListener('alpine:init', () => {
        window.Alpine.store('feedback', feedback);
        window.Alpine.data('accountMenu', () => ({
            open: false,
            toggle() { this.open = !this.open; },
            dismiss() { this.open = false; },
            close() {
                if (!this.open) return;
                this.open = false;
                this.$refs.trigger.focus();
            },
            async logout() {
                this.$refs.logout.disabled = true;
                try { await window.TimeBankAuth.api('/api/logout', { method: 'POST' }); }
                finally { window.location.assign('/'); }
            },
        }));
        window.Alpine.data('timerUi', () => ({
            balance: '00:00:00',
            activityTime: '00:00:00',
            balanceGlyphs: timerGlyphs('00:00:00'),
            activityGlyphs: timerGlyphs('00:00:00'),
            balanceBeat: 'beat-on',
            activityBeat: 'beat-on',
            glyphRevision: 0,
            hasRendered: false,
            fallbackVisible: false,
            activityLabel: 'Activity Time',
            activityMode: 'idle',
            mode: 'idle',
            modeText: 'READY',
            inDebt: false,
            resetDisabled: true,
            controlsDisabled: false,
            renderTimer(view) {
                const canAnimate = this.hasRendered && !reducedMotion.matches && document.visibilityState !== 'hidden';
                if (this.balance !== view.balance) {
                    this.balanceGlyphs = timerGlyphs(view.balance, this.balanceGlyphs,
                        view.mode === 'playing' ? 'down' : 'up', canAnimate, ++this.glyphRevision);
                    this.balanceBeat = !this.hasRendered || view.mode === 'idle' ? 'beat-on' :
                        this.balanceBeat === 'beat-on' ? 'beat-off' : 'beat-on';
                } else if (view.mode === 'idle') this.balanceBeat = 'beat-on';
                if (this.activityTime !== view.activityTime) {
                    this.activityGlyphs = timerGlyphs(view.activityTime, this.activityGlyphs,
                        'up', canAnimate, ++this.glyphRevision);
                    this.activityBeat = !this.hasRendered || view.activityMode === 'idle' ? 'beat-on' :
                        this.activityBeat === 'beat-on' ? 'beat-off' : 'beat-on';
                } else if (view.activityMode === 'idle') this.activityBeat = 'beat-on';
                this.balance = view.balance;
                this.activityTime = view.activityTime;
                this.activityLabel = view.activityLabel;
                this.activityMode = view.activityMode;
                this.mode = view.mode;
                this.modeText = view.modeText;
                this.inDebt = view.inDebt;
                this.resetDisabled = view.resetDisabled;
                this.controlsDisabled = view.controlsDisabled;
                this.hasRendered = true;
                if (view.announce) window.Alpine.nextTick(() => feedback.modeChange(this.$refs.modeIndicator));
            },
            get balanceAccessible() { return `Current HabitReserve: ${this.balance}`; },
            get balanceDisplayClass() { return `${this.inDebt ? 'negative ' : ''}${this.balanceBeat}`; },
            get activityAccessible() { return `${this.activityLabel}: ${this.activityTime}`; },
            get resetLabel() {
                return this.activityMode === 'idle' ? 'No activity time to reset' :
                    `Undo ${this.activityLabel.toLowerCase()} and reset its time`;
            },
        }));
        window.Alpine.data('publicDialog', () => ({
            visible: false,
            show() {
                this.visible = true;
                window.Alpine.nextTick(() => feedback.openDialog(this.$el.querySelector('.dm-panel')));
            },
            hide() {
                feedback.closeDialog(this.$el.querySelector('.dm-panel'));
                this.visible = false;
            },
        }));
        window.Alpine.data('interactionMotion', () => ({
            init() {
                const root = this.$el;
                const control = target => target?.closest?.('button, a');
                const activate = event => {
                    const node = control(event.target);
                    if (node && root.contains(node)) node.classList.add('alpine-interacting');
                };
                const deactivate = event => {
                    const node = control(event.target);
                    if (node && root.contains(node) && !node.contains(event.relatedTarget) && !node.matches(':focus-visible')) node.classList.remove('alpine-interacting');
                };
                const press = event => {
                    const node = control(event.target);
                    if (node && root.contains(node) && !node.disabled) node.classList.add('alpine-pressed');
                };
                const release = event => control(event.target)?.classList.remove('alpine-pressed');
                root.addEventListener('pointerover', activate);
                root.addEventListener('pointerout', deactivate);
                root.addEventListener('focusin', activate);
                root.addEventListener('focusout', deactivate);
                root.addEventListener('pointerdown', press);
                root.addEventListener('pointerup', release);
                root.addEventListener('pointercancel', release);
                root.addEventListener('pointerout', release);
                root.addEventListener('keydown', event => { if (event.key === 'Enter' || event.key === ' ') press(event); });
                root.addEventListener('keyup', event => { if (event.key === 'Enter' || event.key === ' ') release(event); });
            },
        }));
    });

    document.addEventListener('alpine:initialized', () => store()?.revealPage(), { once: true });
    reducedMotion.addEventListener('change', () => {
        if (reducedMotion.matches) [...active.values()].forEach(cleanup => cleanup());
    });
    document.addEventListener('visibilitychange', () => {
        if (document.visibilityState === 'hidden') [...active.values()].forEach(cleanup => cleanup());
    });
})();
