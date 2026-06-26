package main

import (
	"context"
	"fmt"
	"net/http"

	keycard "github.com/keycardai/credentials-go/mcp"
)

// authProvider is the server's connection to Keycard for token exchange. It's
// built once with the application's own identity (client id/secret); each tool
// call still performs a fresh per-request exchange.
var authProvider *keycard.AuthProvider

// initAuthProvider builds the module-level AuthProvider from the app's Keycard
// credentials, failing clearly if any are missing.
func initAuthProvider() error {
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
	authProvider, err = keycard.NewAuthProvider(
		keycard.WithZoneURL(zoneURL),
		keycard.WithApplicationCredential(keycard.NewClientSecret(clientID, clientSecret)),
	)
	return err
}

// exchangeForCredential exchanges the caller's bearer token for a credential
// valid for exactly one named resource (OAuth 2.0 Token Exchange, RFC 8693).
// The returned secret is used for a single call and never cached.
func exchangeForCredential(ctx context.Context, subjectToken, resource string) (string, error) {
	ac := authProvider.ExchangeTokens(ctx, subjectToken, resource)
	if ac.HasErrors() {
		return "", fmt.Errorf("token exchange for %s failed: %v", resource, ac.GetError())
	}
	token, err := ac.Access(resource)
	if err != nil {
		return "", err
	}
	return token.AccessToken, nil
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
