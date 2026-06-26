package main

import (
	"encoding/json"
	"net/http"
)

const resourceName = "Support Escalation MCP Server"

// protectedResourceMetadata serves RFC 9728 Protected Resource Metadata for the
// MCP endpoint.
//
// credentials-go's RequireBearerAuth advertises the bare-origin well-known path
// in its WWW-Authenticate challenge, and its own metadata handler derives the
// `resource` from that path — yielding the server origin (http://host) rather
// than the full MCP URL (http://host/mcp). Our verifier binds the audience to
// MCP_RESOURCE_URL (…/mcp), so we serve this document ourselves to advertise the
// matching `resource`. Registered as a more-specific route than the library's
// /.well-known/ subtree, so it wins for exactly this path while the library
// still proxies authorization-server metadata.
func protectedResourceMetadata(resourceURL, issuer string, scopes []string) http.Handler {
	body, _ := json.Marshal(map[string]any{
		"resource":              resourceURL,
		"authorization_servers": []string{issuer},
		"scopes_supported":      scopes,
		"resource_name":         resourceName,
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		if r.Method == http.MethodOptions {
			w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, MCP-Protocol-Version")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	})
}
