(function (root, factory) {
    const api = factory();
    if (typeof module === 'object' && module.exports) module.exports = api;
    if (root) root.TimeBankDM = api;
})(typeof window !== 'undefined' ? window : null, function () {
    function sameID(first, second) {
        return first !== null && first !== undefined && second !== null && second !== undefined && String(first) === String(second);
    }

    function isOutgoing(message, currentUserID) {
        return Boolean(message) && sameID(message.sender_id, currentUserID);
    }

    function latestIncomingMessageID(messages, senderID) {
        return (messages || []).reduce((latest, message) => {
            if (!sameID(message.sender_id, senderID)) return latest;
            const id = Number(message.id);
            return Number.isSafeInteger(id) && id > latest ? id : latest;
        }, 0);
    }

    function applyReadReceipt(messages, receipt, currentUserID) {
        if (!receipt || !Number.isSafeInteger(Number(receipt.up_to_message_id))) return 0;
        const boundary = Number(receipt.up_to_message_id);
        let updated = 0;
        (messages || []).forEach(message => {
            const id = Number(message.id);
            if (isOutgoing(message, currentUserID) && sameID(message.recipient_id, receipt.reader_id) && Number.isSafeInteger(id) && id <= boundary) {
                message.read_at = receipt.read_at;
                updated++;
            }
        });
        return updated;
    }

    function typingDisplayDuration(typing, now) {
        if (!typing || typing.active !== true || !typing.expires_at) return 0;
        const expiresAt = Date.parse(typing.expires_at);
        if (!Number.isFinite(expiresAt)) return 0;
        return Math.max(0, expiresAt - (now === undefined ? Date.now() : now));
    }

    return { sameID, isOutgoing, latestIncomingMessageID, applyReadReceipt, typingDisplayDuration };
});
