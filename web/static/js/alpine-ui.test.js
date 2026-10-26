const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const vm = require('node:vm');

const source = fs.readFileSync(path.join(__dirname, 'alpine-ui.js'), 'utf8');

function element(visible = true) {
    const classes = new Set();
    const styles = new Map();
    const listeners = new Map();
    return {
        isConnected: true,
        classes,
        styles,
        classList: { add: name => classes.add(name), remove: name => classes.delete(name) },
        style: { setProperty: (name, value) => styles.set(name, value), removeProperty: name => styles.delete(name) },
        addEventListener: (name, listener) => listeners.set(name, listener),
        removeEventListener: name => listeners.delete(name),
        finish() { listeners.get('animationend')?.({target: this}); },
        getClientRects: () => visible ? [{}] : [],
        getBoundingClientRect: () => ({top: 20, bottom: 120, left: 20, right: 120}),
        contains: () => false,
    };
}

function boot(selectors = {}, reduced = false) {
    const listeners = new Map();
    const factories = new Map();
    const stores = new Map();
    const media = {matches: reduced, addEventListener(_name, listener) { this.change = listener; }};
    const document = {
        visibilityState: 'visible',
        addEventListener: (name, listener) => listeners.set(name, listener),
        querySelector: selector => selectors[selector]?.[0] || null,
        querySelectorAll: selector => selectors[selector] || [],
        fire: name => listeners.get(name)?.(),
    };
    const Alpine = {
        store(name, value) { if (arguments.length > 1) stores.set(name, value); return stores.get(name); },
        data: (name, factory) => factories.set(name, factory),
        nextTick: callback => callback(),
    };
    const window = {Alpine, matchMedia: () => media, innerHeight: 800, innerWidth: 1200};
    vm.runInNewContext(source, {window, document});
    document.fire('alpine:init');
    document.fire('alpine:initialized');
    return {window, document, media, factories, stores};
}

test('Alpine registers shared UI components and stages only visible page content', () => {
    const heading = element();
    const cards = [element(), element(false), element(), element(), element(), element()];
    const {factories, stores} = boot({'.charts-header': [heading], '.chart-card': cards});
    assert.ok(factories.has('accountMenu'));
    assert.ok(factories.has('timerUi'));
    assert.ok(factories.has('publicDialog'));
    assert.ok(stores.has('feedback'));
    assert.ok(heading.classes.has('alpine-page-heading'));
    assert.equal(cards.filter(card => card.classes.has('alpine-page-card')).length, 4);
    assert.ok(!cards[1].classes.has('alpine-page-card'));
    assert.equal(cards[2].styles.get('--alpine-motion-delay'), '165ms');
});

test('reduced motion and backgrounding cancel presentation without hiding content', () => {
    const item = element();
    const {document, media, stores} = boot({}, false);
    const feedback = stores.get('feedback');
    feedback.revealItems([item]);
    assert.ok(item.classes.has('alpine-list-item'));
    media.matches = true;
    media.change();
    assert.ok(!item.classes.has('alpine-list-item'));
    feedback.revealItems([item]);
    assert.ok(!item.classes.has('alpine-list-item'));
    media.matches = false;
    feedback.modeChange(item);
    document.visibilityState = 'hidden';
    document.fire('visibilitychange');
    assert.ok(!item.classes.has('alpine-mode-change'));
});

test('repeated timer changes settle the old animation and clear after completion', () => {
    const indicator = element();
    const {factories, stores} = boot();
    const timer = factories.get('timerUi')();
    timer.$refs = {modeIndicator: indicator};
    timer.renderTimer({balance: '00:01:00', activityTime: '00:01:00', activityLabel: 'Working Time',
        activityMode: 'working', mode: 'working', modeText: 'WORKING', inDebt: false,
        resetDisabled: false, controlsDisabled: false, announce: true});
    assert.equal(timer.mode, 'working');
    assert.ok(indicator.classes.has('alpine-mode-change'));
    stores.get('feedback').modeChange(indicator);
    indicator.finish();
    assert.ok(!indicator.classes.has('alpine-mode-change'));
    assert.equal(indicator.styles.size, 0);
});

test('timer rolls only changed digits and pulses colons on each visible tick', () => {
    const {factories} = boot();
    const timer = factories.get('timerUi')();
    const view = (balance, activityTime, mode = 'working') => ({balance, activityTime,
        activityLabel: 'Working Time', activityMode: 'working', mode, modeText: 'WORKING',
        inDebt: false, resetDisabled: false, controlsDisabled: false, announce: false});
    timer.renderTimer(view('00:00:08', '00:00:08'));
    assert.equal(timer.balanceGlyphs[7].className, 'timer-glyph timer-digit');
    const unchanged = timer.balanceGlyphs[6];
    timer.renderTimer(view('00:00:09', '00:00:09'));
    assert.equal(timer.balanceGlyphs[6], unchanged);
    assert.equal(timer.balanceGlyphs[7].previous, '8');
    assert.match(timer.balanceGlyphs[7].className, /rolling-up/);
    assert.equal(timer.balanceBeat, 'beat-off');
    assert.equal(timer.activityBeat, 'beat-off');
    timer.renderTimer(view('00:00:09', '00:00:09'));
    assert.equal(timer.balanceBeat, 'beat-off');
    timer.renderTimer(view('00:00:10', '00:00:10'));
    assert.equal(timer.balanceGlyphs[6].previous, '0');
    assert.equal(timer.balanceGlyphs[7].previous, '9');
    assert.equal(timer.balanceBeat, 'beat-on');
    assert.equal(timer.balanceAccessible, 'Current HabitReserve: 00:00:10');
});

test('timer rolls downward in play mode and updates immediately with reduced motion', () => {
    const {factories, media, document} = boot();
    const timer = factories.get('timerUi')();
    const view = balance => ({balance, activityTime: '00:00:00', activityLabel: 'Playing Time',
        activityMode: 'playing', mode: 'playing', modeText: 'PLAYING', inDebt: false,
        resetDisabled: false, controlsDisabled: false, announce: false});
    timer.renderTimer(view('00:00:10'));
    timer.renderTimer(view('00:00:09'));
    assert.match(timer.balanceGlyphs[7].className, /rolling-down/);
    media.matches = true;
    timer.renderTimer(view('00:00:08'));
    assert.equal(timer.balanceGlyphs[7].previous, '');
    assert.doesNotMatch(timer.balanceGlyphs[7].className, /rolling-/);
    media.matches = false;
    document.visibilityState = 'hidden';
    timer.renderTimer(view('00:00:07'));
    assert.doesNotMatch(timer.balanceGlyphs[7].className, /rolling-/);
});

test('dialog cleanup is immediate even when an entrance is interrupted', () => {
    const panel = element();
    const {stores} = boot();
    const feedback = stores.get('feedback');
    feedback.openDialog(panel);
    assert.ok(panel.classes.has('alpine-dialog-open'));
    feedback.closeDialog(panel);
    assert.ok(!panel.classes.has('alpine-dialog-open'));
});

test('Escape restores account focus only while its menu is open', () => {
    const {factories} = boot();
    const menu = factories.get('accountMenu')();
    let focused = false;
    menu.$refs = {trigger: {focus() { focused = true; }}};
    menu.close();
    assert.equal(focused, false);
    menu.open = true;
    menu.close();
    assert.equal(menu.open, false);
    assert.equal(focused, true);
});

test('Alpine interaction controller owns pointer and keyboard button states', () => {
    const {factories} = boot();
    const handlers = new Map();
    const root = {
        addEventListener(name, handler) { handlers.set(name, [...(handlers.get(name) || []), handler]); },
        contains: () => true,
    };
    const fire = (name, event) => handlers.get(name).forEach(handler => handler(event));
    const button = element();
    button.closest = () => button;
    button.matches = () => false;
    const controller = factories.get('interactionMotion')();
    controller.$el = root;
    controller.init();
    fire('pointerover', {target: button});
    assert.ok(button.classes.has('alpine-interacting'));
    fire('pointerdown', {target: button});
    assert.ok(button.classes.has('alpine-pressed'));
    fire('pointerup', {target: button});
    assert.ok(!button.classes.has('alpine-pressed'));
    fire('pointerout', {target: button, relatedTarget: null});
    assert.ok(!button.classes.has('alpine-interacting'));
    fire('focusin', {target: button});
    assert.ok(button.classes.has('alpine-interacting'));
    fire('keydown', {target: button, key: 'Enter'});
    assert.ok(button.classes.has('alpine-pressed'));
    fire('keyup', {target: button, key: 'Enter'});
    assert.ok(!button.classes.has('alpine-pressed'));
});
