package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type logDocument struct {
	Timestamp    string `json:"@timestamp"`
	Level        string `json:"level"`
	Message      string `json:"message"`
	Log          string `json:"log"`
	App          string `json:"app"`
	Host         string `json:"host"`
	WorkflowID   string `json:"workflowId"`
	RunID        string `json:"runId"`
	TaskQueue    string `json:"taskQueue"`
	WorkflowType string `json:"workflowType"`
	Cause        string `json:"cause"`
}

type searchHit struct {
	ID     string      `json:"_id"`
	Source logDocument `json:"_source"`
	Sort   []any       `json:"sort"`
}

type searchResponse struct {
	Hits struct {
		Hits []searchHit `json:"hits"`
	} `json:"hits"`
}

func searchLogs(ctx context.Context, client *http.Client, cfg config, lower, upper time.Time, searchAfter []any) ([]searchHit, error) {
	query := map[string]any{
		"size": cfg.pageSize,
		"sort": []any{
			map[string]any{"@timestamp": map[string]any{"order": "asc"}},
			map[string]any{"_id": map[string]any{"order": "asc"}},
		},
		"query": map[string]any{
			"bool": map[string]any{
				"filter": []any{
					map[string]any{
						"range": map[string]any{
							"@timestamp": map[string]any{
								"gte": lower.UTC().Format(time.RFC3339Nano),
								"lte": upper.UTC().Format(time.RFC3339Nano),
							},
						},
					},
					map[string]any{
						"terms": map[string]any{"level": cfg.notifyLevels},
					},
				},
			},
		},
	}
	if len(searchAfter) > 0 {
		query["search_after"] = searchAfter
	}

	body, err := json.Marshal(query)
	if err != nil {
		return nil, fmt.Errorf("marshal query: %w", err)
	}

	endpoint := cfg.openSearchURL + "/" + cfg.openSearchIndex + "/_search"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create search request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
		return nil, fmt.Errorf("search: %s: %s", resp.Status, strings.TrimSpace(string(msg)))
	}

	var result searchResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode search response: %w", err)
	}
	return result.Hits.Hits, nil
}
