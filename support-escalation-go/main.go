package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"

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
	// Stateless Streamable HTTP: every request gets a fresh server, so there are
	// no sessions to track (or leak) between requests.
	handler := mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return buildServer() },
		&mcp.StreamableHTTPOptions{Stateless: true},
	)

	mux := http.NewServeMux()
	mux.Handle("/mcp", handler)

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
