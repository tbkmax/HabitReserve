(function () {
    'use strict';

    const motion = window.Motion;
    const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)');
    const activeByElement = new WeakMap();
    const activeAnimations = new Set();

    function canAnimate() {
        return Boolean(motion?.animate && motion?.stagger && !reducedMotion.matches && document.visibilityState !== 'hidden');
    }

    function isVisible(element) {
        return Boolean(element?.isConnected && element.getClientRects().length);
    }

    function isInViewport(element) {
        if (!isVisible(element)) return false;
        const bounds = element.getBoundingClientRect();
        return bounds.top < window.innerHeight && bounds.bottom > 0 &&
            bounds.left < window.innerWidth && bounds.right > 0;
    }

    function restore(record) {
        activeAnimations.delete(record);
        record.elements.forEach((element, index) => {
            if (activeByElement.get(element) !== record) return;
            activeByElement.delete(element);
            // Motion 14 queues its final style write for the next render step.
            // Flush it before restoring CSS, or a finished toast can reappear.
            motion.styleEffect?.flush?.(element);
            element.style.opacity = record.styles[index].opacity;
            element.style.transform = record.styles[index].transform;
        });
    }

    function stop(element) {
        const record = activeByElement.get(element);
        if (!record) return;
        try {
            record.controls.stop();
        } catch (_) {
            // Animation failures must never prevent a dialog from closing.
        } finally {
            restore(record);
        }
    }

    function run(elements, keyframes, options) {
        if (!canAnimate()) return;
        const targets = [...new Set(elements)].filter(isVisible);
        if (!targets.length) return;
        // A direct action takes priority over an entrance on its parent.
        // Settle related targets first so their translations never compound.
        Array.from(activeAnimations).forEach(record => {
            if (record.elements.some(active => targets.some(target =>
                active.contains?.(target) || target.contains?.(active)))) stop(record.elements[0]);
        });
        targets.forEach(stop);
        const activeCount = Array.from(activeAnimations).reduce((count, record) => count + record.elements.length, 0);
        targets.splice(Math.max(0, 19 - activeCount));
        if (!targets.length) return;
        const styles = targets.map(element => ({
            opacity: element.style.opacity,
            transform: element.style.transform,
        }));
        let controls;
        try {
            controls = motion.animate(targets.length === 1 ? targets[0] : targets, keyframes, options);
        } catch (_) {
            targets.forEach((element, index) => {
                element.style.opacity = styles[index].opacity;
                element.style.transform = styles[index].transform;
            });
            return;
        }
        const record = { controls, elements: targets, styles };
        targets.forEach(element => activeByElement.set(element, record));
        activeAnimations.add(record);
        controls.then(() => restore(record), () => restore(record));
    }

    function revealPage() {
        if (!canAnimate()) return;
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
            const headingVisible = isInViewport(heading);
            if (headingVisible) {
                run([heading], {
                    opacity: [0, 1],
                    transform: ['translateY(8px)', 'translateY(0px)'],
                }, { duration: 0.32, ease: 'easeOut' });
            }
            const cards = Array.from(document.querySelectorAll(plan[1])).filter(isInViewport).slice(0, 4);
            run(cards, {
                opacity: [0, 1],
                transform: ['translateY(10px)', 'translateY(0px)'],
            }, {
                duration: 0.42,
                delay: motion.stagger(0.06, { startDelay: headingVisible ? 0.08 : 0 }),
                ease: [0.22, 0.61, 0.36, 1],
            });
            return;
        }
        const primary = document.querySelector('.timer-card, .auth-card, .profile-empty');
        if (isInViewport(primary)) {
            run([primary], {
                opacity: [0, 1],
                transform: ['translateY(10px)', 'translateY(0px)'],
            }, { duration: 0.42, ease: [0.22, 0.61, 0.36, 1] });
        }
    }

    function revealItems(items) {
        if (!canAnimate()) return;
        // A fast initial fetch may finish during the page entrance. Its rows
        // already arrive with the parent; don't interrupt or double that reveal.
        const visibleItems = Array.from(items).filter(isInViewport).filter(item =>
            !Array.from(activeAnimations).some(record => record.elements.some(parent =>
                parent !== item && parent.contains?.(item)))).slice(0, 12);
        run(visibleItems, { opacity: [0, 1] }, {
            duration: 0.28,
            delay: motion.stagger(0.025),
            ease: 'easeOut',
        });
    }

    function modeChange(indicator) {
        run([indicator], {
            opacity: [0.45, 1],
            transform: ['translateY(4px)', 'translateY(0px)'],
        }, { duration: 0.3, ease: [0.22, 0.61, 0.36, 1] });
    }

    function openDialog(panel) {
        run([panel], {
            opacity: [0, 1],
            transform: ['translateY(8px)', 'translateY(0px)'],
        }, { duration: 0.28, ease: [0.22, 0.61, 0.36, 1] });
    }

    function closeDialog(panel) {
        if (panel) stop(panel);
    }

    function showNotification(notification) {
        // Keep the toast's CSS centering transform and its text stationary.
        run([notification], { opacity: [0.45, 1] }, { duration: 0.18, ease: 'easeOut' });
    }

    function stopAll() {
        Array.from(activeAnimations).forEach(record => stop(record.elements[0]));
    }

    reducedMotion.addEventListener('change', () => {
        if (reducedMotion.matches) stopAll();
    });
    document.addEventListener('visibilitychange', () => {
        if (document.visibilityState === 'hidden') stopAll();
    });

    window.HabitReserveMotion = { closeDialog, modeChange, openDialog, revealItems, showNotification };
    if (document.readyState === 'loading') {
        document.addEventListener('DOMContentLoaded', revealPage, { once: true });
    } else {
        revealPage();
    }
})();
