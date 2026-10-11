(function () {
    function decode(value) {
        const padded = value.replace(/-/g, '+').replace(/_/g, '/').padEnd(Math.ceil(value.length / 4) * 4, '=');
        const raw = atob(padded);
        return Uint8Array.from(raw, char => char.charCodeAt(0));
    }
    function encode(buffer) {
        const bytes = new Uint8Array(buffer || []);
        let text = '';
        bytes.forEach(byte => { text += String.fromCharCode(byte); });
        return btoa(text).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/g, '');
    }
    function available() { return Boolean(window.PublicKeyCredential && navigator.credentials); }
    function message(error) {
        if (error && error.name === 'NotAllowedError') return 'Passkey check was cancelled or timed out. You can try again.';
        if (error && error.name === 'SecurityError') return 'Passkeys need this site’s trusted HTTPS address.';
        if (error && error.name === 'NotSupportedError') return 'This device cannot use a passkey here. Use a saved recovery code if you have one.';
        return error && error.message ? error.message : 'Passkey check failed. Try again.';
    }
    function creationOptions(source) {
        const json = source.publicKey || source;
        if (PublicKeyCredential.parseCreationOptionsFromJSON) return PublicKeyCredential.parseCreationOptionsFromJSON(json);
        return {
            ...json, challenge: decode(json.challenge), user: { ...json.user, id: decode(json.user.id) },
            excludeCredentials: (json.excludeCredentials || []).map(item => ({ ...item, id: decode(item.id) })),
        };
    }
    function requestOptions(source) {
        const json = source.publicKey || source;
        if (PublicKeyCredential.parseRequestOptionsFromJSON) return PublicKeyCredential.parseRequestOptionsFromJSON(json);
        return {
            ...json, challenge: decode(json.challenge),
            allowCredentials: (json.allowCredentials || []).map(item => ({ ...item, id: decode(item.id) })),
        };
    }
    function serialize(credential) {
        if (credential.toJSON) return credential.toJSON();
        const response = { clientDataJSON: encode(credential.response.clientDataJSON) };
        if (credential.response.attestationObject) response.attestationObject = encode(credential.response.attestationObject);
        if (credential.response.authenticatorData) response.authenticatorData = encode(credential.response.authenticatorData);
        if (credential.response.signature) response.signature = encode(credential.response.signature);
        if (credential.response.userHandle) response.userHandle = encode(credential.response.userHandle);
        if (credential.response.getTransports) response.transports = credential.response.getTransports();
        return { id: credential.id, rawId: encode(credential.rawId), type: credential.type,
            response, clientExtensionResults: credential.getClientExtensionResults() };
    }
    async function create(options) {
        if (!available()) throw new Error('Passkeys are unavailable in this browser.');
        return serialize(await navigator.credentials.create({ publicKey: creationOptions(options) }));
    }
    async function get(options) {
        if (!available()) throw new Error('Passkeys are unavailable in this browser. Use a saved recovery code.');
        return serialize(await navigator.credentials.get({ publicKey: requestOptions(options) }));
    }
    window.HabitReservePasskey = { available, create, get, message };
})();
