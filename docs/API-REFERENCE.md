# VirusAI API Reference

VirusAI exposes a clean REST API and Server-Sent Events (SSE) on port `8790`.

All requests except `/api/auth/status`, `/api/auth/login`, and `/api/auth/setup` require a Bearer token or `virusai_token` cookie.

---

## 1. Authentication Endpoints

### `GET /api/auth/status`
Checks whether the initial admin setup has been completed.
- **Response:**
  ```json
  { "initialized": true }
  ```

### `POST /api/auth/login`
Authenticates the user and returns a signed JWT.
- **Request:**
  ```json
  { "username": "VirusAI", "password": "your-password" }
  ```
- **Response:**
  ```json
  { "token": "jwt-token-string" }
  ```

### `POST /api/auth/change-password`
Updates the master password and immediately revokes all prior active tokens.
- **Request:**
  ```json
  { "old_password": "current", "new_password": "new" }
  ```

---

## 2. Projects & Memory Endpoints

### `GET /api/projects`
Lists all penetration testing projects.

### `POST /api/projects`
Creates a new isolated project scope and workspace.
- **Request:**
  ```json
  { "name": "Target-Recon-2026", "target_url": "https://example.com" }
  ```

### `GET /api/projects/{id}/memory`
Retrieves long-term episodic memory, findings graph, and execution context for the project.

---

## 3. Traffic & Proxy Endpoints

### `GET /api/traffic`
Retrieves paginated HTTP exchanges captured by the security proxy.
- **Query Parameters:** `offset`, `limit`
- **Response:**
  ```json
  {
    "items": [
      {
        "id": "ex_123",
        "method": "POST",
        "url": "https://api.target.com/v1/auth",
        "status": 200,
        "request_headers": {},
        "response_body": "..."
      }
    ]
  }
  ```

### `POST /api/traffic/intercept`
Updates intercept rules (Break on Request, Break on Response).

### `POST /api/traffic/forward`
Modifies and forwards an intercepted request or response.

---

## 4. Disposable Identities Endpoints (Phase 007)

### `POST /api/identities/mailboxes`
Provisions a new temporary email inbox.
- **Response:**
  ```json
  { "mailbox_id": "mb_abc123", "email": "sec-probe@tempinbox.org" }
  ```

### `GET /api/identities/mailboxes/{id}/messages`
Polls for incoming verification emails and extracted OTP security codes.

---

## 5. Terminal & PTY Endpoints

### `POST /api/pty/session`
Spawns a new persistent pseudo-terminal (PowerShell or WSL).

### `WS /api/pty/ws`
Full-duplex WebSocket stream for interactive xterm.js terminal I/O.
