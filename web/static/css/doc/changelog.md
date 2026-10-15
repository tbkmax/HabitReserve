# `web/static/css` changelog

### Fixed

#### 2026-10-14 - Removed distracting timer and typing animation

- Removed recurring mode-dot glows, flashing timer digits and border effects, and bouncing typing dots. Status text and the existing state colors still communicate timer and typing state.
- Replaced broad home transitions with explicit properties, limited presses to a two-percent scale change, kept toast text stationary and wrapping on narrow screens, and disabled nonessential transitions and press movement for reduced motion. Shared navigation also updates immediately with reduced motion.

#### Migration and upgrade notes

No operator action or database migration is required.

### Changed

#### 2026-10-14 - Highlighted the current inactivity period

- Colored the registration notice’s day count with the existing breeze accent from `doc/DESIGN.txt`.

#### Migration and upgrade notes

No operator action or database migration is required.

#### 2026-10-14 - Softened registration guidance

- Styled the short passkey note with the existing breeze accent and body text from `doc/DESIGN.txt`.

#### Migration and upgrade notes

No operator action or database migration is required.

#### 2026-10-14 - Arranged login choices

- Stacked the password and passkey login buttons so both methods remain clear on narrow screens.

#### Migration and upgrade notes

No operator action or database migration is required.
