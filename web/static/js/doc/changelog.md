# `web/static/js` changelog

### Changed

#### 2026-11-03 - Made balance history explorable

- The chart supports minute through year ranges, wheel zoom, drag pan, and an optional drag-to-measure mode. Balance-axis units can be automatic or fixed to seconds, minutes, hours, or days, and users can choose a line or area display. Display preferences stay in local storage; timer state and history remain unchanged.
- A focused browser-script test covers unit selection, saved preferences, zoom, and measure controls.

#### Migration and upgrade notes

No operator action or database migration is required. Refresh the Charts page to load the updated script.

### Fixed

#### 2026-10-26 - Hid Message actions on demo account cards

- Friends omits the Message button when the listed person is a demo account. The server also disables the composer for direct links to those conversations. A rendered-card test covers demo and ordinary friends.

#### Migration and upgrade notes

No operator action or database migration is required. Refresh the Friends page to load the new asset version.

### Added

#### 2026-10-26 - Animated timer numerals through Alpine

- The home timer's Alpine component now rolls only changed digits and alternates colon brightness on ticks. Earning and spending use opposite directions; reduced-motion and backgrounded views update immediately.

#### Migration and upgrade notes

No operator action or database migration is required.

### Changed

#### 2026-10-26 - Moved public presentation to Alpine

- Shared Alpine components now own the account menu, timer display state, dialog visibility, and motion triggers. Feature scripts still own network and timer persistence; mode feedback runs only for confirmed state changes or guest actions.
- Removed the old Motion helper and its tests. New tests cover Alpine registration, reduced motion, repeated feedback, and Escape focus.

#### Migration and upgrade notes

No operator action or database migration is required. The Alpine CSP bundle is self-hosted under `/static/`.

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
