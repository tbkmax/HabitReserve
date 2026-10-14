const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

test('passkey login works with a username and no password', async () => {
    const calls = [];
    const listeners = {};
    let destination = '';
    let cleared = false;
    const message = { textContent: '' };
    const submit = { disabled: false };
    const button = { disabled: false, addEventListener: (name, callback) => { listeners[name] = callback; } };
    const form = {
        dataset: { endpoint: '/api/login' },
        username: { value: ' Person ' },
        querySelector: selector => selector === '.form-message' ? message : submit,
        addEventListener() {},
    };
    const browser = {
        TimeBankAuth: {
            api: async (path, options) => {
                calls.push({ path, body: JSON.parse(options.body) });
                return { ok: true, json: async () => path.endsWith('/begin')
                    ? { challenge_id: 'challenge-1', options: { publicKey: {} } }
                    : { token: 'session-1' } };
            },
            setToken: () => { cleared = true; },
        },
        HabitReservePasskey: { get: async () => ({ id: 'credential-1' }), message: error => error.message },
        location: { search: '?next=%2Fsettings', assign: value => { destination = value; } },
    };
    const context = {
        document: {
            querySelector: () => form,
            getElementById: id => id === 'passkeyLogin' ? button : null,
        },
        window: browser,
        URLSearchParams,
    };
    vm.runInNewContext(fs.readFileSync(require.resolve('./auth-form.js'), 'utf8'), context);
    await listeners.click();
    assert.deepEqual(calls, [
        { path: '/api/login/passkey/begin', body: { username: 'Person' } },
        { path: '/api/login/passkey/finish', body: { username: 'Person', challenge_id: 'challenge-1', credential: { id: 'credential-1' } } },
    ]);
    assert.equal(destination, '/settings');
    assert.equal(cleared, true);
    assert.equal(message.textContent, '');
});
