# Rate limiting and abuse controls

The public service uses bounded in-memory rate-limit state. This matches the
current single-public-server architecture; limits are not shared between
multiple processes and reset when the service restarts. Introduce a shared
store such as Redis before running multiple public replicas.

## Protected operations

- Registration has a short per-IP bucket and a separate daily per-IP bucket.
- Login has a per-IP bucket plus progressive cooldown keyed by a SHA-256 digest
  of the normalized email. Known and unknown emails use the same cooldown path.
- Desktop browser authorization is limited per IP. Authorization-code exchange
  and refresh-token rotation are limited by both IP and a digest of the
  submitted code or token.
- Non-empty friend searches are limited per authenticated user.
- Direct-message sends are limited per sender and sender/recipient pair.
  Conversation lists, history loads, read receipts, typing heartbeats, and
  event-stream connections have separate policies.
- Private admin login uses the same bounded limiter and keys by the parsed IP,
  without the client's changing source port.

The defaults live in `internal/abuse.DefaultConfig`. Public-service values can
be tuned with the `RATE_LIMIT_*` environment variables listed in
`.env.example`. `REQUESTS` is the refill count over `WINDOW`; `BURST` is the
maximum number of tokens immediately available. Invalid or non-positive
values fall back to safe defaults. Keep `RATE_LIMIT_MAX_ENTRIES` large enough
for expected active clients; when the bounded state is full, new keys fail
closed instead of growing memory without limit.

## Login cooldown

After five failed attempts for one normalized email, login pauses for 30
seconds. Further failures double the pause up to 15 minutes. A successful login
clears that email's failure state, and inactive failure state expires after 24
hours. There is no permanent account lock because the product does not yet
have a verified recovery channel.

Unknown emails perform a dummy password-hash check and receive the same
`401`/`429` messages as existing accounts. Limiter state stores only a digest,
not the raw email, password, authorization code, or refresh token.

## Responses and clients

Rate-limited `/api/` requests return:

```text
HTTP 429 Too Many Requests
Retry-After: <seconds>
Cache-Control: no-store
Content-Type: application/json

{"error":"too many requests; try again later"}
```

The browser sign-in form displays the wait time and keeps submission disabled
until it expires. The Windows client exposes the status and `Retry-After` value
through its API error. A limited browser authorization page receives a small,
accessible HTML page that follows `doc/DESIGN.txt`.

## Client IP and reverse proxies

The limiter uses the client identity resolved by the trusted-proxy middleware.
Forwarding metadata is accepted only when the direct socket peer belongs to
`TRUSTED_PROXY_CIDRS`. Direct clients cannot select an apparent address with
`X-Forwarded-For`; their forwarded headers are removed before handlers run.

The Compose public service trusts only the fixed Nginx address
`172.30.0.2/32`. Nginx overwrites `X-Forwarded-For` with `$remote_addr` rather
than appending a client-provided chain. A future trusted load balancer may
provide a bounded chain; the application walks it from the direct peer toward
the client and stops at the first untrusted address. Malformed and overly long
chains fall back to the direct proxy identity rather than allowing a bypass.
See [`reverse_proxy.md`](reverse_proxy.md).

## Operations

Rate-limit denials are sampled per policy and logged with the policy name,
request path, and retry duration. Sampling prevents a blocked client from
creating unbounded application logs. Logs never include limiter keys, raw
emails, passwords, codes, tokens, or direct-message bodies. If legitimate
traffic is limited, identify the policy in the log and adjust only that policy
rather than disabling all protection.
