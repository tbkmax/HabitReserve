const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

function browser(parseRequestOptionsFromJSON) {
    const calls = [];
    const copied = [];
    const element = () => ({ children: [], listeners: {}, append(...items) { this.children.push(...items); },
        replaceChildren() { this.children = []; }, addEventListener(name, callback) { this.listeners[name] = callback; } });
    const credential = { toJSON: () => ({ id: 'credential-1', response: { clientDataJSON: 'AQID' } }) };
    const publicKeyCredential = parseRequestOptionsFromJSON ? { parseRequestOptionsFromJSON } : {};
    const context = {
        window: { PublicKeyCredential: publicKeyCredential },
        PublicKeyCredential: publicKeyCredential,
        document: { createElement: element },
        navigator: { clipboard: { writeText: async value => { copied.push(value); } }, credentials: {
            create: async options => { calls.push(['create', options]); return credential; },
            get: async options => { calls.push(['get', options]); return credential; },
        } },
        atob: value => Buffer.from(value, 'base64').toString('binary'),
        btoa: value => Buffer.from(value, 'binary').toString('base64'),
    };
    vm.runInNewContext(fs.readFileSync(__dirname + '/passkey.js', 'utf8'), context);
    return { passkey: context.window.HabitReservePasskey, calls, copied, element };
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

    await passkey.get({ publicKey: { challenge: 'AQID', userVerification: 'required', allowCredentials: [{ id: 'BwgJ', type: 'public-key' }] } });
    assert.deepEqual(Array.from(calls[1][1].publicKey.allowCredentials[0].id), [7, 8, 9]);
    assert.equal(calls[1][1].publicKey.userVerification, 'required');
});

test('native option parsing cannot drop required user verification', async () => {
    const { passkey, calls } = browser(() => ({ challenge: new Uint8Array([1, 2, 3]) }));
    const credential = await passkey.get({ publicKey: { challenge: 'AQID', userVerification: 'required' } });
    assert.equal(credential.id, 'credential-1');
    assert.equal(calls[0][1].publicKey.userVerification, 'required');
});

test('cancelled and unsupported passkey ceremonies have useful messages', () => {
    const { passkey } = browser();
    assert.match(passkey.message({ name: 'NotAllowedError' }), /cancelled or timed out/);
    assert.match(passkey.message({ name: 'NotSupportedError' }), /recovery code/);
});

test('recovery input accepts one code and explains why a copied backup fails', () => {
    const { passkey } = browser();
    const code = 'AbCdEfGhIjKlMnOpQrStUv';
    assert.equal(passkey.singleRecoveryCode(`  ${code}\n`), code);
    assert.throws(() => passkey.singleRecoveryCode(`${code}\n${code}`), /one recovery code line/);
    assert.throws(() => passkey.singleRecoveryCode(`HabitReserve recovery codes\n${code}`), /one recovery code line/);
});

test('each displayed recovery code copies only its own line', async () => {
    const { passkey, copied, element } = browser();
    const codes = ['AbCdEfGhIjKlMnOpQrStUv', 'WxYzAbCdEfGhIjKlMnOpQr'];
    const list = element();
    passkey.renderRecoveryCodes(list, codes);
    await list.children[1].children[1].listeners.click();
    assert.deepEqual(copied, [codes[1]]);
});
