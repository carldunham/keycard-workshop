---
title: Troubleshooting
description: The errors most likely to bite during the workshop, and how to clear them.
---

:::caution[Draft]
We'll fill this in with the real failure modes during the PoC build and dry-run.
:::

A few that we already know will come up:

### `invalid_target` during token exchange
The `resource` you requested doesn't exactly match what's registered in your zone. The STS does **exact string matching**, so for the MCP server that means the full URL **including `/mcp`**, and the port has to match your local server.

### 403 on every request
Your token's scope doesn't match what the server requires. Confirm your client authorizes with `mcp:tools` and that `requiredScopes` matches.

### Your agent can't see the server
Re-check the MCP endpoint URL and that you completed the auth flow. A stale OAuth session is a common cause, so sign out and reconnect.

### Keycard says it can't find credentials
Run the server with `keycard run -- npm start` so vault credentials (and your app client secret) get injected. Running `npm start` bare won't have them.
