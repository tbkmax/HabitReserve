# `web/admin/static/js` changelog

### Changed

#### 2026-10-26 - Moved private interaction state to Alpine

- The dashboard menu and dialog visibility now use Alpine state. The sign-in form uses an Alpine component for submission feedback. Network requests and capability checks remain in the private service and dashboard script.

#### Migration and upgrade notes

No operator action or database migration is required.
