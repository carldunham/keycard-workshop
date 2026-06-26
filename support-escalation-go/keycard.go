package main

import (
	"context"
	"fmt"
	"net/http"

	keycard "github.com/keycardai/credentials-go/mcp"
	"github.com/keycardai/credentials-go/oauth"
)

// exchangeClient is the server's connection to Keycard for token exchange. It's
// built once with the application's own identity (client id/secret); each tool
// call still performs a fresh per-request exchange.
var exchangeClient *oauth.TokenExchangeClient

// appClientID is the application's Keycard client id — the actor recorded on
// every credential exchange, and the value stamped into the escalation footer so
// an issue authored by a human still names the app that filed it.
var appClientID string

// initTokenExchange builds the module-level token-exchange client from the app's
// Keycard credentials, failing clearly if any are missing.
func initTokenExchange() error {
	zoneURL, err := requireEnv("KEYCARD_URL")
	if err != nil {
		return err
	}
	clientID, err := requireEnv("KEYCARD_CLIENT_ID")
	if err != nil {
		return err
	}
	clientSecret, err := requireEnv("KEYCARD_CLIENT_SECRET")
	if err != nil {
		return err
	}
	appClientID = clientID
	exchangeClient = oauth.NewTokenExchangeClient(zoneURL, oauth.WithClientCredentials(clientID, clientSecret))
	return nil
}

// exchangeForCredential exchanges the caller's bearer token for a credential
// valid for exactly one named resource (OAuth 2.0 Token Exchange, RFC 8693).
//
// Vault resources (Supabase, Anthropic) pass an empty scope: their scope is fixed
// when the secret is stored. OAuth resources (Linear) request exactly what the
// calling tool needs (e.g. "issues:create"); that scope is recorded per exchange
// in the audit log and evaluated by Keycard policy. The returned secret is used
// for a single call and never cached.
func exchangeForCredential(ctx context.Context, subjectToken, resource, scope string) (string, error) {
	req := oauth.TokenExchangeRequest{
		SubjectToken:     subjectToken,
		SubjectTokenType: "urn:ietf:params:oauth:token-type:access_token",
		Resource:         resource,
	}
	if scope != "" {
		req.Scope = scope
	}
	resp, err := exchangeClient.ExchangeToken(ctx, req)
	if err != nil {
		return "", fmt.Errorf("token exchange for %s failed: %w", resource, err)
	}
	return resp.AccessToken, nil
}

// credentials-go's RequireBearerAuth verifies the caller and stores AuthInfo on
// the *request*; the MCP tool handler only sees a context.Context. withSubjectToken
// copies the verified token into the request context (which the MCP SDK propagates
// to handlers) so tools can use it as the token-exchange subject.

type contextKey string

const subjectTokenKey contextKey = "keycard_subject_token"

func withSubjectToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if info := keycard.AuthInfoFromRequest(r); info != nil {
			r = r.WithContext(context.WithValue(r.Context(), subjectTokenKey, info.Token))
		}
		next.ServeHTTP(w, r)
	})
}

func subjectTokenFromContext(ctx context.Context) string {
	token, _ := ctx.Value(subjectTokenKey).(string)
	return token
}
