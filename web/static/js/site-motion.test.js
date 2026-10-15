const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const vm = require('node:vm');

const source = fs.readFileSync(path.join(__dirname, 'site-motion.js'), 'utf8');

function element(visible = true) {
    return {
        isConnected: true,
        style: { opacity: '', transform: '' },
        getClientRects: () => visible ? [{}] : [],
        getBoundingClientRect: () => ({ top: 20, bottom: 120, left: 20, right: 120 }),
    };
}

function harness(selectors = {}, reduced = false, loadedMotion = true) {
    const calls = [];
    const media = {
        matches: reduced,
        addEventListener(_name, listener) { this.change = listener; },
    };
    const motion = loadedMotion ? {
        stagger(step, { startDelay = 0 } = {}) { return index => startDelay + step * index; },
        animate(targets, keyframes, options) {
            const controls = {
                stopped: false,
                stop() { this.stopped = true; },
                then(done) { this.finish = done; },
            };
            calls.push({ targets, keyframes, options, controls });
            return controls;
        },
    } : undefined;
    const document = {
        readyState: 'complete', visibilityState: 'visible',
        listeners: {},
        addEventListener(name, listener) { this.listeners[name] = listener; },
        querySelector(selector) {
            if (selector in selectors) return selectors[selector][0] || null;
            if (selector === '.timer-card, .auth-card, .profile-empty') return null;
            return null;
        },
        querySelectorAll(selector) { return selectors[selector] || []; },
    };
    const window = { Motion: motion, innerHeight: 800, innerWidth: 1200, matchMedia: () => media };
    vm.runInNewContext(source, { document, window });
    return { calls, document, media, motion, api: window.HabitReserveMotion };
}

test('page entrance orders the heading before at most four visible cards', () => {
    const heading = element();
    const cards = [element(), element(), element(false), element(), element(), element()];
    const { calls } = harness({ '.charts-header': [heading], '.chart-card': cards });
    assert.equal(calls.length, 2);
    assert.equal(calls[0].targets, heading);
    assert.equal(calls[0].options.duration, 0.32);
    assert.equal(calls[1].targets.length, 4);
    assert.ok(!calls[1].targets.includes(cards[2]));
    assert.equal(calls[1].options.delay(0), 0.08);
    assert.equal(calls[1].options.delay(3), 0.26);
});

test('download page uses the shared heading and card entrance', () => {
    const heading = element();
    const card = element();
    const { calls } = harness({ '.download-header': [heading], '.download-card': [card] });
    assert.equal(calls.length, 2);
    assert.equal(calls[0].targets, heading);
    assert.equal(calls[1].targets, card);
    assert.equal(calls[1].options.delay(0), 0.08);
});

test('reduced motion and a missing bundle leave content untouched', () => {
    const item = element();
    const reduced = harness({}, true);
    reduced.api.revealItems([item]);
    assert.equal(reduced.calls.length, 0);
    const missing = harness({}, false, false);
    missing.api.revealItems([item]);
    assert.equal(missing.calls.length, 0);
    assert.equal(item.style.opacity, '');
});

test('interrupted dialog, reduced motion, and backgrounding restore resting styles', () => {
    const { api, calls, document, media } = harness();
    const panel = element();
    panel.style.opacity = '0.8';
    api.openDialog(panel);
    api.closeDialog(panel);
    assert.equal(calls[0].controls.stopped, true);
    assert.equal(panel.style.opacity, '0.8');
    api.openDialog(panel);
    media.matches = true;
    media.change();
    assert.equal(calls[1].controls.stopped, true);
    assert.equal(panel.style.opacity, '0.8');
    assert.equal(panel.style.transform, '');
    media.matches = false;
    api.openDialog(panel);
    document.visibilityState = 'hidden';
    document.listeners.visibilitychange();
    assert.equal(calls[2].controls.stopped, true);
    assert.equal(panel.style.opacity, '0.8');
});

test('list reveals animate only the first twelve in-viewport records', () => {
    const offscreen = element();
    offscreen.getBoundingClientRect = () => ({ top: 1000, bottom: 1100, left: 0, right: 100 });
    const detached = element();
    detached.isConnected = false;
    const items = Array.from({ length: 15 }, () => element());
    const { api, calls } = harness();
    api.revealItems([offscreen, detached, element(false), ...items]);
    assert.deepEqual(Array.from(calls[0].targets), items.slice(0, 12));
    assert.equal(calls[0].options.delay(11), 0.275);
    assert.equal(calls[0].keyframes.transform, undefined);
});

test('a new interaction settles an animated ancestor before animating its child', () => {
    const parent = element();
    const child = element();
    parent.contains = target => target === child;
    const { api, calls } = harness();
    api.openDialog(parent);
    parent.style.transform = 'translateY(5px)';
    api.modeChange(child);
    assert.equal(calls[0].controls.stopped, true);
    assert.equal(parent.style.transform, '');
    assert.equal(calls[1].targets, child);
});

test('a fast list load shares its parent entrance instead of interrupting it', () => {
    const parent = element();
    const row = element();
    parent.contains = target => target === row;
    const { api, calls } = harness();
    api.openDialog(parent);
    api.revealItems([row]);
    assert.equal(calls.length, 1);
    assert.equal(calls[0].controls.stopped, false);
    calls[0].controls.finish();
    api.revealItems([row]);
    assert.equal(calls.length, 2);
});

test('rapid reopen restores original styles and ignores an older completion', () => {
    const panel = element();
    panel.style.transform = 'translateX(-50%)';
    const { api, calls } = harness();
    api.openDialog(panel);
    panel.style.opacity = '0.3';
    api.openDialog(panel);
    assert.equal(calls[0].controls.stopped, true);
    panel.style.opacity = '0.6';
    calls[0].controls.finish();
    assert.equal(panel.style.opacity, '0.6');
    api.closeDialog(panel);
    assert.equal(panel.style.opacity, '');
    assert.equal(panel.style.transform, 'translateX(-50%)');
});

test('a failed animation restores content and a failed stop cannot block closing', () => {
    const { api, calls, motion } = harness();
    const panel = element();
    api.openDialog(panel);
    panel.style.opacity = '0.2';
    calls[0].controls.stop = () => { throw new Error('animation unavailable'); };
    assert.doesNotThrow(() => api.closeDialog(panel));
    assert.equal(panel.style.opacity, '');
    motion.animate = target => {
        target.style.opacity = '0';
        target.style.transform = 'translateY(8px)';
        throw new Error('animation unavailable');
    };
    assert.doesNotThrow(() => api.openDialog(panel));
    assert.equal(panel.style.opacity, '');
    assert.equal(panel.style.transform, '');
});

test('simultaneous batches stay below twenty targets and release their budget', () => {
    const { api, calls } = harness();
    api.revealItems(Array.from({ length: 12 }, () => element()));
    api.revealItems(Array.from({ length: 12 }, () => element()));
    assert.equal(calls[1].targets.length, 7);
    api.openDialog(element());
    assert.equal(calls.length, 2);
    calls[0].controls.finish();
    api.openDialog(element());
    assert.equal(calls.length, 3);
});

test('notifications preserve their centering and skip motion when reduced', () => {
    const toast = element();
    const { api, calls, media } = harness();
    api.showNotification(toast);
    assert.equal(calls[0].keyframes.transform, undefined);
    media.matches = true;
    media.change();
    api.showNotification(toast);
    assert.equal(calls.length, 1);
    assert.equal(toast.style.opacity, '');
});

test('completion flushes Motion final writes before restoring the CSS state', () => {
    const { api, calls, motion } = harness();
    const toast = element();
    motion.styleEffect = { flush(target) { target.style.opacity = '1'; } };
    api.showNotification(toast);
    calls[0].controls.finish();
    assert.equal(toast.style.opacity, '');
});
