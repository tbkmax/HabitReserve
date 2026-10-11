const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

function browser() {
    const calls = [];
    const credential = { toJSON: () => ({ id: 'credential-1', response: { clientDataJSON: 'AQID' } }) };
    const context = {
        window: { PublicKeyCredential: {} },
        PublicKeyCredential: {},
        navigator: { credentials: {
            create: async options => { calls.push(['create', options]); return credential; },
            get: async options => { calls.push(['get', options]); return credential; },
        } },
        atob: value => Buffer.from(value, 'base64').toString('binary'),
        btoa: value => Buffer.from(value, 'binary').toString('base64'),
    };
    vm.runInNewContext(fs.readFileSync(__dirname + '/passkey.js', 'utf8'), context);
    return { passkey: context.window.HabitReservePasskey, calls };
}

test('WebAuthn options decode base64url data and return serializable credentials', async () => {
    const { passkey, calls } = browser();
    const result = await passkey.create({ publicKey: {
        challenge: 'AQID', user: { id: 'BAUG' }, excludeCredentials: [{ id: 'BwgJ', type: 'public-key' }],
    } });
    assert.equal(result.id, 'credential-1');
    assert.deepEqual(Array.from(calls[0][1].publicKey.challenge), [1, 2, 3]);
    assert.deepEqual(Array.from(calls[0][1].publicKey.user.id), [4, 5, 6]);
    assert.deepEqual(Array.from(calls[0][1].publicKey.excludeCredentials[0].id), [7, 8, 9]);

    await passkey.get({ publicKey: { challenge: 'AQID', allowCredentials: [{ id: 'BwgJ', type: 'public-key' }] } });
    assert.deepEqual(Array.from(calls[1][1].publicKey.allowCredentials[0].id), [7, 8, 9]);
});

test('cancelled and unsupported passkey ceremonies have useful messages', () => {
    const { passkey } = browser();
    assert.match(passkey.message({ name: 'NotAllowedError' }), /cancelled or timed out/);
    assert.match(passkey.message({ name: 'NotSupportedError' }), /recovery code/);
});
