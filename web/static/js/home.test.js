const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const vm = require('node:vm');

const source = fs.readFileSync(path.join(__dirname, 'home.js'), 'utf8');
const epoch = Date.parse('2026-01-01T00:00:00Z');

function deferred() {
    let resolve;
    const promise = new Promise(done => { resolve = done; });
    return { promise, resolve };
}

function timerHarness(api) {
    let now = epoch;
    const elements = new Map();
    const intervals = new Map();
    let nextInterval = 1;
    const storage = new Map();
    const node = () => ({
        textContent: '', disabled: false, clientWidth: 200, scrollWidth: 200,
        style: { removeProperty() {}, fontSize: '' },
        classList: { add() {}, remove() {} },
        listeners: {},
        setAttribute() {},
        addEventListener(name, callback) { this.listeners[name] = callback; },
        click() { return this.listeners.click(); },
    });
    const document = {
        visibilityState: 'visible', title: '', fonts: { ready: Promise.resolve() },
        getElementById(id) {
            if (!elements.has(id)) elements.set(id, node());
            return elements.get(id);
        },
        addEventListener() {},
    };
    class ClockDate extends Date {
        constructor(...args) { super(...(args.length ? args : [now])); }
        static now() { return now; }
    }
    const window = { TimeBankAuth: { api }, addEventListener() {} };
    const context = {
        Date: ClockDate, document, window,
        localStorage: {
            getItem(key) { return storage.get(key) ?? null; },
            setItem(key, value) { storage.set(key, value); },
        },
        setInterval(callback, delay) {
            const id = nextInterval++;
            intervals.set(id, { callback, delay });
            return id;
        },
        clearInterval(id) { intervals.delete(id); },
        setTimeout() { return 1; }, clearTimeout() {},
        getComputedStyle() { return { fontSize: '60px' }; },
        console: { log() {} },
    };
    vm.runInNewContext(source, context);
    return {
        click(id) { return document.getElementById(id).click(); },
        text(id) { return document.getElementById(id).textContent; },
        advance(ms) { now += ms; },
        tick() {
            for (const { callback, delay } of [...intervals.values()]) {
                if (delay === 1000) callback();
            }
        },
    };
}

function state(mode, version) {
    return {
        balance_seconds: 0,
        mode,
        activity_mode: mode === 'idle' ? null : mode,
        activity_elapsed_seconds: 0,
        anchor_at: new Date(epoch).toISOString(),
        server_now: new Date(epoch).toISOString(),
        version,
    };
}

for (const [button, mode, expected] of [
    ['btnWork', 'working', '00:00:08'],
    ['btnPlay', 'playing', '-00:00:08'],
]) {
    test(`${mode} survives delayed action response`, async () => {
        const initial = deferred();
        const action = deferred();
        let posted;
        const app = timerHarness((_, options = {}) => {
            if (options.method === 'POST') {
                posted = JSON.parse(options.body);
                return action.promise;
            }
            return initial.promise;
        });
        initial.resolve({ ok: true, json: async () => ({ time_bank: state('idle', 0) }) });
        await new Promise(resolve => setImmediate(resolve));
        app.click(button);
        app.advance(6000);
        assert.equal(posted.action, mode === 'working' ? 'work' : 'play');
        assert.equal(Date.parse(posted.client_action_at), epoch);
        app.tick();
        assert.equal(app.text('timeDisplay'), mode === 'working' ? '00:00:06' : '-00:00:06');

        app.advance(2000);
        app.tick();
        action.resolve({ ok: true, json: async () => ({ time_bank: state(mode, 1) }) });
        await new Promise(resolve => setImmediate(resolve));
        assert.equal(app.text('timeDisplay'), expected);
        app.advance(3000);
        app.tick();
        assert.equal(app.text('timeDisplay'), mode === 'working' ? '00:00:11' : '-00:00:11');
    });
}

test('guest timer settles real elapsed time when a browser tick is delayed', async () => {
    const app = timerHarness(async () => ({ status: 401 }));
    await new Promise(resolve => setImmediate(resolve));
    app.click('btnWork');
    app.advance(5600);
    app.tick();
    assert.equal(app.text('timeDisplay'), '00:00:05');
    app.advance(800);
    app.click('btnStop');
    assert.equal(app.text('timeDisplay'), '00:00:06');
    app.advance(5000);
    app.tick();
    assert.equal(app.text('timeDisplay'), '00:00:06');
});

test('start and stop during initial sync queue without an uncalibrated timestamp', async () => {
    const initial = deferred();
    const first = deferred();
    const second = deferred();
    const posted = [];
    const app = timerHarness((_, options = {}) => {
        if (options.method !== 'POST') return initial.promise;
        posted.push(JSON.parse(options.body));
        return posted.length === 1 ? first.promise : second.promise;
    });
    app.click('btnWork');
    app.advance(3000);
    app.click('btnStop');
    assert.equal(app.text('timeDisplay'), '00:00:03');
    app.advance(3000);
    initial.resolve({ ok: true, json: async () => ({ time_bank: state('idle', 0) }) });
    await new Promise(resolve => setImmediate(resolve));
    first.resolve({ ok: true, json: async () => ({ time_bank: state('working', 1) }) });
    await new Promise(resolve => setImmediate(resolve));
    assert.deepEqual(posted.map(item => [item.action, item.client_action_at]), [
        ['work', undefined], ['stop', undefined],
    ]);
    second.resolve({ ok: true, json: async () => ({
        time_bank: { ...state('idle', 2), balance_seconds: 3 },
    }) });
    await new Promise(resolve => setImmediate(resolve));
    assert.equal(app.text('timeDisplay'), '00:00:03');
});

for (const [button, action, mode, balance] of [
    ['btnWork', 'work', 'working', '00:00:05'],
    ['btnPlay', 'play', 'playing', '-00:00:05'],
]) test(`signed-in ${action} corrects a six-second server clock lead`, async () => {
    const posted = [];
    const serverTime = milliseconds => new Date(milliseconds + 6000).toISOString();
    const app = timerHarness(async (_, options = {}) => {
        if (options.method !== 'POST') return { ok: true, json: async () => ({
            time_bank: { ...state('idle', 0),
                anchor_at: serverTime(epoch), server_now: serverTime(epoch) },
        }) };
        const body = JSON.parse(options.body);
        posted.push(body);
        if (body.action === action) return { ok: true, json: async () => ({
            time_bank: { ...state(mode, 1),
                anchor_at: serverTime(epoch), server_now: serverTime(epoch) },
        }) };
        return { ok: true, json: async () => ({
            time_bank: { ...state('idle', 2), balance_seconds: action === 'work' ? 5 : -5,
                activity_mode: mode, activity_elapsed_seconds: 5,
                anchor_at: serverTime(epoch + 5600), server_now: serverTime(epoch + 5600) },
        }) };
    });
    await new Promise(resolve => setImmediate(resolve));

    await app.click(button);
    assert.equal(posted[0].action, action);
    assert.equal(Date.parse(posted[0].client_action_at), epoch + 6000);
    assert.equal(app.text('activityTimeDisplay'), '00:00:00');
    app.advance(5600);
    app.tick();
    assert.equal(app.text('activityTimeDisplay'), '00:00:05');
    await app.click('btnStop');
    assert.equal(Date.parse(posted[1].client_action_at), epoch + 11600);
    assert.equal(app.text('activityTimeDisplay'), '00:00:05');
    assert.equal(app.text('timeDisplay'), balance);
});
