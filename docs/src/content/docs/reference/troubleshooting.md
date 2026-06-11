---
title: Troubleshooting
description: The errors most likely to bite during the workshop, and how to clear them.
---

:::caution[Draft]
Growing as we build and dry-run each chapter. Everything below has been hit (or deliberately provoked) for real.
:::

### `invalid_target` during token exchange

The `resource` you requested doesn't exactly match what's registered in your zone. Keycard does **exact string matching**, so for the MCP server that means the full URL **including `/mcp`**, and for Supabase it means the project URL with no trailing slash. The port has to match your local server too.

### Tool calls fail with "User consent is required."

Your grant is older than one of the application's dependencies. This happens if a resource was added to the app *after* you signed in: the grant you approved doesn't cover the new resource, so exchanges for it are refused. The fix is to re-run the sign-in from Chapter 3 (in Claude Code, `/mcp` → re-authenticate; for `mcp-remote`, clear its cache under `~/.mcp-auth` and reconnect). The refreshed grant covers the app's current dependency list. If you did Chapter 1 in order, you'll never see this one, because all four resources existed before your first sign-in.

### Anonymous or expired-token calls get `401`

Working as designed; that's Chapter 2 doing its job. If it's *your* authenticated agent getting the 401, its cached token may have expired: trigger the sign-in again and it'll mint a fresh one.

### Your agent can't see the server

Re-check the MCP endpoint URL and that the server is actually running. Then check that something *else* isn't squatting on the port: `lsof -nP -iTCP:8000 -sTCP:LISTEN`. A leftover process from another project can answer on `[::]:8000` while your server holds the IPv4 side (or vice versa), which produces deeply confusing half-working behavior. Kill the stray, restart `npm run dev`.

### You lost the application client secret

The console shows it exactly once, at creation. Nothing is broken: open your application's **Application Credentials** tab, delete the credential, and add a new **Client ID & Secret**. Update both values in `.env` and restart the server.

### Exchanges keep failing even after you fixed the cause

If token exchange failed once (a typo'd `KEYCARD_URL`, a Wi-Fi blip while reaching your zone) and now *every* exchange fails the same way even though the cause is gone, restart the server (`Ctrl+C`, `npm run dev`). The exchange client caches its first discovery attempt for the life of the process, including a failed one. Restarting clears it. As a rule of thumb, restart after any `.env` change anyway; the file is only read at startup.

### `escalate_ticket` fails with a bare "Not Found" after Chapter 5

The masking call is hitting `https://api.anthropic.com/messages` (no `/v1`), which 404s. The `@ai-sdk/anthropic` provider falls back to an ambient `ANTHROPIC_BASE_URL` environment variable when one is set, and the shell a coding agent launches the server from often sets one without the `/v1` path (Claude Code does). The fix is in the chapter's code: pass `baseURL: "https://api.anthropic.com/v1"` explicitly to `createAnthropic`, alongside the exchanged key. If you wrote the chapter by hand and skipped it, that's the line you're missing.

### `get_support_tickets` returns empty or errors after the Chapter 4 switch

Three usual suspects, in order: `SUPABASE_URL` doesn't exactly match the vault resource identifier in your zone (exchange fails), the vault resource has no credential stored (the instructor's step, or yours if self-paced), or your own Supabase project was never seeded (run `data/seed.sql` from the `2_vault-datastore/` folder in the SQL Editor).
