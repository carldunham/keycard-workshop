# AIE:WF 2026 Keycard Workshop — Build Plan

> Working build plan for producing the workshop: code, Keycard console setup, shared infrastructure, and attendee-facing docs.
> Linear: [AIE:WF 2026 Workshop](https://linear.app/keycardlabs/project/aiewf-2026-workshop-591f4d58deb6) · PoC: [MAR-710](https://linear.app/keycardlabs/issue/MAR-710/build-workshop-poc)
> Last updated: 2026-06-08

---

## Context

Attendees build an **LLM-enhanced custom MCP server protected by Keycard**, from scratch, and walk away with: their own Keycard account/zone, a working MCP server they can run against their own coding agent, and a concrete mental model for the two questions the workshop answers — *how do I protect my MCP server, and how do I protect the resources it talks to?*

The teaching arc is the **complete delegation chain**: a user authenticates (GitHub social login → Keycard zone IdP), their coding agent calls the MCP server with a bearer token, and the server uses **RFC 8693 token exchange** to mint least-privilege, per-tool credentials for downstream resources (Snowflake, Linear) — with an LLM step that masks PII before anything leaves the building, and a **Cedar policy** that visibly blocks an overpermissioned action. Every hop shows up in the audit log.

This plan reflects two locked decisions: **Snowflake-via-WIF** as the PII datastore, and **a full written build plan** as the first deliverable (build follows after review).

---

## Locked decisions & corrections to the outline

| Topic | Decision | Note |
|---|---|---|
| Language / framework | TypeScript, Express 5, Streamable HTTP | Canonical base: `mcp-server-typescript-express` template, evolving toward `mcp-brokered-credentials-typescript`. |
| Datastore | **Snowflake (WIF / External OAuth)** | See **Risk R1** — multi-tenant issuer trust. Vault fallback documented. |
| LLM | **Anthropic Claude** via `ai@^6` + `@ai-sdk/anthropic@^3`, `generateObject` | Brokered through **Keycard vault** (static key), *not* WIF. Skip Vercel AI Gateway. |
| Integration target | **Linear** (create + delete issues) | Slack is the **attendee comms workspace only**. The "Slack output / OAuth provider (GitHub, Slack)" bullets in the outline are stale — ignore. |
| Token exchange client | **`TokenExchangeClient`** (`@keycardai/oauth`) | We need *per-tool least-privilege scopes* (read vs write vs delete); `AuthProvider.exchangeTokens()` has no scope param. Skill confirms `TokenExchangeClient` for per-call scopes. |
| Policy block | **`delete_linear_issue`** scope | PII-unmasking can't be enforced by Cedar (it doesn't see message content) — masking is enforced in *code*. The policy demo blocks the *delete scope* at token-exchange time. Clean, binary, demoable. |
| Attendee zone model | Each attendee = own org + **default zone** | Maximizes "you walk away with your own setup"; maximizes shared-credential distribution cost (see R1). |

### Verified technical facts (from research)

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
- **Gotchas to teach (and to not trip over):**
  - Resource URI is **exact-match** at the STS — register the MCP resource as the **full URL including `/mcp`**, and always pass `resource` explicitly in token exchange.
  - `requireBearerAuth` audience check is **origin-only** (scheme+host+port, not path) — path correctness still matters upstream at the STS.
  - The incoming user bearer is read in the tool handler via `extra.authInfo?.token` (MCP SDK context), not from Express.
  - Never cache tokens/secrets app-side; `keycard run` injects vault creds; fail loudly if Keycard is unavailable.

---

## Part 1 — The code

### Repo layout

A single workshop repo with **per-chapter git branches/tags** as break-glass checkpoints (`ch1-scaffold`, `ch2-protect`, `ch3-resources`, `ch4-client`, `ch5-linear`, `ch6-policy`, `final`). Attendees can `git checkout ch3-resources` to recover if they mangle their project.

```
keycard-workshop/
├── README.md                  # what this is, prereqs, how to use chapter branches
├── WORKSHOP-BUILD-PLAN.md     # this file (internal)
├── docs/                      # attendee-facing chapters (see Part 4) — likely a docs site
├── keycard.toml               # [org].id, [zone].id, [credentials] (vault → env mapping)
├── .env.example               # KEYCARD_URL, PORT (runtime only — never in keycard.toml)
├── package.json
├── tsconfig.json
└── src/
    ├── server.ts              # Express app, metadata router, bearer middleware, MCP transport
    ├── keycard.ts             # TokenExchangeClient setup, per-resource exchange helpers
    ├── pii.ts                 # generateObject PII-masking (ai-sdk + Anthropic)
    └── tools/
        ├── index.ts           # registers all tools on the McpServer
        ├── read-records.ts    # Snowflake read (token exchange → read scope)
        ├── create-issue.ts    # LLM-mask → Linear create (token exchange → write scope)
        └── delete-issue.ts    # Linear delete (token exchange → delete scope; policy-blocked)
```

### The MCP server: tools

| Tool | Resource | Scope (least-privilege) | Notes |
|---|---|---|---|
| *(tools/list)* | — | — | MCP discovery; inherent. Teaches "the agent sees only what you expose." |
| `read_customer_records` | Snowflake | read-only | Token-exchange user bearer → Snowflake-audience token; query fake-PII table. |
| `create_linear_issue` | Linear | `issues:create` (+comment) | Runs `pii.ts` first → posts **masked** content. The headline "wow." |
| `delete_linear_issue` | Linear | `issues:delete` (overpermissioned) | Token exchange for delete scope is **denied by policy** in Ch.6. |

### PII masking (`src/pii.ts`)

`generateObject` with a Zod schema → `{ maskedText, detectedEntities[] }`. Keep entities to a tight set (NAME, EMAIL, SSN, PHONE, ADDRESS, CREDIT_CARD). The Anthropic key comes from `process.env.ANTHROPIC_API_KEY`, **injected by `keycard run` from vault** — no key in code or `.env`.

```ts
const PiiResult = z.object({
  maskedText: z.string(),
  detectedEntities: z.array(z.object({
    type: z.enum(["NAME","EMAIL","SSN","PHONE","ADDRESS","CREDIT_CARD"]),
    original: z.string(), masked: z.string(),
  })),
});
// generateObject({ model: anthropic("claude-sonnet-4-6"), schema: PiiResult, system, prompt })
```
> Confirm the exact current model id during the PoC build via the `claude-api` skill — do not hard-code from memory.

### Token exchange (`src/keycard.ts`)

`TokenExchangeClient` from `@keycardai/oauth`, using **discovery** for the token endpoint (never hard-code). One helper per resource, each requesting only its scope and passing the **incoming user bearer as subject token** and an **explicit `resource`**. This is the load-bearing teaching moment: the same user identity, three different least-privilege credentials, full audit trail.

---

## Part 2 — Keycard console setup (what attendees configure)

All in the attendee's **own default zone**. Order matters (resources before the application that depends on them).

1. **Sign in** — GitHub social login at `console.keycard.ai` (⚠️ **R2** — ENG dependency). Tour: Zone, Providers, Applications, Resources, Sessions/Users/Audit/Grants. Explain the prepopulated **Keycard CLI application** and the platform-injected **Events API** + **OIDC userinfo** resources so they aren't mysterious.
2. **MCP server resource** — Resources → Add → Manually. Identifier = **full MCP URL incl `/mcp`** (e.g. `http://localhost:8000/mcp` for local). Credential provider = **Zone Provider** (keycard-sts mints the bearer the agent presents). "Provided by" deferred to the application step.
3. **Snowflake resource** — credential provider per **R1 outcome** (Zone Provider/WIF if issuer-trust is solved, else **Vault** with shared service credential). Shared external resource → no "Provided by Application."
4. **Anthropic resource (vault)** — Resources → Add → Manually. Credential provider = **Vault**, holding the shared workshop Anthropic key. Mapped to `ANTHROPIC_API_KEY` in `keycard.toml [credentials]`.
5. **Linear API resource** — Resources → **Explore Resources → Linear API**. Enter the **shared workshop Linear app** client ID/secret + scopes. This **auto-provisions a Linear OAuth provider** (point it out). Shared external resource → no "Provided by."
6. **Application** — Applications → Add → Manually. Credentials = Client ID & Secret. **Consent** = `required` (or `implicit` for a smoother demo — decide during runthrough; only `required`/`implicit` are valid). **Dependencies** = MCP + Snowflake + Anthropic + Linear. **Provides** = MCP server resource only (explain: the app *hosts* the MCP endpoint; it *consumes* the others).

> The two storage spots for the app `client_secret`: Keycard (the app record) **and** the attendee's environment (via `keycard run` / vault), brokered into the process. Never committed.

---

## Part 3 — Shared infrastructure (instructor pre-work)

Built **once** by Kim/Keycard before the event, then distributed to every attendee zone.

| Item | Status | Action |
|---|---|---|
| Anthropic workspace + spend-limited key | ✅ created (Jelmer; Kim+Holly admin) | Distribute one shared key for attendees to store in their zone's **vault** resource. De-provision after. |
| Snowflake account + DB/schema + **fake PII dataset** | ⏳ | Stand up account (add Kim), seed an obviously-fake customer table, configure **External OAuth (Keycard issuer)** *or* a shared key-pair for vault fallback. Reference the `autonomous-agent-snowflake-wif` template for Snowflake connection mechanics (adapt from no-user → user-delegated token exchange). **Blocked on R1.** |
| Linear workspace (Basic) + **one OAuth app** | ⏳ | Create workspace (purge after). One OAuth app; everyone uses the same client ID/secret; user identity flows through per-attendee. Confirm GitHub-federated Linear signup works. |
| GitHub social login (Keycard zone IdP **and** signup) | ⏳ **ENG, PENDING** | **R2.** Contingency: Google OAuth (we provide) → worst case email/password. |
| Workshop repo + chapter branches | ⏳ | Build during PoC; tag each checkpoint. |
| Slack comms workspace | ⏳ | Invite link in prereqs. |
| Discord private channel | ⏳ | For ongoing/after. |

**Fake-PII dataset:** obviously synthetic (per global rule — no real-looking fake data passed as genuine). Use clearly-fictional names + structurally-valid-but-fake emails/SSNs/phones so the masking demo is visually convincing without implying real people.

---

## Part 4 — Attendee docs (chapters)

Each chapter ships: written steps + example coding-agent prompts + a checkpoint + a break-glass branch link + (stretch) pre-written skills. Live instructor demo, then work time, then a checkpoint gate before moving on. **Exact chapter breaks and timings are TBD until a timed runthrough** — the structure below is the content spine.

- **Ch.0 — Prereqs & setup:** Node/npm, GitHub account, a local coding agent, Slack invite. Clone repo.
- **Ch.1 — Scaffold the MCP server:** MCP TS SDK + Express, server structure, **stubbed** tools (placeholder data, no Keycard yet). *Checkpoint: `tools/list` works in their agent.*
- **Ch.2 — Configure Keycard (console):** sign in, tour, add the 4 resources, create the application (Part 2). *Checkpoint: app + resources exist; dependencies/provides set.*
- **Ch.3 — Protect the server + wire SDK:** install SDK, add `mcpAuthMetadataRouter` + `requireBearerAuth`, then datastore read + LLM masking via token exchange / vault injection. *Checkpoint: authenticated tool call reads data; PII masked locally.*
- **Ch.4 — Client authentication:** connect the local agent (prefer **Resources → Add to Coding Agent**), GitHub login through the zone, verify user + token exchange in audit log. *Checkpoint: agent authenticates and lists tools.*
- **Ch.5 — Integrate Linear:** token exchange for Linear write scope; tool looks up data → masks → posts to Linear (and requests the overpermissioned delete scope, to be blocked next). *Checkpoint: a masked issue appears in Linear.*
- **Ch.6 — Policy:** intro to Cedar / default vs custom policies / sets & versioning; write + validate + activate a `forbid` policy on the delete scope; ask the agent to delete → **denied**. *Checkpoint: denied delete visible in audit log.*
  ```cedar
  // Representative — verify exact scope/resource strings against the live Linear resource
  @id("block-linear-delete")
  forbid (principal, action, resource)
  when { context has scopes && context.scopes.contains("issues:delete") };
  ```
- **Ch.7 — Completed walkthrough + wrap-up:** full run (auth → read → mask+post → blocked delete → audit log review). Feedback survey, next steps (build an agent, deploy the server, Keycard CLI for coding agents, Discord).

---

## Risks & open items (resolve before/at PoC)

- **R1 — Snowflake-WIF multi-tenancy (highest):** per-attendee zones ⇒ ~30 STS issuers; Snowflake External OAuth trusts specific issuer(s). **Resolve with ENG:** can Snowflake trust a shared/parent Keycard issuer? If not, either (a) use **one shared workshop zone** (trades away "your own zone"), or (b) broker Snowflake via **vault** with a shared service credential (works per-zone trivially; reframe WIF as the cloud/production evolution shown in a demo). Plan documents the vault fallback so the workshop is never blocked.
- **R2 — GitHub social login (ENG, PENDING):** must work for **both** Keycard signup and zone login. Contingency: Google OAuth → email/password. Confirm before finalizing Ch.2/Ch.4.
- **R3 — Shared-credential distribution:** Anthropic key + Linear client ID/secret must land in each attendee zone. Simplest = attendees paste provided values during Ch.2. Confirm that's acceptable (vs pre-provisioning).
- **R4 — `consent: required` vs `implicit`:** `required` shows the consent screen (good teaching) but adds clicks; `implicit` is smoother. Decide during runthrough.
- **R5 — Local resource identifier:** attendees run on `localhost` with varying ports → the MCP resource identifier (`http://localhost:PORT/mcp`) must match what each registers. Standardize a port (e.g. 8000) in `.env.example` to avoid `invalid_target`.
- **R6 — Per-tool scope enforcement:** SDK gates scopes at the resource level (`mcp:tools`); true per-tool authorization is the Cedar/token-exchange path we use for the delete block. Keep the framing accurate — masking is code, delete-block is policy.

---

## Verification (PoC end-to-end)

1. `keycard run --zone <zone-id> -- npm start` (injects app client secret + Anthropic key from vault).
2. `keycard auth resource --zone <zone-id> <mcp-resource-uri>` to authenticate + consent in one step.
3. Connect a local coding agent (Claude Code / Cursor); confirm `tools/list`.
4. **read** → returns fake records. **create** → a Linear issue appears with PII **masked**. **delete** → **denied** (after Ch.6 policy).
5. **Audit log** shows: GitHub login, three token exchanges with distinct scopes/audiences (`status: allowed`), and the **denied** delete (`status: denied` + policy reason).
6. Before each chapter branch is tagged, run the checkpoint for that chapter from a clean clone to validate the break-glass path.

> Run a full **timed dry-run** end-to-end before setting chapter boundaries and durations — that data is what turns this spine into a schedule.
