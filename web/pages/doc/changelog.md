# `web/pages` changelog

### Changed

#### 2026-11-03 - Exposed chart display settings

- The Charts page now offers line and area views, balance units from seconds through days, shorter and longer ranges, and visible pan and measure controls. It also presents the visible start, end, and change as text.

#### Migration and upgrade notes

No operator action or database migration is required.

### Changed

#### 2026-10-26 - Refreshed Friends message controls

- The Friends page requests the updated script that removes Message actions from demo account cards.

#### Migration and upgrade notes

No operator action or database migration is required.

### Fixed

#### 2026-10-26 - Refreshed activity timer styling

- The home page requests the corrected timer stylesheet so browsers display the activity colons at full width.

#### Migration and upgrade notes

No operator action or database migration is required.

### Changed

#### 2026-10-26 - Exposed timer glyphs to Alpine

- The home page renders balance and activity time as individual Alpine-bound glyphs with accessible full-value labels. Static timer text remains visible when JavaScript is unavailable.

#### Migration and upgrade notes

No operator action or database migration is required. Refresh cached home assets when deploying.

### Changed

#### 2026-10-26 - Loaded Alpine components and motion styles across public pages

- Public pages now load the pinned, self-hosted Alpine CSP build and shared Alpine state before feature scripts. The home timer and friends dialog expose their presentation state through Alpine bindings.

#### Migration and upgrade notes

No operator action or database migration is required. Refresh cached public assets when deploying.

### Changed

#### 2026-10-14 - Refreshed shared motion assets

- Public pages request the updated motion, navigation, and affected timer/friends assets. Account recovery now loads the same pinned, self-hosted Motion bundle and shared entrance helper as the other account pages.

#### Migration and upgrade notes

No operator action or database migration is required.

### Changed

#### 2026-10-14 - Streamlined registration copy

- Removed the profile-import introduction and account-username helper sentence. The current inactivity period receives its own accent treatment.

#### Migration and upgrade notes

No operator action or database migration is required.

#### 2026-10-14 - Simplified registration guidance

- Replaced device-specific passkey instructions with a short next-step note. Recovery-code guidance now refers to any device.

#### Migration and upgrade notes

No operator action or database migration is required.

#### 2026-10-14 - Updated account entry pages

- Registration now presents passkey enrollment as the required path. Login offers password and passkey buttons with an account username. Removed the rollout and existing-email controls from these pages.

#### Migration and upgrade notes

No database migration is required. Users need their account username and an enrolled passkey to choose passkey login.
