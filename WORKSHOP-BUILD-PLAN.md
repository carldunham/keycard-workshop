# AIE:WF 2026 Keycard Workshop: Build Plan

> Working build plan for producing the workshop: code, Keycard console setup, shared infrastructure, and attendee-facing docs.
> Linear: [AIE:WF 2026 Workshop](https://linear.app/keycardlabs/project/aiewf-2026-workshop-591f4d58deb6) · PoC: [MAR-710](https://linear.app/keycardlabs/issue/MAR-710/build-workshop-poc)
> Last updated: 2026-06-08 (post-WIF-meeting)

---

## Context

Attendees build an **LLM-enhanced custom MCP server protected by Keycard**, from scratch, and walk away with their own Keycard account/zone, a working MCP server they can run against their own coding agent, and a clear answer to the two questions the workshop poses: how do I protect my MCP server, and how do I protect the resources it talks to?

The teaching arc is the **delegation chain**: a user signs in (Keycard social login, or a per-person GitHub/Google OAuth app, into their Keycard zone), their coding agent calls the MCP server with a bearer token, and the server obtains credentials for downstream resources **two ways**:

- **Token exchange (RFC 8693)** for OAuth resources: Linear, and Supabase if we go the OAuth route.
- **Vault brokering** for static secrets: the Anthropic API key, and Supabase if we go the connection-string route.

An LLM step masks PII before anything posts to Linear, and a **Cedar policy** visibly blocks an overpermissioned action. Every hop shows in the audit log. We also **teach WIF** (short-lived scoped tokens, no static secrets) as the production-grade pattern and explain why the workshop uses vault instead: WIF trusts per-zone issuers, and ~30 attendee zones can't be registered on each provider.

---

## Locked decisions

| Topic | Decision | Note |
|---|---|---|
| Language / framework | TypeScript, Express 5, Streamable HTTP | Canonical base: `mcp-server-typescript-express`, evolving toward `mcp-brokered-credentials-typescript`. |
| Datastore | **Supabase** | Replaces Snowflake. Access pattern open (R8): OAuth with wildcard redirect URI (token exchange) **or** connection string in vault. |
| LLM | **Anthropic Claude** via **vault-brokered API key** | Multiple keys distributed (on tables) for rate-limiting. Masking tool open (R7): ai-sdk vs OpenAI privacy filter. Skip Vercel AI Gateway. |
| Linear | **One OAuth app per attendee** | Each attendee creates their own Linear OAuth app; token exchange for scopes. No shared app. |
| Sign-in IdP | **Keycard social login** if it sidesteps the issuer problem, else **per-person GitHub/Google OAuth** | Confirm with ENG (R2). |
| Token exchange client | **`TokenExchangeClient`** (`@keycardai/oauth`) | Per-tool least-privilege scopes (Linear; Supabase if OAuth); `AuthProvider.exchangeTokens()` has no scope param. |
| Policy block | **`delete_linear_issue`** scope | Cedar can't see message content, so masking is enforced in code; the policy blocks the delete scope at exchange time. |
| Attendee zone model | Each attendee = own org + **default zone** (mandatory) | A zone holds one set of apps/resources, so a shared zone can't hold ~30 attendees' duplicates. |
| Vault vs WIF | **Use vault; teach WIF** | WIF needs a per-zone issuer trusted by each provider; ~30 zones makes that infeasible. The teachable contrast: vault returns the same static secret on every exchange, WIF returns a short-lived scoped token. |

### Verified technical facts

- **Package versions:** `@keycardai/mcp@^0.5.0`, `@keycardai/oauth@^0.8.2`, `@modelcontextprotocol/sdk@^1.x`, `express@^5`, `ai@^6`, `@ai-sdk/anthropic@^3`, `zod@^3`.
- **Auth wiring (protect the MCP server):**
  ```ts
  import { mcpAuthMetadataRouter } from "@keycardai/mcp/server/auth/router";
  import { requireBearerAuth } from "@keycardai/mcp/server/auth/middleware/bearerAuth";

  app.use(mcpAuthMetadataRouter({
    oauthMetadata: { issuer: KEYCARD_URL },
    scopesSupported: ["mcp:tools"],
    resourceName: MCP_RESOURCE_URI,            // full URL incl. /mcp
  }));
  const bearerAuth = requireBearerAuth({
    issuers: KEYCARD_URL,
    audiences: MCP_RESOURCE_URI,               // binds token aud (origin-only check at runtime)
    requiredScopes: ["mcp:tools"],
  });
  app.post("/mcp", bearerAuth, handler);        // + GET, DELETE
  ```
- **Vault brokering:** the Anthropic key (and the Supabase connection string, if chosen) live in `keycard.toml` `[[credentials.default]]` mapped to env vars, and `keycard run -- npm start` injects them. Nothing static in code or `.env`.
- **Gotchas to teach (and to not trip over):**
  - Resource URI is **exact-match** at the STS: register the MCP resource as the **full URL including `/mcp`**, and always pass `resource` explicitly in token exchange.
  - `requireBearerAuth` audience check is **origin-only** (scheme+host+port, not path); path correctness still matters upstream at the STS.
  - The incoming user bearer is read in the tool handler via `extra.authInfo?.token` (MCP SDK context), not from Express.
  - Vault returns the static secret, not a scoped token. Say so when contrasting with WIF.
  - Never cache tokens/secrets app-side; `keycard run` injects the app's client credentials and vault secrets for local dev; fail loudly if Keycard is unavailable.

---

## Part 1: The code

### Repo layout

A single workshop repo with **per-chapter git branches/tags** as break-glass checkpoints (`ch1-scaffold`, `ch2-configure`, `ch3-protect`, `ch4-client`, `ch5-datastore`, `ch6-llm`, `ch7-linear`, `ch8-policy`, `final`). Attendees can `git checkout ch3-protect` to recover if they mangle their project.

```
keycard-workshop/
├── README.md                  # what this is, prereqs, how to use chapter branches
├── WORKSHOP-BUILD-PLAN.md     # this file (internal)
├── WORKSHOP-CONTENT.md        # the master outline (Google-Doc equivalent)
├── docs/                      # attendee-facing chapters (Astro Starlight)
├── keycard.toml               # [org].id, [zone].id, [[credentials.default]] (vault → env: ANTHROPIC_API_KEY, maybe Supabase connstring)
├── .env.example               # KEYCARD_URL, PORT (runtime only; never in keycard.toml)
├── package.json
├── tsconfig.json
└── src/
    ├── server.ts              # Express app, metadata router, bearer middleware, MCP transport
    ├── keycard.ts             # TokenExchangeClient for OAuth resources (Linear, Supabase-if-OAuth)
    ├── pii.ts                 # PII-masking (ai-sdk or OpenAI), Anthropic key from vault env
    └── tools/
        ├── index.ts           # registers all tools on the McpServer
        ├── read-records.ts    # Supabase read (vault connstring, or token exchange if OAuth)
        ├── create-issue.ts    # LLM-mask → Linear create (token exchange → write scope)
        └── delete-issue.ts    # Linear delete (token exchange → delete scope; policy-blocked)
```

### The MCP server: tools

| Tool | Resource | Mechanism | Notes |
|---|---|---|---|
| *(tools/list)* | n/a | n/a | MCP discovery; inherent. "The agent sees only what you expose." |
| `read_customer_records` | Supabase | vault connstring, or token exchange (read scope) if OAuth | Reads the fake-PII table. |
| `create_linear_issue` | Linear | token exchange → write scope | Runs `pii.ts` first, posts **masked** content. The headline "wow." |
| `delete_linear_issue` | Linear | token exchange → delete scope (overpermissioned) | **Denied by policy** in the policy chapter. |

### PII masking (`src/pii.ts`)

Identify PII and return masked text, for example `{ maskedText, detectedEntities[] }` (entities kept to NAME, EMAIL, SSN, PHONE, ADDRESS, CREDIT_CARD). The Anthropic key is **vault-brokered** (`process.env.ANTHROPIC_API_KEY`, injected by `keycard run`); no key in code or `.env`. **Open (R7):** ai-sdk (`generateObject` with Claude) vs the OpenAI privacy filter. If ai-sdk + Claude, the vault key plugs straight into `@ai-sdk/anthropic`.

> Confirm the exact current model id during the PoC build via the `claude-api` skill; do not hard-code from memory.

### Token exchange (`src/keycard.ts`)

`TokenExchangeClient` from `@keycardai/oauth`, using **discovery** for the token endpoint. One helper per OAuth resource (Linear; Supabase if OAuth), each requesting only its scope and passing the **incoming user bearer as subject token** with an **explicit `resource`**. This is the load-bearing teaching moment for token exchange. The Anthropic path does **not** use token exchange; it reads the vault-injected key.

---

## Part 2: Keycard console setup (what attendees configure)

All in the attendee's **own default zone**. Resources before the application that depends on them.

1. **Sign in** at `console.keycard.ai` via Keycard social login or a per-person GitHub/Google OAuth app (R2). Tour: Zone, Providers, Applications, Resources, Sessions/Users/Audit/Grants. Explain the prepopulated **Keycard CLI application** and the platform-injected **Events API** + **OIDC userinfo** resources.
2. **MCP server resource.** Resources → Add → Manually. Identifier = **full MCP URL incl `/mcp`** (standard port, e.g. `http://localhost:8000/mcp`). Credential provider = **Zone Provider**. "Provided by" deferred to the application step.
3. **Supabase resource (R8).** Either an **OAuth** resource (wildcard redirect URI) or a **Vault** resource holding the connection string.
4. **Anthropic resource (Vault).** Resources → Add → Manually. Credential provider = **Vault**, holding a provided API key, mapped to `ANTHROPIC_API_KEY` in `keycard.toml [[credentials.default]]`.
5. **Linear resource (your own OAuth app).** In Linear, create your own OAuth app (Settings → API → Applications), set the redirect URI Keycard gives you, and note its client ID/secret. Then Resources → Explore Resources → Linear API, enter your client ID/secret + scopes. This provisions the Linear OAuth provider.
6. **Application.** Add Manually. Credentials = Client ID & Secret. **Consent** = `required` or `implicit` (decide at runthrough). **Dependencies** = MCP + Supabase + Anthropic + Linear. **Provides** = MCP server resource only.

> **Two directions of identity (teach this; it will be asked):**
> 1. *App → Keycard* (the server proving it is the registered application). Locally, `keycard run` injects a session-brokered client ID/secret bootstrapped from the attendee's interactive login; nothing static in code. Deployed, this becomes workload identity from the runtime's OIDC.
> 2. *Keycard → resource* (getting credentials for Supabase / Anthropic / Linear): **token exchange** for OAuth resources, **vault** for static secrets. WIF (Keycard as issuer, keyless short-lived tokens) is the production path we discuss but don't use, because it needs a per-zone issuer trusted by each provider.

---

## Part 3: Shared infrastructure (instructor pre-work)

| Item | Status | Action |
|---|---|---|
| Anthropic workspace + **multiple API keys** | ✅ workspace created (Jelmer; Kim+Holly admin) | Generate several keys (rate-limiting), distribute on tables; attendees store one in their zone's vault. Set spend limits; delete keys after. |
| **Supabase** project + **fake PII dataset** | ⏳ | Stand up a project, seed an obviously-fake customer table. Decide OAuth-wildcard vs vault connection string (R8). |
| **Linear** (per-person OAuth apps) | ⏳ | No shared app to provision. Confirm attendees can register a Linear OAuth app (and whether GitHub-federated Linear signup works). |
| Sign-in IdP | ⏳ **R2** | Confirm Keycard social login sidesteps the issuer problem; else provide per-person GitHub/Google OAuth apps. Must work for signup and zone login. |
| Workshop repo + chapter branches | ⏳ | Build during PoC; tag each checkpoint. |
| Slack comms workspace | ⏳ | Invite link in prereqs. |
| Discord private channel | ⏳ | For ongoing/after. |

**Fake-PII dataset:** obviously synthetic (per global rule). Clearly-fictional names + structurally-valid-but-fake emails/SSNs/phones so the masking demo is convincing without implying real people.

---

## Part 4: Attendee docs (chapters)

Each chapter ships: written steps + example coding-agent prompts + a checkpoint + a break-glass branch link. Live demo, work time, checkpoint gate. **Chapter breaks and timings are TBD until a timed runthrough.** The docs site (`docs/`) already encodes this order.

- **Ch.0: Prereqs & setup.** Node/npm, GitHub, a local coding agent, Slack invite, a Linear account. Clone repo.
- **Ch.1: Scaffold the MCP server.** MCP TS SDK + Express, stubbed tools. *Checkpoint: `tools/list` works.*
- **Ch.2: Configure Keycard (console).** Sign in, tour, add the 4 resources, create the application. *Checkpoint: app + resources exist; dependencies/provides set.*
- **Ch.3: Protect the MCP server.** Install SDK, `mcpAuthMetadataRouter` + `requireBearerAuth`, local config, `keycard run`. *Checkpoint: unauthenticated `/mcp` is rejected.*
- **Ch.4: Connect your agent.** Add to Coding Agent, sign in through the zone, verify in audit log. *Checkpoint: agent authenticates, `tools/list` works with a real identity.*
- **Ch.5: Read the datastore (Supabase).** Token exchange (if OAuth) or vault connection string. *Checkpoint: tool returns fake records; visible in audit log.*
- **Ch.6: Integrate the LLM (Anthropic).** Vault-brokered key; mask PII (ai-sdk or OpenAI). Contrast vault vs WIF. *Checkpoint: masked text for a sample record.*
- **Ch.7: Integrate Linear.** Your own OAuth app + consent; token exchange for write; post masked issue; wire delete with overpermissioned scope. *Checkpoint: masked issue appears in Linear.*
- **Ch.8: Policy.** Cedar intro; activate a `forbid` on the delete scope; agent delete → denied. *Checkpoint: denied delete in audit log.*
  ```cedar
  // Representative; verify exact scope/resource strings against the live Linear resource
  @id("block-linear-delete")
  forbid (principal, action, resource)
  when { context has scopes && context.scopes.contains("issues:delete") };
  ```
- **Ch.9: Completed walkthrough + wrap-up.** Full run (auth → read → mask+post → blocked delete → audit log). Survey, next steps.

---

## Risks & open items

- **R1: WIF multi-tenancy: RESOLVED (vault).** Per-attendee zones are mandatory, and WIF can't trust ~30 distinct zone issuers, so the workshop uses **vault** (Anthropic; Supabase if connection-string) and **per-person OAuth apps** (Linear; Supabase if OAuth). WIF is taught as the production path, not used. This is now a teaching point, not a blocker.
- **R2: Sign-in IdP (open):** does Keycard's new social login sidestep the issuer problem? If yes, use it. If not, per-person GitHub/Google OAuth apps. Must work for signup and zone login. Confirm before finalizing Ch.2/Ch.4.
- **R3: Anthropic key distribution:** multiple keys on the tables (rate-limiting); attendees paste one into their vault resource. Linear is self-created per person, so no shared-credential distribution there anymore.
- **R4: `consent: required` vs `implicit`:** `required` shows the consent screen (good teaching), `implicit` is smoother. Decide at runthrough.
- **R5: Local resource identifier:** standardize a port (e.g. 8000) so each attendee's `http://localhost:PORT/mcp` matches their registered resource, avoiding `invalid_target`.
- **R6: Per-tool scope enforcement:** the SDK gates scopes at the resource level (`mcp:tools`); the delete block is the Cedar/token-exchange path. Masking is code, delete-block is policy.
- **R7: PII-masking tool (open):** ai-sdk (`generateObject` with Claude, vault key) vs the OpenAI privacy filter. (The earlier ai-sdk-vs-native-SDK WIF question is moot now that Anthropic is vault.)
- **R8: Supabase access pattern (open):** OAuth with wildcard redirect (demonstrates token exchange) vs connection string in vault (demonstrates vault). Recommendation: OAuth, so the datastore and Linear both show token exchange and Anthropic carries the vault lesson, giving one clean example of each. Decide at PoC.

---

## Verification (PoC end-to-end)

1. `keycard run --zone <zone-id> -- npm start` (injects the app's client credentials and the vault-brokered Anthropic key; Supabase per chosen pattern).
2. `keycard auth resource --zone <zone-id> <mcp-resource-uri>` to authenticate + consent in one step.
3. Connect a local coding agent (Claude Code / Cursor); confirm `tools/list`.
4. **read** → returns fake records. **create** → a Linear issue appears with PII **masked**. **delete** → **denied** (after the policy chapter).
5. **Audit log** shows: sign-in, token exchanges for Linear (and Supabase if OAuth) with distinct scopes (`status: allowed`), the vault retrieval for Anthropic, and the **denied** delete (`status: denied` + policy reason).
6. Before tagging each chapter branch, run that chapter's checkpoint from a clean clone to validate the break-glass path.

> Run a full **timed dry-run** end-to-end before setting chapter boundaries and durations.
