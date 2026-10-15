# Account cleanup changelog

## Added

### 2026-10-15 - Reported scheduled cleanup outcomes

- `Runner` can call an optional observer after each scheduled cleanup attempt. The public server uses it to record a success or failure metric while preserving the existing cleanup policy and schedule.

## Migration and upgrade notes

- No database migration or operator action is required. The observer is optional for other callers.
