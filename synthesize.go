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

const synthesisModel = "claude-sonnet-4-6"

// SynthesisResult holds cross-paper patterns extracted by the synthesis pass.
type SynthesisResult struct {
	TrendingConcepts []string    `json:"trending_concepts"`
	BuildStack       *BuildStack `json:"build_stack"`
	BestBuild        *BestBuild  `json:"best_build"`
	Error            error       `json:"-"`
}

// BuildStack describes a set of papers that form a layered dependency chain.
type BuildStack struct {
	PaperIndices  []int  `json:"paper_indices"` // 1-indexed positions
	Explanation   string `json:"explanation"`
	CombinedBuild string `json:"combined_build"`
}

// BestBuild is the single most actionable build opportunity from today's batch.
type BestBuild struct {
	PaperIndex  int    `json:"paper_index"` // 1-indexed
	ProjectName string `json:"project_name"`
	Why         string `json:"why"`
}

// synthesizePapers runs a single Sonnet call across all analyzed papers to
// find cross-paper patterns, trending concepts, and the best build opportunity.
func synthesizePapers(papers []Paper, insights []PaperInsight) SynthesisResult {
	apiKey := os.Getenv("ANTHROPIC_API_KEY")
	if apiKey == "" {
		return SynthesisResult{Error: fmt.Errorf("ANTHROPIC_API_KEY not set")}
	}

	// Cap at 50 papers to stay within a reasonable prompt size.
	limit := len(papers)
	if limit > 50 {
		limit = 50
	}

	var sb strings.Builder
	for i := 0; i < limit; i++ {
		p := papers[i]
		ins := insights[i]
		if ins.Error != nil {
			continue
		}

		var deps []string
		for _, e := range ins.Edges {
			deps = append(deps, fmt.Sprintf("%s→%s(%s)", e.From, e.To, e.Rel))
		}
		depsStr := strings.Join(deps, ", ")
		if depsStr == "" {
			depsStr = "—"
		}

		sb.WriteString(fmt.Sprintf("[%d] %s\n    Signal %d  ·  %s\n    Build: %s\n    Deps: %s\n    Tags: %s\n\n",
			i+1,
			p.Title,
			ins.Signal,
			ins.Claim,
			ins.Build,
			depsStr,
			strings.Join(ins.Tags, ", "),
		))
	}

	prompt := fmt.Sprintf(`You have analyzed these AI research papers from today's arXiv:

%s

Find cross-paper patterns and the single most compelling build opportunity.

Respond with ONLY valid JSON:
{
  "trending_concepts": [
    "<concept in snake_case that appears across 3+ papers>",
    ...
  ],
  "build_stack": {
    "paper_indices": [<1-indexed paper numbers — 2-4 papers that layer together>],
    "explanation": "<how these papers form a chain: paper X's output enables paper Y>",
    "combined_build": "<concrete tool that synthesizes insights from all stack papers>"
  },
  "best_build": {
    "paper_index": <1-indexed paper number>,
    "project_name": "<lowercase-hyphenated tool name>",
    "why": "<one sentence: why this is the best opportunity right now>"
  }
}

Rules:
- trending_concepts: 3-5 snake_case concepts that recur across multiple papers
- build_stack: papers that genuinely build on each other — not just topically similar
- best_build: the single paper with the highest combined signal and novelty
- be specific and concrete throughout`, sb.String())

	body := map[string]any{
		"model":      synthesisModel,
		"max_tokens": 600,
		"messages": []map[string]any{
			{"role": "user", "content": prompt},
		},
	}

	bodyJSON, _ := json.Marshal(body)
	req, err := http.NewRequest("POST", anthropicAPI, bytes.NewReader(bodyJSON))
	if err != nil {
		return SynthesisResult{Error: err}
	}
	req.Header.Set("x-api-key", apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("content-type", "application/json")

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return SynthesisResult{Error: fmt.Errorf("API: %w", err)}
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return SynthesisResult{Error: fmt.Errorf("API %d: %s", resp.StatusCode, respBody)}
	}

	var apiResp struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(respBody, &apiResp); err != nil || len(apiResp.Content) == 0 {
		return SynthesisResult{Error: fmt.Errorf("bad API response")}
	}

	text := strings.TrimSpace(apiResp.Content[0].Text)
	text = strings.TrimPrefix(text, "```json")
	text = strings.TrimPrefix(text, "```")
	text = strings.TrimSuffix(text, "```")
	text = strings.TrimSpace(text)

	var s SynthesisResult
	if err := json.Unmarshal([]byte(text), &s); err != nil {
		return SynthesisResult{Error: fmt.Errorf("parse: %w", err)}
	}
	return s
}
