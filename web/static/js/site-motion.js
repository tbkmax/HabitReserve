(function () {
    'use strict';

    const motion = window.Motion;
    const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)');

    function canAnimate() {
        return motion && typeof motion.animate === 'function' && !reducedMotion.matches;
    }

    function revealPage() {
        if (!canAnimate()) return;
        const sections = document.querySelectorAll(
            '.timer-card, .charts-header, .chart-card, .friends-header, .friend-search, ' +
            '.updates-header, .updates-summary, .leaderboard-header, .ranking-controls, ' +
            '.settings-header, .auth-card, .profile-empty'
        );
        if (!sections.length) return;
        motion.animate(sections, {
            opacity: [0, 1],
            transform: ['translateY(10px)', 'translateY(0px)'],
        }, {
            duration: 0.42,
            delay: motion.stagger(0.06),
            ease: [0.22, 0.61, 0.36, 1],
        });
    }

    function revealItems(items) {
        if (!canAnimate()) return;
        const visibleItems = Array.from(items).slice(0, 12);
        if (!visibleItems.length) return;
        motion.animate(visibleItems, { opacity: [0, 1] }, {
            duration: 0.28,
            delay: motion.stagger(0.025),
            ease: 'easeOut',
        });
    }

    function modeChange(indicator) {
        if (!canAnimate()) return;
        motion.animate(indicator, {
            opacity: [0.45, 1],
            transform: ['translateY(4px)', 'translateY(0px)'],
        }, {
            duration: 0.3,
            ease: [0.22, 0.61, 0.36, 1],
        });
    }

    function openDialog(panel) {
        if (!canAnimate()) return;
        motion.animate(panel, {
            opacity: [0, 1],
            transform: ['translateY(8px)', 'translateY(0px)'],
        }, {
            duration: 0.28,
            ease: [0.22, 0.61, 0.36, 1],
        });
    }

    window.HabitReserveMotion = { modeChange, openDialog, revealItems };
    if (document.readyState === 'loading') {
        document.addEventListener('DOMContentLoaded', revealPage, { once: true });
    } else {
        revealPage();
    }
})();
