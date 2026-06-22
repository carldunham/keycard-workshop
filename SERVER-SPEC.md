# Workshop MCP Server: Spec

> The PoC for the AIE:WF 2026 Keycard workshop: a **support-escalation** MCP server that attendees receive **working but deliberately insecure**, then secure with Keycard over 1–2 hours. This spec describes the v1 scaffold (built first, on `main`), the end state, and how each chapter moves one variable from insecure → governed.
>
> Companion docs: `WORKSHOP-CONTENT.md` (master outline), `WORKSHOP-BUILD-PLAN.md` (internal build plan) — both gitignored; `docs/` (attendee site, written after the PoC works).
> Status: **Checkpoints 0–4 built and verified + Ch.7 scope-cap policy live** (v1 scaffold + Keycard-protected `/mcp` + Supabase datastore via per-request vault exchange + LLM masking/labels via per-request Anthropic vault exchange + Linear via per-request scoped OAuth exchange, god key deleted + zone policy set capping Linear scopes, delete denied by policy). This spec tracks the build.

---

## 1. Scenario: support → engineering escalation across a PII boundary

A SaaS company's support desk. Customers pour PII into free-text ticket bodies (contact details, the occasional over-shared SSN, card number, or pasted password). A support engineer uses their coding agent + this MCP server to:

1. **Read** the support ticket queue.
2. **Escalate** a ticket to engineering as a Linear issue.
3. **Delete** an escalation that engineering doesn't need.

The compliance boundary: support's ticket system is *allowed* to hold PII; engineering's issue tracker is *not*. Escalations must cross that boundary carrying the technical problem and a **ticket UUID** — engineering never needs the customer's identity, and anyone who legitimately does can follow the UUID back into the support system.

**Why this scenario:** the PII genuinely belongs in the source and genuinely must not reach the destination, so LLM masking is purposeful rather than decorative; "delete to clean up" is a believable agent over-reach for the policy chapter; and the whole thing needs zero backstory.

---

## 2. The v1 scaffold: everything works, nothing is governed

Attendees clone a **fully working** server (Express 5 + Streamable HTTP, stateless, official `@modelcontextprotocol/sdk` idioms) and use it from their coding agent in the first ten minutes. It has **three leaks by design**:

| Leak | Where it lives | The fix (chapter) |
|---|---|---|
| **Open server** — `/mcp` is unauthenticated; anyone on the network can call every tool | `src/server.ts` | Bearer auth via Keycard (Ch.2) |
| **Shared god credential** — a full-access *personal* Linear API key in plain text in `.env` on every laptop. Grants far more than any call needs (escalate only needs `issues:create`); Linear attributes every action to the lone key owner, so it can't tell which agent did what; the secret never rotates | `.env` → `src/linear.ts` | Per-user, per-call credential issuance via token exchange + vault (Ch.4–6); scope-cap policy (Ch.7) |
| **Raw content** — escalation copies the ticket verbatim into Linear, PII and all | `src/tools/escalate-ticket.ts` | LLM masking before the boundary (Ch.5) |

**The delegation through-line.** The shared key has no concept of *which of you*. Linear attributes every issue to the single account the key belongs to (the workshop's `learn@keycard`), so with 30 agents pointed at it the activity log is one indistinguishable identity: you can't tell who escalated what, can't audit one attendee, can't revoke one without cutting off all 30. This is the workshop's spine, fixed in two layers. **Ch.3** (agent login): token exchange carries each caller's bearer as the subject token, so Keycard's audit log attributes every tool call to the real attendee, unconditionally, whatever the downstream credential is. **Ch.6** (Linear OAuth, `actor=user`): the brokered Linear token acts as the attendee, so Linear attributes the issue to their real account; a server-built footer names the app that filed it (`KEYCARD_CLIENT_ID`). Scoping the key can't touch this; only delegation can.

Plus the governance gap: even after the leaks are fixed, nothing *limits* what the agent can request — the **scope-cap policy** (Ch.7) closes that.

The credential arc, in one line: **N shared god keys → 1 app-identity credential per user action → zero secrets (WIF, deployed demo).**

### Repo layout

The repo holds two independent projects as siblings: the MCP server and the docs site (deployed separately, the attendee-facing guide). They never share a `package.json` or `node_modules`. The server ships as **two pre-built folders**: attendees work in `support-escalation/` (the Chapter 0 baseline) and evolve it through the chapters, with `mcp-server/` alongside as the finished read-only reference (the end state, Chapters 6–7). The in-between checkpoints are materialized on demand from `cp-*` tags by `scripts/generate-checkpoints.sh` (break-glass).

```
keycard-workshop/
├── SERVER-SPEC.md  WORKSHOP-*.md       # spec + gitignored internal planning docs
├── checkpoints.tsv                     # <cp-tag> → <name> → <chapter> manifest
├── scripts/generate-checkpoints.sh   # break-glass: materialize an in-between checkpoint from its cp-* tag
├── docs/                               # Astro Starlight attendee site (own package.json)
├── mcp-server/                         # AUTHORING WORKBENCH + finished reference (Ch 6-7 end
│   │                                   #   state). The app evolves here, one clean commit +
│   │                                   #   cp-* tag per checkpoint; checkpoints are archived from it.
│   ├── package.json  tsconfig.json  README.md  .env.example
│   ├── data/tickets.json               # cp-0/cp-1: 5 fake tickets, fixed UUIDs; contact PII structured, over-shared PII in body.
│   │                                   #   Bodies are CUSTOMER-VOICE (first person; PII arrives inside pasted artifacts:
│   │                                   #   a refund form, a dashboard config, a CSV excerpt, a HAR header). Never
│   │                                   #   narrate the PII ("she provided her SSN…") — narrated/dense PII makes coding
│   │                                   #   agents lecture and offer to redact mid-demo (observed 2026-06-11).
│   ├── data/seed.sql                   # cp-2 replaces tickets.json with the SAME five tickets as SQL (table + RLS-on-no-policies
│   │                                   #   + inserts, dollar-quoted bodies). Instructor seeds the shared Supabase project;
│   │                                   #   self-paced readers run it in their own project's SQL Editor.
│   └── src/
│       ├── server.ts                   # Express 5 + stateless Streamable HTTP; /mcp unauth in v1, Keycard-protected from cp-1
│       ├── keycard.ts                  # cp-2: TokenExchangeClient (module-level) + exchangeForCredential(subjectToken, resource);
│       │                               #   cp-4 grows an optional scope param (passed through on the wire)
│       ├── pii.ts                      # cp-3: maskTicket(subject, body, auth) — mask + title + labels in ONE structured
│       │                               #   LLM call (ai v6 generateText + Output.object, claude-haiku-4-5), Anthropic key
│       │                               #   exchanged per request from the vault (see §4)
│       ├── tickets.ts                  # datastore module: local JSON through cp-1; cp-2 swaps internals → per-request supabase-js
│       ├── linear.ts                   # plain-fetch GraphQL: createIssue, trashIssue; god key from .env through cp-3;
│       │                               #   cp-4 swaps the seam → per-request scoped exchange (issues:create / write), Bearer header
│       └── tools/
│           ├── index.ts                # registerTools → 3 registrars
│           ├── get-tickets.ts          # get_support_tickets
│           ├── escalate-ticket.ts      # escalate_ticket (posts RAW in v1)
│           └── delete-issue.ts         # delete_issue (trash)
└── support-escalation/                 # pre-shipped Chapter 0 baseline (git archive of cp-0's mcp-server/).
                                          #   ← ATTENDEES clone the repo and work HERE for the whole workshop.
```

- **Attendee working directory:** `support-escalation/`. They `cd` in at Chapter 0 and evolve that one copy for the whole workshop. `mcp-server/` ships alongside as the finished server (Chapters 6–7 end state), used read-only as a reference to diff against or recover from. The in-between checkpoints (Chapters 2, 4, 5) aren't pre-shipped: if you fall behind, `scripts/generate-checkpoints.sh <chapter>` materializes that checkpoint into `_recovery/<name>/` (gitignored) from its `cp-*` tag, then you bring your `.env` and keep going.
- `.env` (v1): `PORT=8000`, `LINEAR_API_KEY` (shared workshop key; the comment block explains exactly why it's wrong), `LINEAR_TEAM_ID` (required, provided with the key; clear failure if missing). Ch.2 adds `KEYCARD_URL` + `MCP_RESOURCE_URL`. Ch.4 adds `KEYCARD_CLIENT_ID` + `KEYCARD_CLIENT_SECRET` (created in Ch.1, see §5) and `SUPABASE_URL` (config, not secret; doubles as the vault resource identifier, exact-match). The Supabase secret key never appears in `.env`. **Ch.6 deletes `LINEAR_API_KEY`** (and its warning block — the epitaph beat); `LINEAR_TEAM_ID` stays (config, not a credential; module-scoped in linear.ts as of cp-4).
- v1 has no Keycard dependencies; Chapter 2 adds `@keycardai/mcp`. No `keycard.toml` at any point (the workshop uses `.env`), no health endpoint, no session map. The code is the teaching material: as simple and readable as possible.
- Fake data rules: fictional names, `.example`/`.test` emails, `555-01xx` phones, `900-xx-xxxx` SSNs, gateway test cards. Nothing resembles a real person.

### Credential-acquisition seam

`src/linear.ts` isolates credential acquisition at the top of each function (`requireEnv("LINEAR_API_KEY")` through cp-3). The Ch.6 migration (BUILT, cp-4) swapped **only that part** for a Keycard token exchange with a per-function scope; the GraphQL calls didn't change (other than the OAuth `Bearer` header prefix — personal keys are sent bare, and Linear 400s a personal key sent with `Bearer`, though it accepts an OAuth token either way). `src/tickets.ts` is the same seam for the datastore (Ch.4: local JSON → Supabase client built with a vault-brokered key).

---

## 3. The three tools

Naming rule: **verb + the object the tool acts on (its input)**. Descriptions are written for agents and narrate the escalation story.

### 3.1 `get_support_tickets`

- **Input:** `{ ticketId?: string (uuid) }` — omit to list all, provide to fetch one.
- **Output:** `{ tickets: Ticket[] }` — raw tickets, PII intact (the agent is *inside* the support boundary; masking happens at the crossing, not the read).
- **v1:** reads `data/tickets.json`. **End state (Ch.4, BUILT):** reads Supabase via `supabase-js`, with the project's **secret API key** (`sb_secret_…`; the modern replacement for the legacy `service_role` JWT, deprecated end of 2026 — same `service_role` privileges, bypasses RLS) obtained **per-request** through token exchange against a vault resource (Supabase OAuth is Management-API-only and cannot read rows, so the datastore credential is necessarily a static secret → vault). Signatures grew an auth param: `loadTickets(auth)` / `getTicket(id, auth)`, subject token = `extra.authInfo.token` from the MCP SDK. The tickets table has RLS on with zero policies, so the secret key is the only read path.

### 3.2 `escalate_ticket`

- **Input:** `{ ticketId: string (uuid) }`.
- **v1 behavior (the leak):** title `[support-escalation] <subject>`; body = ticket body **verbatim** + customer contact fields + ticket UUID; posted with the shared god key.
- **Priority (v1, deterministic):** `severity → Linear priority` via a static lookup (`critical→1` Urgent, `high→2`, `medium→3`, `low→4`). The input is already a structured enum, so this is a table, **not** an LLM call — the teaching contrast for Ch.5. **Status:** the tool omits `stateId`, and the team has **Triage enabled**, so escalations land in the **Triage** queue (verified: API-created issues route to `triage`). This is the right semantic for agent-filed issues — a human accepts/routes them rather than them appearing mid-board — and it needs no code (the team setting does the routing). Holds across Ch.6, since API-created issues are exactly what Triage catches.
- **Labels (Ch.5, LLM — BUILT):** assigning issue labels *is* a real classification task, so it joins the §4 structured-output call — one pass masks PII **and** returns `labels` (constrained to the workspace's existing label set via `z.enum`). Built: `linear.ts` grew `getLabelIds(names)` (an `issueLabels(filter: { name: { in: … } })` query over the existing `linearRequest` helper; god-key acquisition untouched) and `createIssue` gained an optional `labelIds` param — Linear matches on IDs, not names, so names resolve at the last moment before `issueCreate`. The chapter's framing: "the LLM doesn't just redact — it triages," and "use a table where the answer is deterministic, the model only where judgment helps."
  - **Planned label taxonomy** (create workspace-level in Linear before Ch.5; the Ch.5 `generateObject` schema is a Zod enum of exactly these names, mapped name→`labelId` at runtime — keep names stable):

    | Label | Covers | Seed ticket |
    |---|---|---|
    | `payments` | billing, charges, invoicing, refunds | double-charge (critical) |
    | `webhooks` | webhook delivery, dispatch, signing | deliveries stopped post-migration |
    | `data-export` | exports, reports, CSV/downloads | CSV truncation |
    | `auth` | login, SSO, sessions, IdP | SSO loop |
    | `frontend` | UI, theming, client-side state | dark-mode reset |
    | `api` | REST/GraphQL endpoints, request/response errors, rate limits, API keys & tokens, SDKs, versioning | (headroom) |
    | `infrastructure` | deploys, region routing, scaling, uptime/outages, databases, background jobs & queues, performance | (headroom) |
    | `notifications` | email, SMS, push, in-app alerts, digests, notification preferences/delivery | (headroom) |

    All 8 created workspace-level and verified present with exact names (2026-06-09); flat labels, not an exclusive group. The three headroom labels are deliberate: they prove the classifier *discriminates* rather than 1:1 pattern-matching, and cover off-script escalations. **Disambiguation** (the boundary that matters, since all three involve "sending/receiving" — scope by direction + audience): `api` = inbound requests the customer calls; `webhooks` = outbound machine-to-machine events; `notifications` = outbound human-facing messages. `security` is intentionally excluded — leaked credentials are the *masking* lesson (§4), not an issue category, and a `security` label would blur the two.
- **End state:** `maskTicket()` (§4) rewrites the whole crossing — model-written `[case]` title, masked body, labels; the issue carries those + non-PII metadata (`plan_tier`, `severity`) + the ticket UUID; the Linear token is exchanged per-request with scope **`issues:create`** (a *sibling* of `write`, not a subset — creation is untouched by the policy cap).
- **Output (v1):** `{ ticketId, issueId, identifier, url }`. **End state adds** `{ maskedText, detectedEntities }` — honest contract evolution, introduced with the masking chapter. `detectedEntities` carries **types + placeholders only, never raw values** (returning captured PII up the chain would defeat the lesson).

### 3.3 `delete_issue`

- **Input:** `{ issueId: string }` (as returned by `escalate_ticket`).
- **Behavior:** `issueDelete` — a **trash** (recoverable, 30-day grace; Linear's normal delete). Permanent delete requires `admin`, which the Linear OAuth app was never granted (scopes are `read`/`issues:create`/`write` only) — least-privilege enforced by Linear itself, the first of two layers.
- **v1:** succeeds via the god key. **cp-4 (BUILT):** the exchange requests `write` and succeeds — nothing refuses it until the Ch.7 cap. **End state (Ch.7 — BUILT, verified 2026-06-12):** the exchange requests `write` → **denied by the scope-cap policy**; no Linear call is made (the exchange throws before `linearRequest`). The tool surfaces the STS `error_description` verbatim via `OAuthError` → MCP `isError`, and it's genuinely clear with zero code changes: `Access denied by policy. Policy set: <id>. Policy set version: <id>. Determining policies: <id>::linear-scope-cap.` — it names the policy's Cedar `@id`.
- **Output:** `{ success, issueId }` (after Ch.7, a denied delete returns the policy error above as the tool error).

---

## 4. PII masking (`src/pii.ts`, Ch.5 — BUILT)

```ts
export type EntityType = "NAME" | "EMAIL" | "PHONE" | "SSN" | "ADDRESS" | "CREDIT_CARD" | "CREDENTIAL";

export interface MaskResult {
  title: string;                                                 // LLM-WRITTEN engineering-facing case summary (no PII by construction)
  maskedText: string;                                            // PII → numbered [TYPE_n] placeholders
  detectedEntities: { type: EntityType; placeholder: string }[]; // types only, never raw values; placeholder regex-enforced ^\[[A-Z_]+(_\d+)?\]$
  labels: IssueLabel[];                                          // 1–3 names from the §3.2 taxonomy (z.enum, .min(1).max(3))
}

export function maskTicket(subject: string, body: string, auth: AuthInfo): Promise<MaskResult>;
```

- **Implementation (as built):** ai-sdk v6 `generateText` + `Output.object({ schema })` + `@ai-sdk/anthropic` with a zod schema matching `MaskResult`. (The spec originally said `generateObject`; ai v6 deprecated it in favor of `generateText` with the `output` option — same single structured call, current API.) Model: `claude-haiku-4-5` (verified against the model catalog at build time). `labels` rides in the same call (see §3.2) — one structured-output pass does masking + classification. `maskTicket` grew an `AuthInfo` param (same pattern as `tickets.ts`): the exchange needs the caller's bearer as subject token.
- **Key:** the Anthropic API key is **born vaulted** — it never appears in `.env`; the tool obtains it per-request via token exchange against the vault resource (`https://api.anthropic.com`, a module const — universal, not config). This is the deliberate contrast with Linear in the very same tool: *same SDK call, vault returns the static secret, OAuth returns a delegated access token.*
- **Pinned `baseURL` (gotcha, verified live):** `createAnthropic({ apiKey, baseURL: "https://api.anthropic.com/v1" })`. Left unset, the provider falls back to an ambient `ANTHROPIC_BASE_URL` env var — and Claude Code exports one **without `/v1`** to its subprocesses, so a server started from inside a coding agent 404s ("Not Found") on every masking call. Documented in the chapter + troubleshooting.
- **Title (decision 2026-06-11, Kim, from the 4-agent review):** the issue title is **written by the model**, not the masked subject — `ticket.subject` is customer free text and placeholder-masking it yields Swiss-cheese titles; instead the model writes an engineering-facing case summary (PII has no path in by construction), and code prepends the deterministic **`[case]`** prefix (matches the support UI's term). v1's `[support-escalation] <subject>` remains accurate for cp-0–cp-2. The title is NOT added to the tool output contract (visible via `url`/`identifier`).
- **Schema-enforced contracts (review pass):** placeholder regex + labels `.min(1).max(3)` are validated, not just prompted. **Error hygiene:** ai-sdk error objects carry the raw prompt (`APICallError.requestBodyValues`) and raw failed output (`NoObjectGeneratedError.text`/`.cause`); `maskTicket` catches everything and rethrows plain `"PII masking failed: …"` messages so no error object with PII ever leaves the function.
- **Privacy invariant:** raw PII exists only inside the function — including the subject, since the title is synthesized rather than redacted.

---

## 5. Credentials: per-request token exchange for everything

All downstream credentials are obtained **per-request** with `TokenExchangeClient` (`@keycardai/oauth`), subject token = the caller's bearer, **explicit `resource`** on every exchange (STS audience resolution is exact-string and fragile without it):

| Resource | Provider type | What the exchange returns | Scope |
|---|---|---|---|
| Supabase secret API key (`sb_secret_…`) | `keycard-vault` | the static secret | — (audit shows `scopes: []`) |
| Anthropic API key | `keycard-vault` | the static secret | — |
| Linear | OAuth provider (shared workshop app) | a delegated access token | `issues:create` (escalate: both `getLabelIds` + `createIssue` — the lookup exists only in service of creation) / `write` (delete — denied in Ch.7) |

Why `TokenExchangeClient` and not `AuthProvider.exchangeTokens`: the latter has no `scope` parameter, and per-tool least-privilege scopes are the point of Ch.6–7.

**Scope semantics (settled 2026-06-12 after a false bug alarm; layer-precise):** Tools request exactly the scope each call needs, never more; nothing is cached server-side. What the request does, by layer:

- **Credentials Keycard mints itself (zone-provider resources): scope claim = exactly the requested scopes.** Verified: userinfo exchange w/ `scope="openid email"` → JWT `scope: "openid email"`; even an unconfigured `bogus:scope` is stamped if requested (request-shaped issuance; *capping* is policy's job — the documented cap-vs-grant model).
- **Brokered third-party tokens (Linear): the returned token is the provider app's grant, NOT narrowed per request** — same `lin_oauth_…` for `read`/`issues:create`/`write`/`admin`; a `scope=read` token created+trashed ENG-15 (probe, cleaned). **This is Linear's model, not a Keycard defect:** under `actor=user`, a Linear OAuth token's scopes are fixed at consent — the authorization-code token request takes no scope parameter, so there's no per-request subset to mint; the token carries the grant's scopes whatever the exchange asks for. The requested scope is still recorded per exchange (`"scopes": ["issues:create"]`/`["write"]` verified in audit) and is what zone policy evaluates → **the exchange is the enforcement gate for Linear; the Ch.7 cap is load-bearing.** Docs aside "What the scope request does" teaches both jobs (recorded in the audit / evaluated by policy) with the Linear bound stated honestly.
- **Internal nits worth raising w/ the team (not workshop blockers):** exchange response omits the RFC 6749 §5.1 `scope` field when issued ≠ requested; unconfigured scopes accepted without `invalid_scope`. Analysis doc: `~/Documents/Context/keycard-linear-scope-analysis.md`. ⚠️ If the STS ever starts minting per-subset Linear client-credentials tokens to "fix" narrowing, the workshop's per-tool scope alternation (issues:create ↔ write) would trigger Linear's revoke-on-subset-change across the whole shared app — flag before any such change ships pre-workshop.

This gives a complete per-user delegation chain in the audit log: who signed in, which tool ran, which resource was exchanged for, with which scopes, allowed or denied.

**Local dev:** the app's `client_id`/`client_secret` live in `.env`, **created in Ch.1, first used in Ch.4** (revised 2026-06-11: applications have NO credentials by default — console → app → Application Credentials → Add credential → method **Client ID & Secret**, and the secret is shown exactly once, so Ch.1 has attendees paste both into `.env` at creation; the Add-credential dialog also offers **Workload Identity**, which the docs use to foreshadow the WIF ending). They are NOT needed for Ch.2 bearer auth — `requireBearerAuth` verifies via the zone's public JWKS and consumes only `KEYCARD_URL` + `MCP_RESOURCE_URL`; the verified cp-1 runs with no client secret in `.env`. (The secret authenticates the app to the STS for exchanges, not the server to incoming callers.) No Keycard CLI prereq, no `keycard.toml`. **Production story: WIF** — a deployed, finished variant with **zero secrets** is a separate instructor-demo deliverable, shown with an explanation of why local dev still carries one secret pair and production carries none.

---

## 6. Identity & attribution

Two independent identity layers, taught together in the Linear chapter:

- **Keycard delegation:** *on whose behalf* — subject token = the user's bearer; audit reads "agent acted on behalf of {attendee}".
- **Linear attribution:** *how Linear stamps authorship* — the Linear OAuth token acts as the user who authorized it (default `actor=user`, **no** authorization parameter), so Linear attributes the issue to the attendee's **real Linear account** natively. No `createAsUser`, no synthetic name, no userinfo lookup. The app that filed the issue is named in a server-built footer on the issue body: `KEYCARD_CLIENT_ID` (the app's own client id — the actor the audit log records on every credential exchange, and the value in the attendee's `.env`). The opaque agent (`ua:…`) DCR client isn't used: it's not surfaced anywhere an attendee can trace. Human = native author; app = footer; full chain = audit log.

**`actor=user` reversal (2026-06-17, supersedes the earlier `actor=app` + `createAsUser` design):** `actor=app` only ever produced a synthetic display label sourced from the GitHub-derived userinfo email — a *different identity system* from Linear, so it was both cosmetic and wrong-identity. `actor=user` gives correct, native Linear attribution and **deletes `src/identity.ts`, the OpenID Connect UserInfo dependency, and `createAsUser`** → four exchanges per escalation, not five. The Linear provider now carries no `actor` parameter. Leave "Pass Resource Identifier during authorization" off (Linear ignores RFC 8707).

**Verified (cp-4):** `issues:create` alone creates an issue (probe + through the tool). *Pending live re-verification under `actor=user`:* native author = the real Linear member; footer carries `KEYCARD_CLIENT_ID`; four `credentials:issue` per escalation; Ch.7 cap still denies `delete_issue`.

---

## 7. Policy: scope-cap forbid on Linear (Ch.7 — BUILT, verified 2026-06-12)

Cedar gates **credential issuance**, not GraphQL mutations — the lever is the requested scope. The cap is an allowlist (not a `write` blocklist: a blocklist misses `admin`, typos, and future scopes), and it's a **forbid**, as built and live in the zone:

```cedar
@id("limit-linear-scopes")
forbid (principal, action, resource)
when {
  resource has identifier &&
  resource.identifier == "https://api.linear.app"
}
unless {
  context has scopes &&
  ["read", "issues:create"].containsAll(context.scopes)
};
```

(`unless { B }` ≡ `when { !(B) }`; Kim's call 2026-06-12 — the `when`/`unless` split reads as the intent (pin / cap) and drops the negation the docs otherwise have to explain. The negated-`when` form was v2, verified identically.)

- **Why a forbid (verified the hard way):** the first cut was the permit form of this policy (Kim's v1, matching this spec's old sketch), and live `delete_issue` **still succeeded** — Cedar permits can't subtract, and the platform `default-app-delegation` permit (`permit (principal is Keycard::Application, action, resource) when { context.on_behalf == true };`) matches every on-behalf exchange, so a non-matching permit caps nothing. A forbid overrides all permits. The "caps-not-grants" gotcha needs this asterisk: a permit-shaped `containsAll` cap only caps when no broader permit also matches the request; with stock zone defaults in the set, a real cap must be a forbid.
- **Allowlist = `["read", "issues:create"]` only — NO OIDC scopes** (this spec's old sketch was wrong): Linear's OAuth app supports only Linear's own scope vocabulary, OIDC scopes never appear on Linear-pinned exchanges (verified across the audit history: every Linear event carries exactly the tool's hard-coded request), and since the `actor=user` migration there are no OIDC exchanges in the flow at all (the userinfo dependency was removed). **Critical coupling (verified 2026-06-19):** these allowlist scopes MUST equal what the server advertises in `scopesSupported` (Ch.2 `mcpAuthMetadataRouter`). Keycard passes a client's login-requested scopes through the app's **dependency chain** to Linear at consent, so advertising anything outside this allowlist (the old `mcp:tools` did exactly this) makes the Linear dependency fail the cap → **"Denied by policy" on the consent screen, login blocked.** Fix = advertise `["read","issues:create"]`. The pin keeps the cap scoped to Linear (off Supabase/Anthropic); it does **not** spare login on its own (transitive consent walks the pinned Linear dependency regardless — `on_behalf`-gating the forbid was tried 2026-06-19 and failed, because consent carries `on_behalf==true` too). OIDC session scopes do *not* independently reach the Linear check (confirmed: advertising `read`/`issues:create` alone clears the consent). Note `[allow].containsAll([])` is true, so a scope-less Linear exchange passes the cap (it carries `scopes: []`); the tools always declare scopes.
- Pinned to the Linear resource identifier (exact string, same constant `linear.ts` passes) so the cap can't gate other resources — Supabase/Anthropic verified untouched.
- **Console policy model (as shipped, 2026-06):** policies live under Policies → All policies (Create policy; Visual or Cedar editor + schema **Validate**; schema version `2026-03-16`). They execute via **policy sets**: exactly one set is **Active** per zone, activation **replaces** the previous set wholesale, and sets/policies are versioned and immutable once published (edit = new version → new set version → **Publish as Candidate** → **Activate**). Every zone ships with `default-zone-policies` = 3 platform policies (`default-user-grants` `permit (principal is Keycard::User, action, resource);` / `default-app-direct-access` `when { principal.dependencies.contains(resource) }` / `default-app-delegation` `when { context.on_behalf == true }`). A custom set MUST include the platform defaults alongside the cap, or the zone has no permits and everything denies. Live zone: set `workshop-policy-limit-linear-access` v3 Active = 3 defaults + `limit-linear-scopes` v3 (the `when`/`unless` forbid above; v2 was the negated-`when` form, v1 the ineffective permit).
- **Verified live:** `escalate_ticket` works under the cap (5 exchanges, Linear `issues:create` ⊆ allowlist); `delete_issue`'s `write` exchange **denied at issuance** (no Linear call); a direct `scope=admin` exchange probe denied identically (closes the Ch.6 finding that any scope succeeded); denied exchanges appear in the audit log as `credentials:issue` with **Status: Failure**, full `identity_chain` attribution (app + user), requested `"scopes": ["write"]`, `error_code: access_denied`, `error_type: AAAError`, and an error message naming policy set id, set version id, and `Determining policies: <policy-id>::linear-scope-cap` — for this deny, "Determining policies" named the deciding forbid by its Cedar `@id`. Tool-surfaced error text (verbatim shape): `Access denied by policy. Policy set: … . Policy set version: … . Determining policies: …::linear-scope-cap.`
- The Console "Run Test" panel still can't reproduce on-behalf context — not used; live exchange + audit log was the oracle throughout.

**The layered-least-privilege lesson:** Linear's own model bars agents from `admin` (no permanent deletes, ever); the Cedar cap bars anything beyond what the app demonstrably needs; and anything finer than scope grain (e.g. "don't post unmasked PII") must be code — which is exactly why masking is code, not policy.

---

## 8. Workshop arc (locked)

| Ch | Title | What changes | Where |
|---|---|---|---|
| 0 | Clone the insecure v1 | Attendee connects their agent to `http://localhost:8000/mcp`, lists tickets, escalates one — raw PII lands in the shared Linear workspace via the shared key through an unauthenticated endpoint. The oh-no moment. | — (clone + `.env`) |
| 1 | Keycard signup + console | **Front-loaded console chapter (locked 2026-06-11; all console setup lives here, Ch.4–6 are code-only).** Sign up (GitHub social login), console overview (incl. the prepopulated Keycard CLI app, Events API + OIDC userinfo resources, Grants), set up the **GitHub OIDC identity provider** (attendee creates a GitHub OAuth app, configures GitHub OIDC as the zone provider — teach OIDC-vs-OAuth provider distinction; already live in the PoC zone, so the verified Ch.3 flow used it), create the application (provides MCP only, depends on all four created resources **plus the prepopulated OpenID Connect UserInfo resource — five dependencies** (Ch.6 needs userinfo for `createAsUser`), consent `required`, **Application Credential created here** — Client ID & Secret, shown once, pasted into `.env` immediately), and create **all four resources** (MCP `http://localhost:8000/mcp` w/ Zone Provider, "Add Manually"; Supabase + Anthropic as vault, "Add Manually"; Linear — attendee first creates their **own** Linear OAuth app in the shared workshop workspace (callback = their zone Redirect URL), then adds the **Linear API** resource via **"Explore Resources" catalog** with that app's client id/secret — provider auto-provisioned, scopes `read, issues:create, write`, Authorization Parameters `actor`=`app`). | console |
| 2 | Protect `/mcp` | `mcpAuthMetadataRouter` + `requireBearerAuth({ issuers, audiences })` from `@keycardai/mcp` (`scopesSupported: ["read","issues:create"]` = the downstream Linear scopes, advertised but not enforced; they ride the consent chain, so they must match the Ch.7 cap — see §7 coupling). Anonymous curl now 401s. | `src/server.ts` |
| 3 | Agent login | Reconnect the agent, now via OAuth through the zone (GitHub). No console step and no code change: the agent's native MCP OAuth follows the `401` → `WWW-Authenticate` → PRM → issuer → DCR + PKCE → browser chain on its own. Identity appears in the audit log as a two-identity chain (agent client + the human). | agent config |
| 4 | Datastore | **BUILT + verified (cp-2).** `tickets.ts` internals → `supabase-js` with the per-request vault exchange (the vault resource itself was created in Ch.1; the vaulted secret is the **secret API key** `sb_secret_…`, not a connection string and not the deprecated `service_role` JWT). New `src/keycard.ts`; the two ticket-reading tools pass `extra.authInfo` down; `data/tickets.json` deleted, `data/seed.sql` added. | `src/tickets.ts`, `src/keycard.ts`, ticket-reading tools |
| 5 | LLM masking | **BUILT + verified (cp-3).** Anthropic vault resource (registered in Ch.1); `pii.ts` (mask + classify in one structured call, key exchanged per request); escalate masks before posting and grows `{maskedText, detectedEntities}`; `linear.ts` grows label-ID resolution (god-key acquisition untouched). **Still the god key for Linear** — one variable per chapter. | `src/pii.ts`, `src/tools/escalate-ticket.ts`, `src/linear.ts` |
| 6 | Linear OAuth | **BUILT + verified (cp-4).** Attendee's own Linear OAuth app, created in the shared workspace in Ch.1 (resource + provider from Ch.1). `keycard.ts` grows optional `scope`; new `src/identity.ts` (userinfo → `createAsUser` name); `linear.ts` seam → per-request scoped exchange (`issues:create` escalate path / `write` delete), Bearer header, `LINEAR_TEAM_ID` module-scoped; tools thread `auth`. **Shared key deleted from `.env`.** | `src/linear.ts`, `src/identity.ts`, `src/keycard.ts`, tools (auth threading) |
| 7 | Policy | **BUILT + verified (2026-06-12, console-only, NO new checkpoint — cp index stays at cp-4).** Scope-cap forbid (§7) in a custom policy set (3 platform defaults + cap). Escalate still works; delete denied at the exchange with the policy named in the error; both visible in audit (the deny as a Failure event w/ full attribution). | console (Cedar) |
| 8 | Walkthrough | Full run; near-empty `.env` (client creds only); audit log review; WIF deployed demo + "zero secrets in production" story. | — |

(The `docs/` site numbers these 00–08; bodies 00–07 are written, 08 is a stub pending the WIF demo build.)

Standard local port **8000** — every attendee's `http://localhost:8000/mcp` matches their registered resource URI exactly (STS does exact-string matching; full path including `/mcp`).

---

## 9. Console setup needed from Kim

1. **Shared demo Linear workspace:** **full-access** personal API key + team ID (ready now) — for v1 verification and the workshop `.env` handout. Full access is deliberate: attendees never create keys (their only least-privilege path is OAuth in Ch.6), so the v1 key is the unrebuttable "god key" the whole arc dismantles.
2. **Zone/org** to target for the PoC end-state build — DONE (zone `mdk4bka0rus000vnxnf6pnoat9`, org `y69ol78x446jsfwusze2x5zaar`, prod), **with GitHub OIDC already configured as the zone identity provider** (so the verified Ch.3 agent login already exercised the final IdP flow; attendees set up their own in Ch.1).
3. **Supabase — DONE (2026-06-11):** project `keycard-workshop` (`https://tsfavofmgkbyuujubppe.supabase.co`), seeded via `data/seed.sql` (5 rows verified; RLS on, 0 policies). Dedicated secret key `keycard_workshop_vault` (`sb_secret_…`) minted for the vault (legacy `service_role` JWT deliberately unused — deprecated end of 2026; rotate/delete the key after the workshop). Console: resource `Supabase Database` on the Zone Vault Provider, credential `SUPABASE_SECRET_KEY` (stored by Kim), 4th app dependency.
4. **Anthropic:** API key → vault resource.
5. **Linear OAuth app — PER-ATTENDEE (reversed 2026-06-14; was "one shared app for the room"):** each attendee creates their own Linear OAuth app *in the shared workshop Linear workspace* during Ch.1, with their own zone's Redirect URL (`https://<zone-id>.keycard.cloud/oauth/2/redirect`) as the callback. **Why the reversal:** an OAuth app's redirect callback is zone-specific, so one shared app can't serve ~30 attendee zones (you can't pre-register unknown zone callbacks). Same root cause as the GitHub OAuth app, which was already per-attendee. The Linear *workspace* and the v1 god key stay shared; only the OAuth app is now per-attendee. Linear members can create OAuth apps without being workspace-admin (verified — Kim). **App name convention: `<your name> OAuth App`** — distinguishes the ~30 apps in the shared workspace, and it's also the `(via …)` half of the Ch.6 issue byline. Scopes `read`, `issues:create`, `write` (`write` must be *available* so delete can request it and the policy can deny it; **no `admin`** — incompatible with `actor=app`). Authorization Parameters `actor`=`app` set on the Keycard provider when the resource is created in Ch.1. No repo secret to rotate (each attendee's app dies with their scratch zone).
6. **Application:** dependencies = MCP + Supabase + Anthropic + Linear + OpenID Connect UserInfo (prepopulated; 5 total); provides = MCP only; consent `required` (good teaching; confirm at runthrough).
7. **Cedar policy — DONE (2026-06-12):** policy `limit-linear-scopes` v3 (the §7 `when`/`unless` forbid) in policy set `workshop-policy-limit-linear-access` v3, Active in the zone (3 platform defaults + cap). Kim created the set + permit v1 in console; the build session flipped it to the forbid (v2) after the permit form verifiably failed to deny, then to the `unless` idiom (v3, Kim's call), each re-verified live.

Blocked steps pause and ask; nothing is faked.

---

## 10. Verification

**v1 scaffold:** `npm install` + `typecheck` clean → `npm run dev` on :8000 → Streamable HTTP smoke via curl (`initialize`, `tools/list`, `tools/call get_support_tickets`) → live Linear check with the shared key (`escalate_ticket` posts a raw issue; `delete_issue` trashes it) → Kim's coding agent connected to `http://localhost:8000/mcp` does the Ch.0 flow for real.

**Checkpoint 1 (Ch.2 protect) — built + verified 2026-06-10:** `mcpAuthMetadataRouter({ oauthMetadata: { issuer: KEYCARD_URL }, scopesSupported: ["mcp:tools"], resourceName })` + `requireBearerAuth({ issuers: KEYCARD_URL, audiences: MCP_RESOURCE_URL })` on `POST /mcp` (imports from `@keycardai/mcp@^0.5.0` `/server/auth/router` and `/server/auth/middleware/bearerAuth`). New env: `KEYCARD_URL`, `MCP_RESOURCE_URL`. Verified against the live zone (`mdk4bka0rus000vnxnf6pnoat9`, prod): anonymous + malformed-token `POST /mcp` → **401** with `WWW-Authenticate: Bearer resource_metadata="…/.well-known/oauth-protected-resource/mcp"`; valid token → **200** for `initialize`, `tools/list`, and `tools/call get_support_tickets`. Decisions and gotchas carried: (a) **`requiredScopes` deliberately omitted** — `mcp:tools` is *advertised* in the PRM and confirmed to round-trip into the token's `scope` when requested, but enforcing it risks 403s on agents that don't request the advertised scope; issuer+audience binding already closes leak #1, so scope enforcement is deferred to a hardening step (Ch.3+). (b) **The MCP resource MUST use the Zone Provider** (`keycard-sts`), not a third-party OAuth provider — pointing it at Linear caused `credential read` to demand a (nonsensical) Linear consent and blocked token issuance; this is a Ch.1 console-setup trap worth calling out. (c) **PRM dual paths:** `/.well-known/oauth-protected-resource` returns origin-only `resource`; the `…/mcp`-suffixed path (the one the 401 advertises) returns the full `http://localhost:8000/mcp` identifier. (d) **Port stays 8000** (confirmed 2026-06-10); a stray server from an unrelated project on IPv6 `[::]:8000` once intercepted `curl localhost:8000` while our server held IPv4 — the documented "don't pin 127.0.0.1 / IPv6-localhost" hazard, in reverse. (e) Verification token was minted via a throwaway DCR public client (`/oauth/2/registration`) + browser auth-code+PKCE (`keycard-cli-login`), passing `resource=http://localhost:8000/mcp`; the `keycard credential read` CLI path was blocked by a stale resource-consent cache that wouldn't re-prompt after the provider fix.

**Chapter 3 (agent login) — verified 2026-06-11, NO new checkpoint (agent-config + docs only, cp index unchanged at cp-1):** The reconnect is **direct-connect + the agent's native MCP OAuth**, NOT Keycard's "Add to Coding Agent" (that flow is for catalog/gateway servers; this is self-hosted localhost). Verified live against the protected cp-1 server with `mcp-remote` (the Claude Desktop transport): full discovery chain confirmed — `401` `WWW-Authenticate: Bearer resource_metadata="…/.well-known/oauth-protected-resource/mcp"` → PRM (`resource`, `authorization_servers`, `scopes_supported: ["mcp:tools"]`) → AS metadata (`registration_endpoint` for DCR, `code_challenge_methods_supported` incl. `S256`, `token_endpoint_auth_methods_supported` incl. `none`) → DCR self-registers a public client → authorize URL carries `scope=mcp:tools` + `resource=http://localhost:8000/mcp` → token minted with `aud=http://localhost:8000/mcp`, `scope=mcp:tools`, `sub=<user>`. A real `tools/call get_support_tickets` **through the client (not curl) returned 200** with ticket data; `tools/list` returned all three tools. **Claude Code** natively flags the protected server (`/mcp` → "needs authentication" → Authenticate → browser); confirmed via `claude mcp list` showing `! Needs authentication`. **Audit-log payoff** (console → zone → **Audit Log**; the per-event detail, not a REST `/audit-logs` path): the reconnect logs a single **`credentials:issue`** event on the **Workshop MCP Server** resource, Actor = the agent's registered client (e.g. `MCP CLI Proxy`), **Actor Details = `identity_chain` with 2 identities (client + the human user)**, raw data `grant_type: authorization_code`, `scopes: ["mcp:tools"]`. **No per-tool-call events appear yet** — the server verifies the bearer locally (JWKS), so only the OAuth issuance reaches Keycard; per-call attribution begins in Ch.4+ with token exchange. Consent screen shows only on first grant; returning users with an existing grant reconnect silently.

**Checkpoint 2 (Ch.4 datastore) — built + verified 2026-06-11:** New `src/keycard.ts` (module-level `TokenExchangeClient` from `@keycardai/oauth@^0.8.5` with `KEYCARD_URL` + app client credentials; `exchangeForCredential(subjectToken, resource)` returns `accessToken`, never cached); `src/tickets.ts` internals → per-request `supabase-js@^2.108` client built with the exchanged secret key (`createClient(SUPABASE_URL, key, { auth: { persistSession: false, autoRefreshToken: false } })`, `.maybeSingle()` for the single lookup, rows re-validated with `TicketSchema`); `get-tickets.ts` + `escalate-ticket.ts` handlers take `(args, extra)` and thread `extra.authInfo` (guarded) into the now-async reads; `linear.ts` + `delete-issue.ts` untouched. Verified live against the zone: real `tools/call get_support_tickets` with the Ch.3 agent token returned all 5 tickets **from Supabase** (list ordered by `created_at`; single-UUID lookup correct); audit log shows **one `credentials:issue` per tool call** on `Supabase Database`, Actor Details = `identity_chain` 2 identities (**Keycard Workshop App + the user**, vs Ch.3's agent-client + user), raw `grant_type: urn:ietf:params:oauth:grant-type:token-exchange`, `scopes: []`. Decisions and gotchas carried: (a) **secret API key (`sb_secret_…`), NOT the legacy `service_role` JWT** (deprecated end of 2026; dashboard relegates it to a "Legacy keys" tab) and not a connection string (HTTP fits per-request exchange; pooling = caching; 443 beats 5432 on venue Wi-Fi); dedicated key `keycard_workshop_vault` so it can be rotated independently. (b) **"User consent is required." on exchange when a dependency postdates the user's grant** — adding `Supabase Database` to the app after Kim's existing grant made vault exchanges fail until the agent re-ran its OAuth flow (which auto-completed silently against her existing session and refreshed the grant to the full dependency set; no consent screen). Attendees never hit this (front-loaded Ch.1 → first consent already covers all four resources); documented in docs troubleshooting. (c) **Applications have no credentials by default** — Application Credentials → Add credential → `Client ID & Secret` (secret shown exactly once → Ch.1 pastes it into `.env` at creation); the same dialog offers `Workload Identity`, used by the docs to foreshadow the WIF ending. (d) Console **resource catalog** ("Add Resource → Explore Resources") covers Linear (auto-provisions its provider); Supabase/Anthropic/MCP are "Add Manually". (e) Attendee dry-run passed: the Ch.4 AgentPrompt run headlessly against a cp-1 copy produced functionally identical code (naming/comment deltas only), `linear.ts`/`delete-issue.ts` untouched, typecheck clean.

**Checkpoint 3 (Ch.5 LLM masking) — built + verified 2026-06-11:** New `src/pii.ts` (`EntityTypeSchema` + `ISSUE_LABELS` const + `MaskResult` zod schema; `maskTicket(text, auth)` exchanges the caller's bearer for the Anthropic key against `https://api.anthropic.com`, then ONE `generateText` + `Output.object` call on `claude-haiku-4-5` returns masked text + entities + 1–3 labels); `escalate-ticket.ts` masks before posting (body = masked text + plan/severity + ticket UUID; customer contact line deleted; output schema grows `maskedText` + `detectedEntities`; priority table unchanged); `linear.ts` grows `getLabelIds` + optional `labelIds` on `createIssue`. New deps: `ai@^6`, `@ai-sdk/anthropic@^3` (note: ai v6 deprecates `generateObject` → use `generateText` + `Output.object`). **Verified live:** agent escalation of the critical ticket → ENG-10 with fully masked body (PAN/SSN/address/name → `[CREDIT_CARD_1]`/`[SSN_1]`/`[ADDRESS_1]`/`[NAME_1]`, INV number + technical detail intact), label `payments`, priority 1, state Triage, no contact block; `detectedEntities` carried types + placeholders only; audit log showed **two `credentials:issue` events per escalation** (Supabase Database + Anthropic API), each `identity_chain` 2 identities (app + user), token-exchange grant URN, `credential_provider: https://api.anthropic.com`; test issue trashed via `delete_issue` after. **Gotcha caught live:** `@ai-sdk/anthropic` falls back to ambient `ANTHROPIC_BASE_URL` (Claude Code exports it without `/v1`) → bare "Not Found" 404; fixed by pinning `baseURL` explicitly (see §4). Attendee dry-run: 05 AgentPrompt run headlessly against a cp-2 copy before tagging. **Review pass (same day, 4-agent review, cp-3 retagged):** title redesign per §4 (model-written `[case]` title replaces `[support-escalation] <subject>` — closes the unmasked-subject leak the security review found), placeholder regex + label bounds schema-enforced, `maskTicket` error sanitization (ai-sdk errors carry raw prompt/output), linear.ts cleanups (`[String!]!`, id-only selection, required `labelIds`), docs accuracy fixes + "a model is judging your security control" aside. Re-verified live: ENG-11 titled `[case] Payment portal processes duplicate charge on timeout retry`, labels `payments`+`api`, priority 1, masked body, trashed after; re-dry-run against cp-2 passed.

**Checkpoint 4 (Ch.6 Linear OAuth) — built + verified 2026-06-11:** `keycard.ts` `exchangeForCredential` grew optional `scope` (string, passed through to `exchangeToken`); new `src/identity.ts` (`getOperatorName(auth)`: exchange for the prepopulated userinfo resource w/ scope `"openid profile email"`, GET userinfo, `name ?? email`); `linear.ts` seam swapped per function (`getLabelIds` + `createIssue` exchange w/ `issues:create` — createIssue resolves the exchange and `getOperatorName` via `Promise.all` and passes `createAsUser`; `trashIssue` w/ `write`), `Authorization: Bearer` (OAuth, vs bare personal key), `LINEAR_TEAM_ID` module-scoped, `LINEAR_API_URL` module const = resource identifier; `escalate-ticket.ts`/`delete-issue.ts` thread `extra.authInfo` only; `LINEAR_API_KEY` deleted from `.env`/`.env.example`. **Verified live:** ENG-14 escalated through the tool → authored **"yi.mihi@gmail.com (via Keycard Community Workshop)"**, `[case]` title, labels payments+api, priority Urgent, Triage, masked body; trashed via `delete_issue`. Audit: **five `credentials:issue` per escalation** (Supabase, Anthropic, Linear ×2 w/ `scopes:["issues:create"]`, userinfo) + one w/ `scopes:["write"]` for delete, each `identity_chain` 2 identities (app + user). **Gotchas caught live:** (a) Keycard returns the shared app's stored Linear grant un-down-scoped (same token for any requested scope; even fictional `admin` succeeds with no policy) — scope = recorded declaration, Ch.7 cap is the enforcement; (b) userinfo exchange without OIDC scopes → userinfo GET returns 500 `server_error` (must request `"openid profile email"`); (c) userinfo dependency postdating Kim's grant hit "User consent is required." — cleared by forcing mcp-remote re-auth (tokens file moved aside; authorization auto-completed silently against her session; grant refreshed server-side, old cached subject token then worked); (d) Linear accepts OAuth tokens bare OR Bearer, but 400s a personal key sent with Bearer (chapter wording kept honest). Attendee dry-run vs cp-3 before tagging.

**Chapter 7 (policy) — verified 2026-06-12, NO new checkpoint (console-only, cp index unchanged at cp-4):** Zone policy work done entirely in the console (see §7 for the policy model and final Cedar). Sequence: Kim hand-created policy `limit-linear-scopes` v1 (permit form, allowlist `read`/`issues:create`, no OIDC scopes — Linear's OAuth supports only its own scope vocabulary) + policy set `workshop-policy-limit-linear-access` v1 (3 platform defaults + cap) and activated it. Live test against the active permit-form set: escalate OK (ENG-16, all 5 `credentials:issue` events) but **`delete_issue` still succeeded** — the platform `default-app-delegation` permit matches any on-behalf exchange and permits can't subtract. Fix (Kim approved): policy v2 = the **forbid** form; new set version v2 (policy bumped to v2 via the set's per-policy version dropdown) → Publish as Candidate → Activate. Same day, Kim's call: v3 rewrites the forbid as `when` (pin) + `unless` (allowlist) — semantically identical, clearer idiom — set v3 activated and **re-verified** (escalate OK → ENG-18, delete denied with the same error shape naming `linear-scope-cap`, test issue cleaned via the read-exchange path; subject token re-minted via `refresh_token` grant against the DCR public client after the cached one expired). v2-era verification: escalate OK under the cap (ENG-17, masked, 5 events, non-Linear resources untouched); `delete_issue` → **`isError: true`** with verbatim `Access denied by policy. Policy set: 20kvagbdm573vckc3xn4d331ag. Policy set version: gtomcssloxjnix8nngn5vo8kso. Determining policies: 26ppk5lt9cmaslfdbsm1a80q3v::linear-scope-cap.` (version/policy ids differ per set version; the shape and the `@id` naming hold across v2 and v3) (the STS `error_description` propagated through `OAuthError` → MCP tool error — clear with zero code changes, names the Cedar `@id`); direct `scope=admin` exchange probe → same `access_denied` (Ch.6 finding closed); audit shows the denied exchanges as Failure events w/ identity_chain (app + user), requested `scopes:["write"]`/probe scopes, `error_type: AAAError`, policy set + version + determining policy ids. `offline_access`/OIDC scopes confirmed unnecessary in the pinned allowlist (no Linear event ever carries them; sign-in + userinfo flows ran green with the cap live). Cleanup: ENG-16 trashed by the (pre-fix) delete that exposed the permit bug; ENG-17 trashed via an in-cap `scope=read` exchange + direct `issueDelete` curl (the read-scoped token is the full app grant — Linear token-model semantics per §5, the documented reason the exchange is the gate). Docs: `07-policy.mdx` written (replaces stub; the stub's OIDC-allowlist claim corrected — OIDC scopes ride the userinfo exchange, not Linear's, and the resource pin is what makes the tight allowlist safe), troubleshooting +3 entries (delete still succeeds / everything denies / escalation breaks).

**End state:** agent connects through Keycard via its native OAuth; read → tickets from Supabase; escalate → **masked** issue in Linear, authored "{operator} (via app)" (verified at cp-4); delete → **denied by policy** (verified, Ch.7); audit log shows the sign-in, both vault retrievals, the two allowed `issues:create` exchanges, the userinfo exchange, and the denied `write` exchange with policy reason (all verified live 2026-06-12). Each chapter's checkpoint re-run from a clean clone before tagging its branch.
