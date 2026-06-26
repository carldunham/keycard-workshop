package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// Ticket is a customer support ticket. Structured fields are tame; the free-text
// Body is where support agents paste everything the customer told them —
// including PII that has no business leaving this system.
type Ticket struct {
	ID           string `json:"id"`
	CreatedAt    string `json:"created_at"`
	CustomerName string `json:"customer_name"`
	Email        string `json:"email"`
	Phone        string `json:"phone"`
	PlanTier     string `json:"plan_tier"`
	Severity     string `json:"severity"`
	Status       string `json:"status"`
	Subject      string `json:"subject"`
	Body         string `json:"body"`
}

// loadTickets reads all support tickets from Supabase, ordered by creation time.
// The database secret is brokered per request through Keycard's vault using the
// caller's bearer token; it is never cached.
func loadTickets(ctx context.Context, subjectToken string) ([]Ticket, error) {
	return querySupabase(ctx, subjectToken, url.Values{
		"select": {"*"},
		"order":  {"created_at.asc"},
	})
}

// getTicket reads a single ticket by UUID, returning nil if it doesn't exist.
func getTicket(ctx context.Context, ticketID, subjectToken string) (*Ticket, error) {
	tickets, err := querySupabase(ctx, subjectToken, url.Values{
		"select": {"*"},
		"id":     {"eq." + ticketID},
	})
	if err != nil {
		return nil, err
	}
	if len(tickets) == 0 {
		return nil, nil
	}
	return &tickets[0], nil
}

// querySupabase exchanges the caller's bearer token for the Supabase secret key
// and runs one PostgREST query against the tickets table with it. A fresh key is
// obtained for every call and discarded when it returns.
func querySupabase(ctx context.Context, subjectToken string, query url.Values) ([]Ticket, error) {
	supabaseURL, err := requireEnv("SUPABASE_URL")
	if err != nil {
		return nil, err
	}
	secretKey, err := exchangeForCredential(ctx, subjectToken, supabaseURL, "")
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		supabaseURL+"/rest/v1/tickets?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("apikey", secretKey)
	req.Header.Set("Authorization", "Bearer "+secretKey)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Supabase returned %d: %s", resp.StatusCode, body)
	}

	var tickets []Ticket
	if err := json.Unmarshal(body, &tickets); err != nil {
		return nil, fmt.Errorf("parsing Supabase response: %w", err)
	}
	return tickets, nil
}
