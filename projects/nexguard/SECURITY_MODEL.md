# NEXGuard security model

## Trust boundaries

- Discord Gateway events and REST responses are untrusted input.
- Guild configuration is administrator-controlled input and must be validated.
- Bot token and deployment secrets are sensitive process inputs.
- Moderation actions are privileged side effects and require authorization checks at execution time.
- Persistent storage may be corrupted, stale, or unavailable; failures must not silently become successful moderation actions.

## Authorization invariants

1. Check the invoking member's Discord permissions for every command.
2. Check the bot's permissions and role hierarchy immediately before the REST action.
3. Never trust a client-supplied role, permission, guild, or target identifier without resolving it in the current guild context.
4. Require explicit confirmation for bulk or irreversible actions where practical.
5. Bound purge counts and all user-controlled batch sizes.
6. Record actor, target, action, reason, guild, timestamp, and result for each moderation case.
7. Do not retry a non-idempotent action unless the outcome is known to be safe.

## Auto moderation safeguards

- New rules default to disabled or log-only.
- Exempt administrators, configured roles, and configured channels.
- Apply per-user and per-guild rate limits to detection state.
- Use bounded caches with expiry; never allow user-generated input to grow memory without limit.
- Keep a moderator-visible reason for every automated action.
- Raid detection can alert and temporarily restrict configured channels, but must not mass-ban based only on heuristic signals.

## Secret handling

- Read the bot token from an environment variable or an OS secret provider.
- Never commit tokens, include them in example configuration, or print them in diagnostics.
- Redact Authorization headers and token-shaped strings from logs.
- Do not persist the token alongside guild configuration.

## Transport

- TLS certificate and hostname verification are mandatory.
- Enforce connection, read, and write timeouts.
- Enforce maximum Gateway frame and JSON payload sizes.
- Validate WebSocket control frames and close behavior.
- Honor Discord rate-limit headers and retry-after values.

## Failure behavior

- If storage is unavailable, do not report a moderation action as durably logged.
- If permission state cannot be verified, deny the action.
- If a Gateway session is invalid, perform the documented reconnect/identify flow.
- If an interaction cannot be completed before its deadline, return a clear error where the protocol still permits it and log the failure without leaking secrets.
