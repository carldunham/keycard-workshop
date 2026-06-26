package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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

// loadTickets reads all support tickets from the local datastore. The path is
// resolved from the working directory (wherever you run the server), so the same
// path works however it's launched.
func loadTickets() ([]Ticket, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(cwd, "../support-escalation/data/tickets.json"))
	if err != nil {
		return nil, err
	}
	var tickets []Ticket
	if err := json.Unmarshal(raw, &tickets); err != nil {
		return nil, fmt.Errorf("parsing data/tickets.json: %w", err)
	}
	return tickets, nil
}

// getTicket looks up a single ticket by UUID, returning nil if it doesn't exist.
func getTicket(ticketID string) (*Ticket, error) {
	tickets, err := loadTickets()
	if err != nil {
		return nil, err
	}
	for i := range tickets {
		if tickets[i].ID == ticketID {
			return &tickets[i], nil
		}
	}
	return nil, nil
}
