package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	anthropicAPI = "https://api.anthropic.com/v1/messages"
	radarModel   = "claude-haiku-4-5-20251001"
)

// Edge represents a directed relationship between two concepts.
type Edge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Rel  string `json:"rel"`
}

// PaperInsight is the structured AI-extracted insight for a paper.
type PaperInsight struct {
	Claim  string   `json:"claim"`
	Nodes  []string `json:"nodes"`
	Edges  []Edge   `json:"edges"`
	Build  string   `json:"build"`
	Signal int      `json:"signal"`
	Tags   []string `json:"tags"`
	Error  error    `json:"-"`
}

func analyzePaper(paper Paper) PaperInsight {
	apiKey := os.Getenv("ANTHROPIC_API_KEY")
	if apiKey == "" {
		return PaperInsight{Error: fmt.Errorf("ANTHROPIC_API_KEY not set")}
	}

	abstract := paper.Abstract
	if len(abstract) > 1000 {
		abstract = abstract[:1000] + "..."
	}

	prompt := fmt.Sprintf(`Analyze this AI research paper and extract structured insights for a developer who wants to build things.

Title: %s
Abstract: %s

Respond with ONLY valid JSON — no other text:
{
  "claim": "<one sentence: the core finding, contribution, or result>",
  "nodes": ["<concept_a>", "<concept_b>", "<concept_c>"],
  "edges": [
    {"from": "<concept>", "to": "<concept>", "rel": "<single-word verb: drives, predicts, reduces, enables, requires, improves>"},
    ...
  ],
  "build": "<concrete tool a developer could build this week using Claude API — name it and say what it does in one sentence>",
  "signal": <integer 1-10 — how buildable and actionable is this TODAY>,
  "tags": ["<tag1>", "<tag2>", "<tag3>"]
}

Rules:
- nodes: 3-5 key concepts, snake_case, max 3 words each
- edges: 2-5 directional relationships between nodes, rel is one verb
- build: be specific — e.g. "confidence-scorer CLI — wraps LLM calls with N model variants, flags disagreements"
- signal: 9-10=ship this week; 7-8=build in 1-2 weeks; 5-6=needs research; 1-4=theoretical only
- tags: 2-4 lowercase single-word tags`, paper.Title, abstract)

	body := map[string]any{
		"model":      radarModel,
		"max_tokens": 500,
		"messages": []map[string]any{
			{"role": "user", "content": prompt},
		},
	}

	bodyJSON, _ := json.Marshal(body)
	req, err := http.NewRequest("POST", anthropicAPI, bytes.NewReader(bodyJSON))
	if err != nil {
		return PaperInsight{Error: err}
	}
	req.Header.Set("x-api-key", apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("content-type", "application/json")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return PaperInsight{Error: fmt.Errorf("API request: %w", err)}
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return PaperInsight{Error: fmt.Errorf("API %d: %s", resp.StatusCode, respBody)}
	}

	var apiResp struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(respBody, &apiResp); err != nil || len(apiResp.Content) == 0 {
		return PaperInsight{Error: fmt.Errorf("bad API response")}
	}

	text := strings.TrimSpace(apiResp.Content[0].Text)
	text = strings.TrimPrefix(text, "```json")
	text = strings.TrimPrefix(text, "```")
	text = strings.TrimSuffix(text, "```")
	text = strings.TrimSpace(text)

	var insight PaperInsight
	if err := json.Unmarshal([]byte(text), &insight); err != nil {
		return PaperInsight{Error: fmt.Errorf("parse: %w — raw: %.200s", err, text)}
	}

	// Clamp signal
	if insight.Signal < 1 {
		insight.Signal = 1
	}
	if insight.Signal > 10 {
		insight.Signal = 10
	}

	return insight
}
