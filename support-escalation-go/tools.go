package main

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// registerTools registers all workshop tools on the server.
func registerTools(server *mcp.Server) {
	registerGetTickets(server)
	registerEscalateTicket(server)
	registerDeleteIssue(server)
}

// jsonResult builds a tool result that carries the same payload twice:
// structuredContent for clients that read the output schema, and pretty-printed
// text for clients that don't.
func jsonResult[T any](out T) (*mcp.CallToolResult, T, error) {
	text, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return nil, out, err
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: string(text)}},
	}, out, nil
}

type getTicketsInput struct {
	TicketID *string `json:"ticketId,omitempty" jsonschema:"Fetch one specific ticket by UUID; omit to list all tickets"`
}

type getTicketsOutput struct {
	Tickets []Ticket `json:"tickets"`
}

func registerGetTickets(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{
		Name:  "get_support_tickets",
		Title: "Get support tickets",
		Description: "List open customer support tickets, or fetch a single ticket by its UUID. " +
			"Use this to review the support queue and decide which tickets need to be escalated to engineering.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in getTicketsInput) (*mcp.CallToolResult, getTicketsOutput, error) {
		token := subjectTokenFromContext(ctx)
		if token == "" {
			return nil, getTicketsOutput{}, fmt.Errorf("missing caller identity — is /mcp bearer-protected?")
		}
		var tickets []Ticket
		if in.TicketID != nil {
			ticket, err := getTicket(ctx, *in.TicketID, token)
			if err != nil {
				return nil, getTicketsOutput{}, err
			}
			if ticket == nil {
				return nil, getTicketsOutput{}, fmt.Errorf("No support ticket found with id %s", *in.TicketID)
			}
			tickets = []Ticket{*ticket}
		} else {
			loaded, err := loadTickets(ctx, token)
			if err != nil {
				return nil, getTicketsOutput{}, err
			}
			tickets = loaded
		}
		return jsonResult(getTicketsOutput{Tickets: tickets})
	})
}

type escalateTicketInput struct {
	TicketID string `json:"ticketId" jsonschema:"UUID of the support ticket to escalate"`
}

type escalateTicketOutput struct {
	TicketID         string           `json:"ticketId"`
	IssueID          string           `json:"issueId"`
	Identifier       string           `json:"identifier"`
	URL              string           `json:"url"`
	MaskedText       string           `json:"maskedText"`
	DetectedEntities []DetectedEntity `json:"detectedEntities"`
}

// Map the customer-reported severity to a Linear priority (0 none, 1 urgent … 4 low).
// This is a deterministic lookup, not an LLM call: the input is already a structured
// enum, so a table is simpler, faster, and can't return an invalid value.
var priorityBySeverity = map[string]int{
	"critical": 1,
	"high":     2,
	"medium":   3,
	"low":      4,
}

// registerEscalateTicket registers the escalate_ticket tool: support → engineering handoff.
//
// Right now this copies the ticket VERBATIM into Linear — body, customer contact
// details, everything. Engineering's issue tracker is outside the support
// compliance boundary, so this is a PII leak. Later in the workshop an LLM masks
// the ticket before it crosses over.
func registerEscalateTicket(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{
		Name:  "escalate_ticket",
		Title: "Escalate ticket to engineering",
		Description: "Escalate a customer support ticket to the engineering team by creating a Linear issue from it. " +
			"Use this when a ticket needs an engineering fix rather than a support workaround. " +
			"The escalation is sanitized server-side: an engineering-facing title, a body with PII replaced by placeholders, and labels, all generated automatically.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in escalateTicketInput) (*mcp.CallToolResult, escalateTicketOutput, error) {
		token := subjectTokenFromContext(ctx)
		if token == "" {
			return nil, escalateTicketOutput{}, fmt.Errorf("missing caller identity — is /mcp bearer-protected?")
		}
		ticket, err := getTicket(ctx, in.TicketID, token)
		if err != nil {
			return nil, escalateTicketOutput{}, err
		}
		if ticket == nil {
			return nil, escalateTicketOutput{}, fmt.Errorf("No support ticket found with id %s", in.TicketID)
		}

		// Rewrite the ticket before it crosses the boundary. Past this line,
		// nothing downstream ever sees the raw ticket.
		masked, err := maskTicket(ctx, ticket.Subject, ticket.Body, token)
		if err != nil {
			return nil, escalateTicketOutput{}, err
		}

		// The "[case]" prefix is deterministic code, like the priority table; the
		// title text is the model's case summary — judgment, like the labels.
		title := fmt.Sprintf("[case] %s", masked.Title)
		// The issue is authored by the real Linear user; the footer names the app
		// that filed it on their behalf (the actor recorded on every exchange).
		description := fmt.Sprintf(
			"%s\n\n---\n\n**Plan:** %s · **Severity:** %s\n\n**Support ticket:** %s\n\n---\n\nSubmitted by Keycard app %s via Support Escalation MCP",
			masked.MaskedText,
			ticket.PlanTier, ticket.Severity,
			ticket.ID,
			appClientID,
		)

		labelIds, err := getLabelIds(ctx, masked.Labels, token)
		if err != nil {
			return nil, escalateTicketOutput{}, err
		}

		issue, err := createIssue(ctx, title, description, priorityBySeverity[ticket.Severity], labelIds, token)
		if err != nil {
			return nil, escalateTicketOutput{}, err
		}

		return jsonResult(escalateTicketOutput{
			TicketID:         ticket.ID,
			IssueID:          issue.ID,
			Identifier:       issue.Identifier,
			URL:              issue.URL,
			MaskedText:       masked.MaskedText,
			DetectedEntities: masked.DetectedEntities,
		})
	})
}

type deleteIssueInput struct {
	IssueID string `json:"issueId" jsonschema:"Linear issue ID, as returned by escalate_ticket"`
}

type deleteIssueOutput struct {
	Success bool   `json:"success"`
	IssueID string `json:"issueId"`
}

// registerDeleteIssue registers the delete_issue tool: remove an escalation that
// engineering doesn't need.
func registerDeleteIssue(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{
		Name:  "delete_issue",
		Title: "Delete Linear issue",
		Description: "Move a Linear issue to the trash. Use this to withdraw an escalation that was " +
			"created by mistake or is no longer needed.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in deleteIssueInput) (*mcp.CallToolResult, deleteIssueOutput, error) {
		token := subjectTokenFromContext(ctx)
		if token == "" {
			return nil, deleteIssueOutput{}, fmt.Errorf("missing caller identity — is /mcp bearer-protected?")
		}
		if err := trashIssue(ctx, in.IssueID, token); err != nil {
			return nil, deleteIssueOutput{}, err
		}
		return jsonResult(deleteIssueOutput{Success: true, IssueID: in.IssueID})
	})
}
