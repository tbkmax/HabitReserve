### 1. Structure

**layers of an onion** or **security checkpoints at an airport**:

```
Client Request ──► [ 1. Logger ] ──► [ 2. Recover ] ──► [ Final Handler (e.g. /health) ]
                                                                 │
Client Response ◄── [ 1. Logger ] ◄── [ 2. Recover ] ◄────────────┘
```

1. The request passes through each middleware layer before reaching the handler.
2. The handler processes the request and writes a response.
3. The response travels back out through the middleware layers in reverse order.

---

#### What We Built:

1. **`Logger`**:
   - Captures `start := time.Now()` before calling the next handler.
   - Wraps `http.ResponseWriter` to record the HTTP status code (e.g., `200`, `404`, `500`).
   - After the inner handler finishes, calculates the elapsed duration and logs the request details with `slog.Info`.

2. **`Recover`**:
   - Uses `defer` and `recover()` to catch any unexpected runtime panics (e.g., `nil` pointer dereferences).
   - Prevents the entire server process or connection from crashing silently.
   - Logs the error and stack trace, and sends a safe `500 Internal Server Error` response back to the client.

3. **`Chain`**:
   - Composes multiple middlewares in a clean list rather than deeply nesting function calls:
     ```go
     // Instead of:
     middleware.Logger(middleware.Recover(mux))

     // You can write:
     middleware.Chain(mux, middleware.Logger, middleware.Recover)
     ```

---

### 2. What does `Recover` catch?

Common examples of what triggers a panic:

* **Nil Pointer Dereference** (the most common Go bug):
  ```go
  var user *User // user is nil
  name := user.Name // 💥 Panic: runtime error: invalid memory address or nil pointer dereference
  ```
* **Index Out of Range**:
  ```go
  items := []string{"apple"}
  second := items[1] // 💥 Panic: runtime error: index out of range [1] with length 1
  ```
* **Type Assertion Failure**:
  ```go
  var val any = "hello"
  num := val.(int) // 💥 Panic: interface conversion: interface {} is string, not int
  ```
* **Explicit `panic()` calls**:
  ```go
  if db == nil {
      panic("database not initialized") // 💥 Explicit panic
  }
  ```

---

### When does it recover?

It executes at the **very moment a panic occurs** within any handler or inner middleware down the chain.

#### How the flow works step-by-step:

```
1. Request arrives
        │
2. Recover middleware sets up `defer func()`
        │
3. Request enters your handler (e.g. /me, /charts)
        │
4. Code encounters a bug (e.g. nil pointer) ──► 💥 PANIC!
        │
5. Go starts unwinding the call stack
        │
6. `defer` in Recover middleware executes
        │
7. `recover()` intercepts the panic and stops the crash
        │
8. Recover logs the error & stack trace with slog
        │
9. Client receives HTTP 500 "Internal Server Error"
```

---

### What happens WITH vs. WITHOUT `Recover`?

| Scenario | Without Recover Middleware | With [`Recover`](file:///c:/Users/max99/code/go_server_template/go_server_template/internal/middleware/recover.go) Middleware |
| :--- | :--- | :--- |
| **Client Experience** | Receives an abrupt connection drop or generic broken response | Receives a clean HTTP `500 Internal Server Error` status code |
| **Server Logs** | Raw, unformatted stack dump printed to stderr | Structured log entry with `slog.Error` containing the error message and full stack trace |
| **Server Stability** | Connection crashes dirty | Safely handled, allowing the server to keep serving other concurrent requests smoothly |

---