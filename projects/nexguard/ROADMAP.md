# NEXGuard implementation roadmap

This roadmap deliberately sequences compiler/runtime work before Discord features. A milestone is complete only when its acceptance tests pass on the supported platforms.

## G0 — NEX language foundation

Required compiler capabilities:
- Struct values, field access, struct literals, enums, and exhaustive `match`.
- Heap allocation with owned `String`, borrowed string slices, and deterministic destruction.
- Dynamic arrays / vectors and maps with bounds and allocation safety.
- `Option`, `Result`, error propagation, and explicit error handling.
- Multi-file modules and imports.
- JSON encode/decode with typed access and useful parse errors.

Acceptance:
- A multi-file NEX program can parse a Discord Gateway fixture from a byte buffer.
- Invalid, truncated, deeply nested, and oversized JSON inputs fail safely.
- Ownership tests reject use-after-move and invalid mutable aliases.
- All examples compile and run at both `-O0` and `-O2`.

## G1 — Native networking runtime

Required runtime capabilities:
- TCP connect/read/write/close with nonblocking operation.
- TLS with certificate and hostname verification enabled by default.
- WebSocket client handshake, frame parsing, ping/pong, close frames, and fragmentation.
- Timers, cancellation, and a bounded async task scheduler.
- Environment variable access and secure secret handling.
- Stable cross-platform error types and timeouts.

Platform code may call documented OS APIs or link a clearly declared system TLS dependency. It may not host application logic in another language. No insecure TLS fallback is allowed.

Acceptance:
- NEX program completes verified HTTPS requests to a test server.
- NEX program establishes WSS and exchanges text and ping/pong frames.
- Tests cover DNS failure, refused connections, timeout, invalid certificates, oversized frames, and orderly shutdown.
- No unbounded read, queue, or retry loop.

## G2 — Discord protocol client

- Discord Gateway v10 identify, heartbeat, ACK tracking, reconnect, and session resume.
- Gateway intents are explicit and documented.
- JSON payload validation and unknown-event tolerance.
- REST request construction, authorization, rate-limit bucket handling, global rate limits, and retry-after behavior.
- Interaction response deadlines and deferred responses.
- Typed models for guilds, members, roles, channels, messages, and interactions.

Acceptance:
- Integration test connects to a dedicated test bot application.
- Gateway reconnect/resume works after a forced disconnect.
- REST tests verify rate-limit behavior and ensure non-idempotent actions are not blindly retried.
- Interaction responses meet Discord's response deadline.

## G3 — Moderation MVP

- Slash command registration and routing.
- `/ban`, `/kick`, `/timeout`, `/untimeout`, `/warn`, `/warnings`, and `/purge`.
- Permission and hierarchy checks before every action.
- Persistent moderation cases and configurable mod-log channel.
- Per-guild settings with validation and safe defaults.

Acceptance:
- Every command has permission-denied, invalid-input, missing-target, API-error, and success tests.
- Actions are recorded exactly once in the case store.
- Bot refuses actions against the guild owner, itself, or members above/equal to its role hierarchy.

## G4 — Auto moderation and raid defense

- Spam and repeated-message detection with bounded per-user state.
- Mention-spam, invite-link, and configurable keyword rules.
- Join-rate monitoring, account-age checks, alerts, and configurable lockdown.
- Log-only / enforce modes and per-rule exemptions.

Acceptance:
- Replay fixtures prove detection thresholds and exemption behavior.
- False-positive controls and moderator override are tested.
- Raid response never bans users solely from account age or join velocity; destructive actions require explicit guild policy.

## G5 — Production readiness

- Structured logs with secret and token redaction.
- Graceful shutdown, state flush, health status, and metrics.
- Configuration migration and backup/restore.
- Deployment guide, permission matrix, and incident-response notes.

Acceptance:
- Soak test on a private guild, restart recovery test, and rate-limit test pass.
- No secrets appear in logs or test artifacts.
- Full NEX and NEXGuard test suites pass on Linux, Windows, and macOS targets supported by NEX.
