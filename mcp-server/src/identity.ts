/**
 * Who is the human behind this request, by name?
 *
 * The caller's bearer token deliberately doesn't say: it carries an opaque
 * subject ID, not a profile. When a display name is genuinely needed (Linear
 * stamps it on escalations as the issue's author), the server asks the zone's
 * userinfo endpoint — OIDC's standard "describe this token's subject" API,
 * which every Keycard zone exposes as a ready-made resource. Getting at it
 * works like every other credential here: exchange the caller's token for
 * one scoped to that resource, then use it. Identity data is brokered and
 * audited the same way secrets are.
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
  // nullish, not optional: some identity providers send an explicit null
  // for a profile field the user never filled in.
  name: z.string().nullish(),
  email: z.string().nullish(),
});

/**
 * Resolve the calling user's display name (their profile name, falling back
 * to email), as the calling user.
 */
export async function getOperatorName(auth: AuthInfo): Promise<string> {
  // Userinfo only answers tokens carrying OIDC scopes, so this exchange
  // names them — the request is for identity claims, and the scopes say so.
  const accessToken = await exchangeForCredential(auth.token, USERINFO_URL, "openid profile email");

  const response = await fetch(USERINFO_URL, {
    headers: { Authorization: `Bearer ${accessToken}` },
  });
  if (!response.ok) {
    // Status only — the body is whatever the endpoint (or anything in
    // front of it) returned, and errors thrown here reach the agent.
    throw new Error(`Userinfo request failed with status ${response.status}`);
  }

  const claims = UserInfoSchema.parse(await response.json());
  const operator = claims.name ?? claims.email;
  if (!operator) {
    throw new Error("Userinfo returned neither a name nor an email for the calling user");
  }
  return operator;
}
