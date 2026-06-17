/**
 * Who is the human behind this request?
 *
 * The caller's bearer token deliberately doesn't say: it carries an opaque
 * subject ID, not a profile. When the operator's identity is genuinely needed
 * (Linear stamps it on escalations as the issue's author), the server asks the
 * zone's userinfo endpoint — OIDC's standard "describe this token's subject"
 * API, which every Keycard zone exposes as a ready-made resource. Getting at it
 * works like every other credential here: exchange the caller's token for one
 * scoped to that resource, then use it. Identity data is brokered and audited
 * the same way secrets are.
 */
import type { AuthInfo } from "@modelcontextprotocol/sdk/server/auth/types.js";
import { z } from "zod";
import { exchangeForCredential } from "./keycard.js";

/** Read a required env var, failing with a useful message instead of a cryptic error later. */
function requireEnv(name: string): string {
  const value = process.env[name];
  if (!value) {
    throw new Error(`Missing ${name} — copy .env.example to .env and fill in the workshop values.`);
  }
  return value;
}

// The zone's userinfo endpoint doubles as the resource identifier registered
// in your zone (the prepopulated "OpenID Connect UserInfo" resource) — exact
// string match, like every exchange.
const USERINFO_URL = `${requireEnv("KEYCARD_URL")}/openid/connect/userinfo`;

const UserInfoSchema = z.object({
  // nullish, not optional: an identity provider may send an explicit null
  // rather than omit the claim, and plain .optional() would reject that.
  email: z.string().nullish(),
});

/**
 * Resolve the calling user's email, acting as the calling user. Keycard's
 * OIDC userinfo returns the email claim; Linear stamps it on the escalation.
 */
export async function getOperatorEmail(auth: AuthInfo): Promise<string> {
  // Userinfo only answers tokens carrying OIDC scopes, so this exchange
  // requests exactly the identity claim we read — no more.
  const accessToken = await exchangeForCredential(auth.token, USERINFO_URL, "openid email");

  const response = await fetch(USERINFO_URL, {
    headers: { Authorization: `Bearer ${accessToken}` },
  });
  if (!response.ok) {
    // Status only — the body is whatever the endpoint (or anything in
    // front of it) returned, and errors thrown here reach the agent.
    throw new Error(`Userinfo request failed with status ${response.status}`);
  }

  const claims = UserInfoSchema.parse(await response.json());
  if (!claims.email) {
    throw new Error("Userinfo returned no email for the calling user");
  }
  return claims.email;
}
