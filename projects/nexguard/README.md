# NEXGuard

NEXGuard is a Discord moderation bot written entirely in NEX. The bot's application logic, command handlers, moderation policies, configuration, and persistence layer must be NEX source. The compiler and its native runtime may provide low-level operating-system and protocol primitives, but no Go, JavaScript, Python, Rust, or other-language bot implementation may run behind the NEX interface.

> **Current status: design and bootstrap only.** NEX 0.1 cannot compile this bot yet. Its compiler currently has no usable standard library, heap-backed strings, multi-file imports, networking, JSON parser, or concurrency runtime. Do not claim that a working Discord bot exists until the milestones below pass their exit tests.

## Product scope

A reliable moderation bot with:

- Slash commands: `/ban`, `/kick`, `/timeout`, `/untimeout`, `/warn`, `/warnings`, `/purge`, `/lock`, `/unlock`, `/slowmode`, `/modlog`, and `/config`.
- Auto moderation: configurable spam, repeated-message, mention-spam, invite-link, and keyword rules.
- Raid protection: join-rate thresholds, account-age checks, temporary lockdown, and moderator alerts.
- Moderation cases: actor, target, action, reason, timestamps, expiry, and originating guild.
- Audit and mod-log delivery, with permission checks and clear failure reporting.
- Per-guild configuration and persistent storage.
- Safe operation: least-privilege permissions, bounded queues, rate-limit handling, and no destructive action on ambiguous input.

The bot must use Discord's official Gateway and REST APIs. It must not scrape clients, automate user accounts, or bypass Discord permission and rate-limit systems.

## Architecture

```
Discord Gateway (WSS)
        |
   std.discord.gateway
        |
 Event decoder / dispatcher
        |
 +------+-------------------+
 |                          |
Command router          Event policies
 |                          |
Permission checks       AutoMod / RaidGuard
 |                          |
Moderation services <-------+
 |
Discord REST client
 |
Case store + guild config
 |
Structured logs
```

All boxes above the platform boundary are intended to be implemented in NEX. The NEX runtime supplies memory, TLS, sockets, timers, and scheduler primitives as compiler/runtime features. Runtime primitives must expose narrow, documented ABIs and must not contain Discord-specific policy.

## Proposed NEX-facing API

These are target APIs, not APIs available in NEX 0.1. Implement them only alongside their compiler/runtime support and compile-tested examples.

```nex
// Target API sketch. Not valid on the current NEX 0.1 compiler.
use std.discord.gateway
use std.discord.rest
use std.json
use std.log

fn main() {
    let bot = gateway.connect_from_env("DISCORD_BOT_TOKEN")
    bot.on_message(message_created)
    bot.on_interaction(interaction_created)
    bot.run()
}
```

The eventual public API should favor explicit results and ownership:
- `Result<T, E>` for all fallible I/O and API operations.
- Owned `String` for data that outlives a receive buffer.
- Borrowed string slices for temporary parsing and formatting.
- Explicit async operations and cancellation.
- Typed Discord identifiers and permission bitsets.
- No implicit network retries for non-idempotent moderation actions.

## Repository layout target

```
src/
  main.nex
  config/
  discord/
    gateway.nex
    rest.nex
    models.nex
  commands/
  moderation/
    cases.nex
    permissions.nex
  automod/
  storage/
  observability/
tests/
  unit/
  fixtures/
  integration/
docs/
  commands.md
  configuration.md
  deployment.md
```

## Configuration

The token is read from the process environment and must never be written to logs, source control, crash reports, or diagnostic output. Guild-specific configuration is stored separately from secrets. Defaults must be conservative: automod actions begin in log-only mode until explicitly enabled by a guild administrator.

## Development rules

1. Never add a fake NEX API merely to make an example look compilable.
2. Every language/runtime feature needed by NEXGuard must have compiler tests, runtime tests, documentation, and a standalone NEX example.
3. NEXGuard source must pass `nex fmt`, `nex check`, and native integration tests before a milestone is called complete.
4. Test with a dedicated Discord test server and a bot with only the required permissions.
5. Every moderation endpoint must handle Discord errors, missing permissions, unknown targets, and rate limits.
6. Keep gateway transport, REST transport, JSON, and moderation policy as separate modules.

## Current blocker

NEX 0.1 supports scalar values and basic control flow, but its standard library and runtime are not yet sufficient for a Discord client. The next work belongs in the NEX compiler/runtime, not in a fake bot written in another language.
