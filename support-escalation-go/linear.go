package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

// A minimal Linear client: two GraphQL mutations over plain net/http.
//
// Credential acquisition is deliberately isolated at the top of each function.
// Right now it's a shared, over-permissioned personal API key pulled from the
// environment. Later in the workshop we swap *only* that part for a per-user,
// least-privilege token from Keycard; the GraphQL calls below don't change.

const linearGraphQLURL = "https://api.linear.app/graphql"

// requireEnv reads a required env var, failing with a useful message instead of
// a cryptic 401 later.
func requireEnv(name string) (string, error) {
	value := os.Getenv(name)
	if value == "" {
		return "", fmt.Errorf("Missing %s — copy .env.example to .env and fill in the workshop values.", name)
	}
	return value, nil
}

// linearRequest POSTs a GraphQL operation to Linear and returns the `data` payload.
func linearRequest(apiKey, query string, variables map[string]any) (json.RawMessage, error) {
	payload, err := json.Marshal(map[string]any{"query": query, "variables": variables})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest(http.MethodPost, linearGraphQLURL, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	// Personal API keys are sent bare (no "Bearer" prefix).
	req.Header.Set("Authorization", apiKey)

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
		return nil, fmt.Errorf("Linear API returned %d: %s", resp.StatusCode, body)
	}

	var result struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if len(result.Errors) > 0 {
		msgs := make([]string, len(result.Errors))
		for i, e := range result.Errors {
			msgs[i] = e.Message
		}
		return nil, fmt.Errorf("Linear GraphQL error: %s", strings.Join(msgs, "; "))
	}
	if len(result.Data) == 0 {
		return nil, fmt.Errorf("Linear returned no data")
	}
	return result.Data, nil
}

// CreatedIssue is the subset of a Linear issue the tools surface back to the agent.
type CreatedIssue struct {
	ID         string `json:"id"`
	Identifier string `json:"identifier"`
	URL        string `json:"url"`
}

// getLabelIds resolves Linear label names to their IDs. Linear's issueCreate
// matches labels by ID, not name, so names resolve at the last moment before the
// create call.
func getLabelIds(names []string) ([]string, error) {
	apiKey, err := requireEnv("LINEAR_API_KEY")
	if err != nil {
		return nil, err
	}

	data, err := linearRequest(apiKey,
		`query LabelIds($names: [String!]!) {
      issueLabels(filter: { name: { in: $names } }) {
        nodes { id }
      }
    }`,
		map[string]any{"names": names},
	)
	if err != nil {
		return nil, err
	}

	var out struct {
		IssueLabels struct {
			Nodes []struct {
				ID string `json:"id"`
			} `json:"nodes"`
		} `json:"issueLabels"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	ids := make([]string, len(out.IssueLabels.Nodes))
	for i, node := range out.IssueLabels.Nodes {
		ids[i] = node.ID
	}
	return ids, nil
}

// createIssue creates a Linear issue in the workshop team. `priority` is a Linear
// priority int (0 none, 1 urgent … 4 low).
func createIssue(title, description string, priority int, labelIds []string) (*CreatedIssue, error) {
	apiKey, err := requireEnv("LINEAR_API_KEY")
	if err != nil {
		return nil, err
	}
	teamID, err := requireEnv("LINEAR_TEAM_ID")
	if err != nil {
		return nil, err
	}

	data, err := linearRequest(apiKey,
		`mutation CreateIssue($input: IssueCreateInput!) {
      issueCreate(input: $input) {
        success
        issue { id identifier url }
      }
    }`,
		map[string]any{"input": map[string]any{
			"teamId":      teamID,
			"title":       title,
			"description": description,
			"priority":    priority,
			"labelIds":    labelIds,
		}},
	)
	if err != nil {
		return nil, err
	}

	var out struct {
		IssueCreate struct {
			Success bool          `json:"success"`
			Issue   *CreatedIssue `json:"issue"`
		} `json:"issueCreate"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	if !out.IssueCreate.Success || out.IssueCreate.Issue == nil {
		return nil, fmt.Errorf("Linear did not create the issue")
	}
	return out.IssueCreate.Issue, nil
}

// trashIssue moves a Linear issue to the trash.
func trashIssue(issueID string) error {
	apiKey, err := requireEnv("LINEAR_API_KEY")
	if err != nil {
		return err
	}

	data, err := linearRequest(apiKey,
		`mutation TrashIssue($id: String!) {
      issueDelete(id: $id) {
        success
      }
    }`,
		map[string]any{"id": issueID},
	)
	if err != nil {
		return err
	}

	var out struct {
		IssueDelete struct {
			Success bool `json:"success"`
		} `json:"issueDelete"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return err
	}
	if !out.IssueDelete.Success {
		return fmt.Errorf("Linear did not trash issue %s", issueID)
	}
	return nil
}
