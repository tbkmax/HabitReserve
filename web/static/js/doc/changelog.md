# `web/static/js` changelog

### Fixed

#### 2026-10-14 - Aligned motion triggers and cleanup with the motion contract

- Timer mode feedback now follows confirmed server changes; initial hydration, optimistic previews, rejected actions, and repeated snapshots stay quiet. Guest actions remain immediate.
- Shared motion settles animated parents before child interactions, limits list fades to the visible viewport, and keeps concurrent work below twenty elements. Completion flushes Motion 14’s pending style writes before restoring the resting CSS state, including interrupted dialogs and notifications.
- Toasts use a short fade without moving their text. Escape no longer lets a closed account menu steal focus from a closing message dialog. Regression tests cover confirmation, cancellation, reduced motion, missing/failed animation, cleanup, and focus.

#### Migration and upgrade notes

No operator action or database migration is required.

### Changed

#### 2026-10-14 - Preserved required verification in passkey requests

- Passkey assertion options now carry `userVerification: required` to `navigator.credentials.get()` even if a browser's native JSON parser omits that property. A challenge lacking the requirement is rejected before the device prompt.

#### Migration and upgrade notes

No database migration is required. Browsers should load the updated `passkey.js` asset before retesting assertions.

#### 2026-10-14 - Wired passkey login and required enrollment

- Registration always completes a passkey ceremony and displays recovery codes. Login can start and finish a passkey assertion without entering a password, while keeping password sign-in available. The passkey login browser flow is covered by a focused test.

#### Migration and upgrade notes

No operator action or database migration is required. Serve these assets through the configured HTTPS origin for passkey ceremonies.
