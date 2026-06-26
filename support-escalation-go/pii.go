package main

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
)

// entityTypes are the PII categories the masker recognizes. Payment card numbers
// are CREDIT_CARD; every secret (password, API key, token, signing secret) is
// CREDENTIAL — there are no separate types for those.
var entityTypes = []string{"NAME", "EMAIL", "PHONE", "SSN", "ADDRESS", "CREDIT_CARD", "CREDENTIAL"}

// issueLabels is the workspace's Linear label set. The model classifies each
// escalation with 1–3 of these; it cannot invent a label outside the set.
var issueLabels = []string{"payments", "webhooks", "data-export", "auth", "frontend", "api", "infrastructure", "notifications"}

var placeholderPattern = regexp.MustCompile(`^\[[A-Z_]+(_\d+)?\]$`)

// DetectedEntity reports one masked value as a type and placeholder only — never
// the raw value.
type DetectedEntity struct {
	Type        string `json:"type"`
	Placeholder string `json:"placeholder"`
}

// MaskResult is the structured rewrite the LLM returns for one ticket.
type MaskResult struct {
	Title            string           `json:"title"`
	MaskedText       string           `json:"maskedText"`
	DetectedEntities []DetectedEntity `json:"detectedEntities"`
	Labels           []string         `json:"labels"`
}

const maskSystemPrompt = `You receive a customer support ticket's subject and body. Do three things and return them through the report_masked_ticket tool:

1. Write a concise, engineering-facing title that describes the malfunction, never the customer. It must carry no names, contact details, or anything else identifying the customer.
2. Rewrite the body, replacing every piece of PII with a bracketed placeholder numbered per type, like [EMAIL_1], [EMAIL_2], [CREDIT_CARD_1]. PII includes names, emails, phone numbers, SSNs, postal addresses, payment card numbers, and credentials of any kind (passwords, API keys, tokens, signing secrets). Mask PII wherever it appears, including inside pasted artifacts like forms, configs, CSV rows, and request logs. Keep all technical detail intact.
3. Report each masked value in detectedEntities as a type and placeholder only — never repeat an original value anywhere in your output. The type is exactly one of: NAME, EMAIL, PHONE, SSN, ADDRESS, CREDIT_CARD, CREDENTIAL. Payment card numbers are CREDIT_CARD; every secret is CREDENTIAL.
4. Classify the issue with 1 to 3 labels drawn exactly from the workspace label set. "api" means inbound requests the customer makes to us; "webhooks" means outbound machine-to-machine events we send; "notifications" means outbound human-facing messages.`

// maskTicket runs one ticket through the LLM masker. The Anthropic API key is
// brokered per request from the vault using the caller's bearer token and is
// never cached. Raw PII exists only inside this function.
func maskTicket(ctx context.Context, subject, body, subjectToken string) (*MaskResult, error) {
	anthropicURL, err := requireEnv("ANTHROPIC_API_URL")
	if err != nil {
		return nil, err
	}
	apiKey, err := exchangeForCredential(ctx, subjectToken, anthropicURL, "")
	if err != nil {
		return nil, err
	}

	client := anthropic.NewClient(
		option.WithAPIKey(apiKey),
		// Pin the base URL to the resource identifier so we don't inherit an
		// ambient ANTHROPIC_BASE_URL from the shell the server was launched in.
		option.WithBaseURL(anthropicURL),
	)

	tool := anthropic.ToolParam{
		Name:        "report_masked_ticket",
		Description: anthropic.String("Report the engineering-facing title, the masked body, the detected PII entities, and 1–3 labels."),
		InputSchema: anthropic.ToolInputSchemaParam{
			Properties: map[string]any{
				"title":      map[string]any{"type": "string", "description": "Engineering-facing title; no customer-identifying information."},
				"maskedText": map[string]any{"type": "string", "description": "The body with every PII value replaced by a bracketed placeholder."},
				"detectedEntities": map[string]any{
					"type": "array",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"type":        map[string]any{"type": "string", "enum": entityTypes},
							"placeholder": map[string]any{"type": "string"},
						},
						"required": []string{"type", "placeholder"},
					},
				},
				"labels": map[string]any{
					"type":     "array",
					"items":    map[string]any{"type": "string", "enum": issueLabels},
					"minItems": 1,
					"maxItems": 3,
				},
			},
			Required: []string{"title", "maskedText", "detectedEntities", "labels"},
		},
	}

	resp, err := client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     anthropic.ModelClaudeHaiku4_5_20251001,
		MaxTokens: 2048,
		System:    []anthropic.TextBlockParam{{Text: maskSystemPrompt}},
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(fmt.Sprintf("Subject: %s\n\n%s", subject, body))),
		},
		Tools: []anthropic.ToolUnionParam{{OfTool: &tool}},
		ToolChoice: anthropic.ToolChoiceUnionParam{
			OfTool: &anthropic.ToolChoiceToolParam{Name: "report_masked_ticket"},
		},
	})
	if err != nil {
		// Never surface the model request/response verbatim — it can carry PII.
		return nil, fmt.Errorf("PII masking failed: model request error")
	}

	for _, block := range resp.Content {
		tu, ok := block.AsAny().(anthropic.ToolUseBlock)
		if !ok {
			continue
		}
		var result MaskResult
		if err := json.Unmarshal([]byte(tu.JSON.Input.Raw()), &result); err != nil {
			return nil, fmt.Errorf("PII masking failed: the model's answer was incomplete or didn't match the schema, retry the escalation")
		}
		if err := validateMaskResult(&result); err != nil {
			return nil, err
		}
		return &result, nil
	}
	return nil, fmt.Errorf("PII masking failed: the model's answer was incomplete or didn't match the schema, retry the escalation")
}

// validateMaskResult enforces the schema contracts in code, not just in the
// prompt: placeholders match the bracket format (so a raw value can't pass), and
// labels are 1–3 drawn from the known set.
func validateMaskResult(r *MaskResult) error {
	bad := fmt.Errorf("PII masking failed: the model's answer was incomplete or didn't match the schema, retry the escalation")
	if len(r.Labels) < 1 || len(r.Labels) > 3 {
		return bad
	}
	for _, label := range r.Labels {
		if !slices.Contains(issueLabels, label) {
			return bad
		}
	}
	for _, entity := range r.DetectedEntities {
		if !slices.Contains(entityTypes, entity.Type) || !placeholderPattern.MatchString(entity.Placeholder) {
			return bad
		}
	}
	return nil
}
