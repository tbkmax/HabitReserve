const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

const source = fs.readFileSync(__dirname + '/friends.js', 'utf8');

async function renderFriend(person) {
    const element = () => ({ addEventListener() {}, focus() {} });
    const elements = Object.fromEntries([
        'friendSearch', 'friendsGrid', 'friendsStatus', 'dmBackdrop', 'dmMessages',
        'dmTitle', 'dmAccount', 'dmInput', 'dmForm', 'dmError', 'dmTyping',
        'dmTypingName', 'dmClose',
    ].map(id => [id, element()]));
    elements.friendSearch.value = '';
    elements.dmBackdrop.querySelector = () => element();
    const document = {
        getElementById: id => elements[id],
        addEventListener() {},
        createElement: () => ({
            set textContent(value) { this.innerHTML = value; },
        }),
    };
    const window = {
        addEventListener() {},
        TimeBankNotifications: { unreadCount: () => 0 },
        TimeBankAuth: {
            api: async () => ({ ok: true, status: 200, json: async () => ({ people: [person] }) }),
        },
    };
    vm.runInNewContext(source, { document, window, setInterval: () => 0 });
    await new Promise(resolve => setImmediate(resolve));
    return elements.friendsGrid.innerHTML;
}

const friend = {
    user_id: 1, display_name: 'HabitReserve Demo', rank: 1,
    accent_color: '#a0c3ec', visibility: 'public', relationship: 'friend',
    balance_seconds: 0, mode: 'idle', online: false, last_seen_days: 0,
};

test('demo account card has no Message action', async () => {
    const html = await renderFriend({ ...friend, is_demo: true });
    assert.match(html, /demo-badge/);
    assert.doesNotMatch(html, /data-action="message"/);
});

test('regular public account card keeps the Message action', async () => {
    const html = await renderFriend({ ...friend, is_demo: false });
    assert.match(html, /data-action="message"/);
});
