# `web/static/js` changelog

### Changed

#### 2026-10-14 - Preserved required verification in passkey requests

- Passkey assertion options now carry `userVerification: required` to `navigator.credentials.get()` even if a browser's native JSON parser omits that property. A challenge lacking the requirement is rejected before the device prompt.

#### Migration and upgrade notes

No database migration is required. Browsers should load the updated `passkey.js` asset before retesting assertions.

#### 2026-10-14 - Wired passkey login and required enrollment

- Registration always completes a passkey ceremony and displays recovery codes. Login can start and finish a passkey assertion without entering a password, while keeping password sign-in available. The passkey login browser flow is covered by a focused test.

#### Migration and upgrade notes

No operator action or database migration is required. Serve these assets through the configured HTTPS origin for passkey ceremonies.
