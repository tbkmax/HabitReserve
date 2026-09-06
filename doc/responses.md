# Response formats

The server chooses its response format from the type of route:

- `/api/*` returns JSON. Errors look like `{"error":"message"}`.
- Browser pages and static files return HTML, CSS, JavaScript, or other file content.
- `/health` and `/hello` return short plain-text responses.
- `/api/time-bank/events` uses an event stream for live timer updates.

Unexpected API errors also return JSON with HTTP status `500`:

```json
{"error":"internal server error"}
```

Detailed internal errors are logged by the server and are not sent to users.
