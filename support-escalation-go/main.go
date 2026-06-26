package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"

	keycard "github.com/keycardai/credentials-go/mcp"
	"github.com/keycardai/credentials-go/oauth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// buildServer builds a fresh MCP server with the workshop tools registered.
func buildServer() *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{
		Name:    "support-escalation",
		Version: "0.1.0",
	}, nil)
	server.AddReceivingMiddleware(logToolCalls)
	registerTools(server)
	return server
}

// logToolCalls logs each tools/call request and how it resolved (ok, tool error,
// or transport error). Arguments here are just ticket/issue IDs — no PII.
func logToolCalls(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		params, ok := req.GetParams().(*mcp.CallToolParamsRaw)
		if !ok {
			return next(ctx, method, req)
		}

		log := slog.With("tool", params.Name, "args", string(params.Arguments))
		log.Info("tool call")
		res, err := next(ctx, method, req)
		switch {
		case err != nil:
			log.Error("tool call failed", "err", err)
		case res.(*mcp.CallToolResult).IsError:
			log.Warn("tool call returned tool error")
		default:
			log.Info("tool call ok")
		}
		return res, err
	}
}

func main() {
	keycardURL := mustEnv("KEYCARD_URL")
	resourceURL := mustEnv("MCP_RESOURCE_URL")

	// Trust only tokens issued by our zone (KEYCARD_URL) and minted for this
	// resource (MCP_RESOURCE_URL as the audience); keys come from the zone's JWKS.
	verifier, err := keycard.NewZoneTokenVerifier(keycardURL, oauth.WithAudiences(resourceURL))
	if err != nil {
		slog.Error("building token verifier", "err", err)
		os.Exit(1)
	}

	// Build the token-exchange client from the app's own Keycard credentials,
	// and read the (non-secret) Linear configuration.
	if err := initTokenExchange(); err != nil {
		slog.Error("initializing Keycard token exchange", "err", err)
		os.Exit(1)
	}
	if err := initLinear(); err != nil {
		slog.Error("reading Linear configuration", "err", err)
		os.Exit(1)
	}

	// Stateless Streamable HTTP: every request gets a fresh server, so there are
	// no sessions to track (or leak) between requests.
	handler := mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return buildServer() },
		&mcp.StreamableHTTPOptions{Stateless: true},
	)

	scopes := []string{"read", "issues:create"}

	mux := http.NewServeMux()
	// OAuth discovery: advertises the zone as issuer and the downstream Linear
	// scopes, and proxies the zone's authorization-server metadata. scopesSupported
	// is advertised, not enforced — agents that don't request them still
	// authenticate (issuer + audience binding is the gate).
	mux.Handle("/.well-known/", keycard.AuthMetadataHandler(
		keycard.WithIssuer(keycardURL),
		keycard.WithScopesSupported(scopes),
		keycard.WithResourceName(resourceName),
	))
	// Override just the protected-resource document so the advertised `resource`
	// is the full MCP URL (MCP_RESOURCE_URL = the bound audience), not the bare
	// origin the library emits. More specific than /.well-known/, so it wins here.
	mux.Handle("/.well-known/oauth-protected-resource", protectedResourceMetadata(resourceURL, keycardURL, scopes))
	// Protect /mcp: anonymous or invalid-token requests get 401 with a
	// WWW-Authenticate challenge pointing at the metadata above. withSubjectToken
	// hands the verified caller's token down to the tools for per-request exchange.
	mux.Handle("/mcp", keycard.RequireBearerAuth(verifier)(withSubjectToken(handler)))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8000"
	}

	slog.Info("support escalation MCP server running", "url", "http://localhost:"+port+"/mcp")
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

// mustEnv reads a required env var or exits with the same "copy .env.example"
// guidance the tools use, so a missing value fails fast at startup.
func mustEnv(name string) string {
	value, err := requireEnv(name)
	if err != nil {
		slog.Error("missing required configuration", "err", err)
		os.Exit(1)
	}
	return value
}
