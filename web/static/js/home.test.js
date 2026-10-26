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

function timerHarness(api, motion) {
    let now = epoch;
    let mono = 0;
    const elements = new Map();
    const intervals = new Map();
    let nextInterval = 1;
    const storage = new Map();
    let storageWrites = 0;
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
    const window = { TimeBankAuth: { api }, Alpine: {store: () => motion}, performance: { now: () => mono }, addEventListener() {} };
    const context = {
        Date: ClockDate, document, window,
        localStorage: {
            getItem(key) { return storage.get(key) ?? null; },
            setItem(key, value) { storage.set(key, value); storageWrites++; },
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
        advance(ms) { now += ms; mono += ms; },
        shiftWall(ms) { now += ms; },
        storageWrites() { return storageWrites; },
        stored(key) { return storage.get(key); },
        tick() {
            for (const { callback, delay } of [...intervals.values()]) {
                if (delay === 1000) callback();
            }
        },
    };
}

function stateV2(mode, version, boundaryAt, balanceMs = 0, activityMs = 0) {
    return {
        balance_ms_at_boundary: balanceMs,
        activity_ms_at_boundary: activityMs,
        mode,
        activity_mode: mode === 'idle' ? 'working' : mode,
        boundary_at: new Date(boundaryAt).toISOString(),
        sampled_at: new Date(boundaryAt).toISOString(),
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
        initial.resolve({ ok: true, json: async () => ({ time_bank: stateV2('idle', 0, epoch) }) });
        await new Promise(resolve => setImmediate(resolve));
        app.click(button);
        app.advance(6000);
        assert.equal(posted.action, mode === 'working' ? 'work' : 'play');
        assert.equal(Date.parse(posted.client_action_at), epoch);
        app.tick();
        assert.equal(app.text('timeDisplay'), mode === 'working' ? '00:00:06' : '-00:00:06');

        app.advance(2000);
        app.tick();
        action.resolve({ ok: true, json: async () => ({
            action_id: posted.action_id, clamped: false,
            time_bank: stateV2(mode, 1, epoch),
        }) });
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

test('timer motion runs on mode changes, not on every repaint', async () => {
    let modeChanges = 0;
    const app = timerHarness(async () => ({ status: 401 }), {
        modeChange() { modeChanges++; },
    });
    await new Promise(resolve => setImmediate(resolve));
    app.click('btnWork');
    assert.equal(modeChanges, 1);
    app.advance(3000);
    app.tick();
    app.tick();
    assert.equal(modeChanges, 1);
    app.click('btnStop');
    assert.equal(modeChanges, 2);
});

test('signed-in mode motion waits for confirmation and ignores hydration and ticks', async () => {
    const acknowledgement = deferred();
    let posted;
    let modeChanges = 0;
    const app = timerHarness(async (_, options = {}) => {
        if (options.method === 'POST') {
            posted = JSON.parse(options.body);
            return acknowledgement.promise;
        }
        return { ok: true, json: async () => ({ time_bank: stateV2('working', 1, epoch) }) };
    }, { modeChange() { modeChanges++; } });
    await new Promise(resolve => setImmediate(resolve));
    assert.equal(modeChanges, 0);
    const action = app.click('btnStop');
    assert.equal(modeChanges, 0);
    acknowledgement.resolve({ ok: true, json: async () => ({
        action_id: posted.action_id, time_bank: stateV2('idle', 2, epoch),
    }) });
    await action;
    assert.equal(modeChanges, 1);
    app.tick();
    app.tick();
    assert.equal(modeChanges, 1);
});

test('a rejected optimistic mode change does not animate its rollback', async () => {
    let modeChanges = 0;
    const app = timerHarness(async (_, options = {}) => options.method === 'POST'
        ? { ok: false, status: 409 }
        : { ok: true, json: async () => ({ time_bank: stateV2('idle', 1, epoch) }) },
    { modeChange() { modeChanges++; } });
    await new Promise(resolve => setImmediate(resolve));
    await app.click('btnWork');
    assert.equal(modeChanges, 0);
});

test('guest V2 storage changes on actions, not repaints', async () => {
    const app = timerHarness(async () => ({ status: 401 }));
    await new Promise(resolve => setImmediate(resolve));
    app.click('btnWork');
    const writesAfterStart = app.storageWrites();
    app.advance(5100);
    app.tick();
    assert.equal(app.storageWrites(), writesAfterStart);
    const snapshot = JSON.parse(app.stored('timeBankGuestData_v2'));
    assert.equal(snapshot.mode, 'working');
    assert.equal(snapshot.balance_ms_at_boundary, 0);
    app.click('btnStop');
    const stopped = JSON.parse(app.stored('timeBankGuestData_v2'));
    assert.equal(stopped.balance_ms_at_boundary, 5100);
    assert.equal(stopped.mode, 'idle');
});

test('failed initial account check does not create a guest timer', async () => {
    const app = timerHarness(async () => { throw new Error('offline'); });
    await new Promise(resolve => setImmediate(resolve));
    app.click('btnWork');
    app.advance(3000);
    app.tick();
    assert.equal(app.text('modeLabel'), 'RECONNECTING');
    assert.equal(app.stored('timeBankGuestData_v2'), undefined);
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
    initial.resolve({ ok: true, json: async () => ({ time_bank: stateV2('idle', 0, epoch + 6000) }) });
    await new Promise(resolve => setImmediate(resolve));
    first.resolve({ ok: true, json: async () => ({
        action_id: posted[0].action_id, clamped: false,
        time_bank: stateV2('working', 1, epoch + 6000),
    }) });
    await new Promise(resolve => setImmediate(resolve));
    assert.deepEqual(posted.map(item => [item.action, item.client_action_at]), [
        ['work', undefined], ['stop', undefined],
    ]);
    second.resolve({ ok: true, json: async () => ({
        action_id: posted[1].action_id, clamped: false,
        time_bank: stateV2('idle', 2, epoch + 6000, 0, 0),
    }) });
    await new Promise(resolve => setImmediate(resolve));
    assert.equal(app.text('timeDisplay'), '00:00:00');
});

for (const [button, action, mode, balance] of [
    ['btnWork', 'work', 'working', '00:00:05'],
    ['btnPlay', 'play', 'playing', '-00:00:05'],
]) test(`signed-in ${action} corrects a six-second server clock lead`, async () => {
    const posted = [];
    const app = timerHarness(async (_, options = {}) => {
        if (options.method !== 'POST') return { ok: true, json: async () => ({
            time_bank: stateV2('idle', 0, epoch + 6000),
        }) };
        const body = JSON.parse(options.body);
        posted.push(body);
        if (body.action === action) return { ok: true, json: async () => ({
            action_id: body.action_id, clamped: false,
            time_bank: stateV2(mode, 1, epoch + 6000),
        }) };
        return { ok: true, json: async () => ({
            action_id: body.action_id, clamped: false,
            time_bank: { ...stateV2('idle', 2, epoch + 11600, action === 'work' ? 5600 : -5600, 5600),
                activity_mode: mode },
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

test('v2 delayed Start acknowledgement keeps elapsed time and Stop freezes at click', async () => {
    const started = deferred();
    const stopped = deferred();
    const posted = [];
    const app = timerHarness(async (path, options = {}) => {
        assert.equal(path, '/api/time-bank/v2');
        if (options.method !== 'POST') return { ok: true, json: async () => ({
            time_bank: stateV2('idle', 0, epoch + 6000),
        }) };
        posted.push(JSON.parse(options.body));
        return posted.length === 1 ? started.promise : stopped.promise;
    });
    await new Promise(resolve => setImmediate(resolve));

    const startPromise = app.click('btnWork');
    assert.equal(app.text('activityTimeDisplay'), '00:00:00');
    app.advance(6000);
    app.tick();
    assert.equal(app.text('activityTimeDisplay'), '00:00:06');
    started.resolve({ ok: true, json: async () => ({
        action_id: posted[0].action_id,
        clamped: false,
        time_bank: stateV2('working', 1, epoch + 6000),
    }) });
    await startPromise;
    assert.equal(app.text('activityTimeDisplay'), '00:00:06');

    const stopPromise = app.click('btnStop');
    assert.equal(app.text('activityTimeDisplay'), '00:00:06');
    app.advance(6000);
    app.tick();
    assert.equal(app.text('activityTimeDisplay'), '00:00:06');
    stopped.resolve({ ok: true, json: async () => ({
        action_id: posted[1].action_id,
        clamped: false,
        time_bank: stateV2('idle', 2, epoch + 12000, 6000, 6000),
    }) });
    await stopPromise;
    assert.equal(posted[0].client_action_at, new Date(epoch + 6000).toISOString());
    assert.equal(posted[1].client_action_at, new Date(epoch + 12000).toISOString());
    assert.equal(app.text('activityTimeDisplay'), '00:00:06');
});

test('v2 Stop queued during pending Start retains its original click time', async () => {
    const started = deferred();
    const stopped = deferred();
    const posted = [];
    const app = timerHarness(async (_, options = {}) => {
        if (options.method !== 'POST') return { ok: true, json: async () => ({
            time_bank: stateV2('idle', 0, epoch + 6000),
        }) };
        posted.push(JSON.parse(options.body));
        return posted.length === 1 ? started.promise : stopped.promise;
    });
    await new Promise(resolve => setImmediate(resolve));
    const startPromise = app.click('btnWork');
    app.advance(3000);
    app.tick();
    await app.click('btnStop');
    assert.equal(app.text('activityTimeDisplay'), '00:00:03');
    started.resolve({ ok: true, json: async () => ({
        action_id: posted[0].action_id, clamped: false,
        time_bank: stateV2('working', 1, epoch + 6000),
    }) });
    await new Promise(resolve => setImmediate(resolve));
    assert.equal(posted[1].expected_version, 1);
    assert.equal(posted[1].client_action_at, new Date(epoch + 9000).toISOString());
    stopped.resolve({ ok: true, json: async () => ({
        action_id: posted[1].action_id, clamped: false,
        time_bank: stateV2('idle', 2, epoch + 9000, 3000, 3000),
    }) });
    await startPromise;
    assert.equal(app.text('activityTimeDisplay'), '00:00:03');
});

test('v2 retries a lost acknowledgement with the same action ID', async () => {
    const posted = [];
    const app = timerHarness(async (_, options = {}) => {
        if (options.method !== 'POST') return { ok: true, json: async () => ({
            time_bank: stateV2('idle', 0, epoch),
        }) };
        const body = JSON.parse(options.body);
        posted.push(body);
        if (posted.length === 1) throw new Error('connection lost');
        return { ok: true, json: async () => ({
            action_id: body.action_id, clamped: false,
            time_bank: stateV2('working', 1, epoch),
        }) };
    });
    await new Promise(resolve => setImmediate(resolve));
    await app.click('btnWork');
    assert.equal(posted.length, 2);
    assert.equal(posted[0].action_id, posted[1].action_id);
});

test('v2 click time uses the monotonic server sample after a wall clock jump', async () => {
    const posted = [];
    const app = timerHarness(async (_, options = {}) => {
        if (options.method === 'POST') {
            const body = JSON.parse(options.body);
            posted.push(body);
            return { ok: true, json: async () => ({
                action_id: body.action_id, clamped: false,
                time_bank: stateV2('working', 1, epoch + 8000),
            }) };
        }
        return { ok: true, json: async () => ({ time_bank: stateV2('idle', 0, epoch + 6000) }) };
    });
    await new Promise(resolve => setImmediate(resolve));
    app.advance(2000);
    app.shiftWall(60000);
    await app.click('btnWork');
    assert.equal(Date.parse(posted[0].client_action_at), epoch + 8000);
});
