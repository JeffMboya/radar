package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const buildModel = "claude-sonnet-4-6"

// ProjectBrief is a detailed actionable build spec for a single paper.
type ProjectBrief struct {
	Name     string   `json:"name"`
	Tagline  string   `json:"tagline"`
	Problem  string   `json:"problem"`
	Approach string   `json:"approach"`
	Stack    []string `json:"stack"`
	Features []string `json:"features"`
	MVPTasks []string `json:"mvp_tasks"`
	Effort   string   `json:"effort"`
	Error    error    `json:"-"`
}

// LastRunPaper is a lightweight reference to a paper from the last digest run.
type LastRunPaper struct {
	Index  int    `json:"index"` // 1-indexed display position
	ID     string `json:"id"`
	Title  string `json:"title"`
	Signal int    `json:"signal"`
}

// LastRun holds references from the last digest run to support `radar build <N>`.
type LastRun struct {
	RunAt  time.Time      `json:"run_at"`
	Papers []LastRunPaper `json:"papers"`
}

func lastRunPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".radar", "last_run.json")
}

// saveLastRun persists the display-ordered paper list for `radar build <N>`.
func saveLastRun(ordered []indexedPaper) {
	refs := make([]LastRunPaper, len(ordered))
	for i, item := range ordered {
		refs[i] = LastRunPaper{
			Index:  i + 1,
			ID:     item.paper.ID,
			Title:  item.paper.Title,
			Signal: item.insight.Signal,
		}
	}
	run := LastRun{RunAt: time.Now(), Papers: refs}
	data, _ := json.Marshal(run)
	_ = os.WriteFile(lastRunPath(), data, 0644)
}

// loadLastRun reads the saved last-run state.
func loadLastRun() (*LastRun, error) {
	data, err := os.ReadFile(lastRunPath())
	if err != nil {
		return nil, err
	}
	var run LastRun
	if err := json.Unmarshal(data, &run); err != nil {
		return nil, err
	}
	return &run, nil
}

// runBuild is the entry point for `radar build <N|arxiv-id>`.
func runBuild(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: radar build <N>         — paper number from last run")
		fmt.Fprintln(os.Stderr, "       radar build <arxiv-id>  — e.g. radar build 2603.25293")
		os.Exit(1)
	}

	if os.Getenv("ANTHROPIC_API_KEY") == "" {
		fmt.Fprintln(os.Stderr, "error: ANTHROPIC_API_KEY not set")
		os.Exit(1)
	}

	target := args[0]

	var paper Paper
	var insight PaperInsight

	if n, err := strconv.Atoi(target); err == nil {
		// Numeric argument: resolve from last run
		run, err := loadLastRun()
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: no last run found — run `radar` first, then `radar build %d`\n", n)
			os.Exit(1)
		}
		if n < 1 || n > len(run.Papers) {
			fmt.Fprintf(os.Stderr, "error: paper %d not in range — last run had %d papers\n", n, len(run.Papers))
			os.Exit(1)
		}
		ref := run.Papers[n-1]
		fmt.Printf("\n%s%sradar build%s  [%d] %s\n",
			colorBold, colorCyan, colorReset, n, truncate(ref.Title, 55))
		fmt.Printf("fetching paper %s...\n", ref.ID)

		papers, err := fetchPaperByID(ref.ID)
		if err != nil || len(papers) == 0 {
			fmt.Fprintf(os.Stderr, "error fetching paper: %v\n", err)
			os.Exit(1)
		}
		paper = papers[0]
	} else {
		// arXiv ID argument
		fmt.Printf("\n%s%sradar build%s  fetching %s...\n", colorBold, colorCyan, colorReset, target)
		papers, err := fetchPaperByID(target)
		if err != nil || len(papers) == 0 {
			fmt.Fprintf(os.Stderr, "error fetching paper %s: %v\n", target, err)
			os.Exit(1)
		}
		paper = papers[0]
	}

	fmt.Printf("analyzing...")
	insight = analyzePaper(paper)
	fmt.Println()

	if insight.Error != nil {
		fmt.Fprintf(os.Stderr, "error analyzing paper: %v\n", insight.Error)
		os.Exit(1)
	}

	fmt.Printf("generating build brief...\n\n")
	brief := generateBrief(paper, insight)
	if brief.Error != nil {
		fmt.Fprintf(os.Stderr, "error generating brief: %v\n", brief.Error)
		os.Exit(1)
	}

	printBuildBrief(paper, insight, brief)
}

// generateBrief produces a detailed project brief for a single paper using Sonnet.
func generateBrief(paper Paper, insight PaperInsight) ProjectBrief {
	apiKey := os.Getenv("ANTHROPIC_API_KEY")
	if apiKey == "" {
		return ProjectBrief{Error: fmt.Errorf("ANTHROPIC_API_KEY not set")}
	}

	abstract := paper.Abstract
	if len(abstract) > 1500 {
		abstract = abstract[:1500] + "..."
	}

	var deps []string
	for _, e := range insight.Edges {
		deps = append(deps, fmt.Sprintf("%s→%s (%s)", e.From, e.To, e.Rel))
	}
	depsStr := strings.Join(deps, "; ")
	if depsStr == "" {
		depsStr = "—"
	}

	prompt := fmt.Sprintf(`You are a senior engineer at a fast-moving AI startup. Generate a detailed, actionable project brief for a solo developer who wants to ship a tool based on this research paper.

Paper: %s
Abstract: %s
Core finding: %s
Build signal: %d/10
Concept graph: %s
Initial build idea: %s

Respond with ONLY valid JSON:
{
  "name": "<lowercase-hyphenated tool name — specific, memorable, max 3 words>",
  "tagline": "<one line: what it does and why it matters for developers>",
  "problem": "<2-3 sentences: the real pain point this solves>",
  "approach": "<2-3 sentences: how the tool works, what mechanism makes it novel>",
  "stack": ["<Go or Python>", "Claude API", "<1-3 specific libraries or services>"],
  "features": [
    "<MVP feature 1 — one concrete, shippable capability>",
    "<MVP feature 2>",
    "<MVP feature 3>",
    "<stretch feature 1>",
    "<stretch feature 2>"
  ],
  "mvp_tasks": [
    "<task 1 — specific enough to start coding: e.g. 'write HTTP handler for X'>",
    "<task 2>",
    "<task 3>",
    "<task 4>",
    "<task 5>",
    "<task 6>"
  ],
  "effort": "<honest solo-dev estimate: '1 weekend', '3 evenings', '1 week'>"
}

Rules:
- name: lowercase-hyphenated, tool-like (not paper-title-like)
- tagline: punchy, developer-focused, not academic
- problem: start from the developer's pain, not the paper's abstract
- approach: explain the mechanism — not just "uses AI to..."
- features: 3 MVP + 2 stretch, each is one concrete capability
- mvp_tasks: 5-7 tasks at the level of a GitHub issue
- effort: realistic for a solo dev working evenings`,
		paper.Title, abstract, insight.Claim, insight.Signal, depsStr, insight.Build)

	body := map[string]any{
		"model":      buildModel,
		"max_tokens": 1000,
		"messages":   []map[string]any{{"role": "user", "content": prompt}},
	}

	bodyJSON, _ := json.Marshal(body)
	req, err := http.NewRequest("POST", anthropicAPI, bytes.NewReader(bodyJSON))
	if err != nil {
		return ProjectBrief{Error: err}
	}
	req.Header.Set("x-api-key", apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("content-type", "application/json")

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return ProjectBrief{Error: fmt.Errorf("API: %w", err)}
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return ProjectBrief{Error: fmt.Errorf("API %d: %s", resp.StatusCode, respBody)}
	}

	var apiResp struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(respBody, &apiResp); err != nil || len(apiResp.Content) == 0 {
		return ProjectBrief{Error: fmt.Errorf("bad API response")}
	}

	text := strings.TrimSpace(apiResp.Content[0].Text)
	text = strings.TrimPrefix(text, "```json")
	text = strings.TrimPrefix(text, "```")
	text = strings.TrimSuffix(text, "```")
	text = strings.TrimSpace(text)

	var brief ProjectBrief
	if err := json.Unmarshal([]byte(text), &brief); err != nil {
		return ProjectBrief{Error: fmt.Errorf("parse: %w — raw: %.200s", err, text)}
	}
	return brief
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
