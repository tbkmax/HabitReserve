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
    return { calls, document, media, api: window.HabitReserveMotion };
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
