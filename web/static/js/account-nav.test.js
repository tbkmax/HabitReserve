const test = require('node:test');
const assert = require('node:assert/strict');
const security = require('./account-nav.js');

test('browser security headers are attached only to unsafe methods', () => {
    const cookies = 'theme=dark; timebank_csrf=session-token%2Evalue';
    assert.deepEqual(security.browserSecurityHeaders('GET', cookies), {});
    assert.deepEqual(security.browserSecurityHeaders('HEAD', cookies), {});
    assert.deepEqual(security.browserSecurityHeaders('POST', cookies), {
        'X-TimeBank-Browser': '1',
        'X-CSRF-Token': 'session-token.value',
    });
    assert.deepEqual(security.browserSecurityHeaders('DELETE', ''), {
        'X-TimeBank-Browser': '1',
    });
});

test('cookie parser uses an exact cookie name and rejects malformed encoding', () => {
    assert.equal(security.cookieValue('not_timebank_csrf=wrong; timebank_csrf=right', 'timebank_csrf'), 'right');
    assert.equal(security.cookieValue('timebank_csrf=%E0%A4%A', 'timebank_csrf'), '');
    assert.equal(security.cookieValue('', 'timebank_csrf'), '');
});

test('a closed account menu does not steal Escape focus from a dialog', async () => {
    const fs = require('node:fs');
    const vm = require('node:vm');
    const path = require('node:path');
    const listeners = {};
    let focused = 'message-button';
    const trigger = {
        addEventListener() {}, setAttribute() {},
        focus() { focused = 'account-trigger'; },
    };
    const menu = { hidden: true };
    const root = {
        classList: { add() {} },
        querySelector(selector) {
            return selector === '.account-trigger' ? trigger : selector === '.account-menu' ? menu : null;
        },
    };
    const document = {
        readyState: 'complete', cookie: '',
        querySelector() { return root; },
        addEventListener(name, callback) { listeners[name] = callback; },
    };
    vm.runInNewContext(fs.readFileSync(path.join(__dirname, 'account-nav.js'), 'utf8'), {
        document, window: { addEventListener() {} }, Headers,
        fetch: async () => ({ ok: false }),
    });
    await new Promise(resolve => setImmediate(resolve));
    listeners.keydown({ key: 'Escape' });
    assert.equal(focused, 'message-button');
    menu.hidden = false;
    listeners.keydown({ key: 'Escape' });
    assert.equal(menu.hidden, true);
    assert.equal(focused, 'account-trigger');
});
