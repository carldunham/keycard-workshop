/**
 * The server's connection to Keycard: per-request token exchange (RFC 8693).
 *
 * Every downstream credential is obtained fresh, per tool call, with the
 * caller's own bearer token as the subject. The subject token is what makes
 * the exchange *theirs*: Keycard records who asked and for which resource,
 * then answers with a credential for exactly that. Nothing returned here is
 * ever cached; Keycard owns the secret's lifecycle, the server borrows it
 * for one call.
 */
import { TokenExchangeClient } from "@keycardai/oauth";

/** Read a required env var, failing with a useful message instead of a cryptic error later. */
function requireEnv(name: string): string {
  const value = process.env[name];
  if (!value) {
    throw new Error(`Missing ${name} — copy .env.example to .env and fill in the workshop values.`);
  }
  return value;
}

// The application's own credentials (console → your application → Application
// Credentials). These authenticate the *app* to your zone's token endpoint, so
// Keycard knows which registered application is asking before it honors an
// exchange. They identify the server; the subject token identifies the caller.
const exchangeClient = new TokenExchangeClient(requireEnv("KEYCARD_URL"), {
  clientId: requireEnv("KEYCARD_CLIENT_ID"),
  clientSecret: requireEnv("KEYCARD_CLIENT_SECRET"),
});

/**
 * Exchange the caller's bearer token for a credential for one resource.
 *
 * `resource` must exactly match the identifier registered in the zone:
 * Keycard resolves the audience by exact string comparison, so a trailing
 * slash or missing path means `invalid_target`, not a fuzzy match.
 *
 * For a vault resource the returned credential IS the stored secret; for an
 * OAuth resource (coming in a later chapter) it's a scoped access token. The
 * call site can't tell the difference, and that's the point.
 */
export async function exchangeForCredential(subjectToken: string, resource: string): Promise<string> {
  const response = await exchangeClient.exchangeToken({ subjectToken, resource });
  return response.accessToken;
}
