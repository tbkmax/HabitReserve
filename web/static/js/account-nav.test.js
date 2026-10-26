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
