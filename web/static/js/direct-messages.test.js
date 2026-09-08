const test = require('node:test');
const assert = require('node:assert/strict');
const dm = require('./direct-messages.js');

test('message direction is derived from sender identity, not a viewpoint flag', () => {
    assert.equal(dm.isOutgoing({ sender_id: 7, is_mine: false }, '7'), true);
    assert.equal(dm.isOutgoing({ sender_id: 8, is_mine: true }, 7), false);
});

test('read receipt only marks outgoing messages through its boundary', () => {
    const messages = [
        { id: 10, sender_id: 7, recipient_id: 8 },
        { id: 11, sender_id: 8, recipient_id: 7 },
        { id: 12, sender_id: 7, recipient_id: 8 },
    ];
    const updated = dm.applyReadReceipt(messages, {
        reader_id: 8, up_to_message_id: 10, read_at: '2026-09-08T12:00:00Z',
    }, 7);

    assert.equal(updated, 1);
    assert.equal(messages[0].read_at, '2026-09-08T12:00:00Z');
    assert.equal(messages[1].read_at, undefined);
    assert.equal(messages[2].read_at, undefined);
});

test('latest incoming boundary ignores the current users messages', () => {
    const messages = [
        { id: 20, sender_id: 8 }, { id: 21, sender_id: 7 }, { id: 22, sender_id: 8 },
    ];
    assert.equal(dm.latestIncomingMessageID(messages, 8), 22);
});

test('typing state expires and explicit stop hides immediately', () => {
    const now = Date.parse('2026-09-08T12:00:00Z');
    assert.equal(dm.typingDisplayDuration({ active: true, expires_at: '2026-09-08T12:00:10Z' }, now), 10000);
    assert.equal(dm.typingDisplayDuration({ active: false, expires_at: '2026-09-08T12:00:10Z' }, now), 0);
    assert.equal(dm.typingDisplayDuration({ active: true, expires_at: '2026-09-08T11:59:59Z' }, now), 0);
});
