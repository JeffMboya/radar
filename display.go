package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

const (
	colorReset  = "\033[0m"
	colorBold   = "\033[1m"
	colorDim    = "\033[2m"
	colorCyan   = "\033[36m"
	colorGreen  = "\033[32m"
	colorYellow = "\033[33m"
	colorRed    = "\033[31m"
)

func signalColor(s int) string {
	switch {
	case s >= 8:
		return colorGreen
	case s >= 5:
		return colorYellow
	default:
		return colorRed
	}
}

func signalBar(s int) string {
	filled := s / 2
	if filled > 5 {
		filled = 5
	}
	empty := 5 - filled
	return strings.Repeat("█", filled) + strings.Repeat("░", empty)
}

func printHeader(topic, query string, total int, t time.Time) {
	fmt.Printf("\n%s%sradar%s — AI Research Digest\n", colorBold, colorCyan, colorReset)
	fmt.Printf("%s%s%s\n", colorDim, strings.Repeat("─", 62), colorReset)

	line := topic
	if query != "" {
		line += fmt.Sprintf("  ·  %s\"%s\"%s", colorCyan, query, colorReset+colorDim)
	}
	line += fmt.Sprintf("  ·  %d papers  ·  %s", total, t.Format("2 Jan 2006"))
	fmt.Printf("%s%s%s\n\n", colorDim, line, colorReset)
}

func printPaper(idx int, paper Paper, insight PaperInsight, verbose bool) {
	// Title
	title := paper.Title
	if len(title) > 72 {
		title = title[:69] + "..."
	}
	fmt.Printf("%s%s[%d]%s %s%s%s\n",
		colorBold, colorCyan, idx, colorReset,
		colorBold, title, colorReset,
	)

	// Authors · ID · Date
	authorStr := formatAuthors(paper.Authors)
	fmt.Printf("    %s%s  ·  %s  ·  %s%s\n",
		colorDim, authorStr, paper.ID,
		paper.Published.Format("2 Jan 2006"), colorReset,
	)

	if insight.Error != nil {
		fmt.Printf("    %serror: %v%s\n\n", colorRed, insight.Error, colorReset)
		fmt.Printf("%s%s%s\n\n", colorDim, strings.Repeat("─", 62), colorReset)
		return
	}

	// Core claim
	if insight.Claim != "" {
		fmt.Printf("\n    %s↳%s %s\n", colorDim, colorReset, wrapText(insight.Claim, 70, "      "))
	}

	// Verbose: full abstract
	if verbose && paper.Abstract != "" {
		fmt.Printf("\n%s%s%s\n", colorDim, wrapText(paper.Abstract, 70, "    "), colorReset)
	}

	// Dependency graph (DAGverse-inspired semantic edges)
	if len(insight.Edges) > 0 {
		fmt.Printf("\n    %sDEPS%s\n", colorBold, colorReset)
		limit := 5
		if len(insight.Edges) < limit {
			limit = len(insight.Edges)
		}
		for _, e := range insight.Edges[:limit] {
			fmt.Printf("    %s%s%s → %s%s%s  %s(%s)%s\n",
				colorCyan, e.From, colorReset,
				colorCyan, e.To, colorReset,
				colorDim, e.Rel, colorReset,
			)
		}
	}

	// Build signal
	col := signalColor(insight.Signal)
	fmt.Printf("\n    %sBUILD%s  %s%s  %d/10%s",
		colorBold, colorReset,
		col, signalBar(insight.Signal), insight.Signal, colorReset,
	)
	if insight.Build != "" {
		fmt.Printf("  ·  %s\n", wrapText(insight.Build, 55, "            "))
	} else {
		fmt.Println()
	}

	// Tags
	if len(insight.Tags) > 0 {
		var tags []string
		for _, t := range insight.Tags {
			tags = append(tags, fmt.Sprintf("%s#%s%s", colorDim, t, colorReset))
		}
		fmt.Printf("    %s\n", strings.Join(tags, "  "))
	}

	// URL
	fmt.Printf("    %s%s%s\n", colorDim, paper.URL, colorReset)

	fmt.Printf("\n%s%s%s\n\n", colorDim, strings.Repeat("─", 62), colorReset)
}

func printSummary(total, shown, highSignal int) {
	fmt.Printf("%sshowing%s %d of %d  ·  %s%d high build-signal%s (≥7)\n\n",
		colorBold, colorReset, shown, total,
		colorGreen, highSignal, colorReset,
	)
}

// printBriefLine prints a single-line summary for --brief mode.
func printBriefLine(idx int, paper Paper, insight PaperInsight) {
	col := signalColor(insight.Signal)
	title := truncate(paper.Title, 52)
	build := truncate(insight.Build, 45)
	fmt.Printf("%s%s[%d]%s %s%d%s  %-52s  %s%s%s\n",
		colorBold, colorCyan, idx, colorReset,
		col, insight.Signal, colorReset,
		title,
		colorDim, build, colorReset,
	)
}

// printSynthesis prints the cross-paper synthesis section.
func printSynthesis(papers []Paper, insights []PaperInsight, result SynthesisResult, displayOrder []indexedPaper) {
	if result.Error != nil {
		fmt.Printf("%s  synthesis error: %v%s\n\n", colorRed, result.Error, colorReset)
		return
	}

	fmt.Printf("\n%s%s━━  SYNTHESIS  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━%s\n\n",
		colorBold, colorCyan, colorReset)

	// Trending concepts
	if len(result.TrendingConcepts) > 0 {
		fmt.Printf("%sTRENDING%s  ", colorBold, colorReset)
		var tagged []string
		for _, c := range result.TrendingConcepts {
			tagged = append(tagged, fmt.Sprintf("%s#%s%s", colorCyan, c, colorReset))
		}
		fmt.Printf("%s\n\n", strings.Join(tagged, "  "))
	}

	// Build stack
	if result.BuildStack != nil && len(result.BuildStack.PaperIndices) > 0 {
		fmt.Printf("%sBUILD STACK%s\n", colorBold, colorReset)
		for _, idx := range result.BuildStack.PaperIndices {
			if idx < 1 || idx > len(displayOrder) {
				continue
			}
			item := displayOrder[idx-1]
			fmt.Printf("  %s[%d]%s %s\n", colorDim, idx, colorReset, truncate(item.paper.Title, 60))
		}
		if result.BuildStack.Explanation != "" {
			fmt.Printf("  %s↳ %s%s\n", colorDim, result.BuildStack.Explanation, colorReset)
		}
		if result.BuildStack.CombinedBuild != "" {
			fmt.Printf("  %sBUILD%s  %s\n", colorBold, colorReset, result.BuildStack.CombinedBuild)
		}
		fmt.Println()
	}

	// Best build
	if result.BestBuild != nil {
		idx := result.BestBuild.PaperIndex
		fmt.Printf("%sBEST BUILD%s  ", colorBold, colorReset)
		if idx >= 1 && idx <= len(displayOrder) {
			item := displayOrder[idx-1]
			fmt.Printf("%s[%d]%s %s\n", colorCyan, idx, colorReset, truncate(item.paper.Title, 55))
		}
		fmt.Printf("  %s→ %s%s  %s(%s)%s\n",
			colorGreen, result.BestBuild.ProjectName, colorReset,
			colorDim, result.BestBuild.Why, colorReset,
		)
		fmt.Println()
	}
}

// printBuildBrief prints a full project brief from `radar build`.
func printBuildBrief(paper Paper, insight PaperInsight, brief ProjectBrief) {
	col := signalColor(insight.Signal)
	divider := fmt.Sprintf("%s%s%s", colorDim, strings.Repeat("─", 62), colorReset)

	fmt.Printf("%s%s%s%s\n", colorBold, colorCyan, brief.Name, colorReset)
	fmt.Printf("%s\n\n", brief.Tagline)
	fmt.Printf("%s%s  ·  signal %s%d/10%s%s%s\n",
		colorDim, truncate(paper.Title, 50),
		col, insight.Signal, colorReset,
		colorDim, colorReset,
	)
	fmt.Println(divider)

	fmt.Printf("\n%sPROBLEM%s\n%s\n\n",
		colorBold, colorReset,
		wrapText(brief.Problem, 70, "  "),
	)

	fmt.Printf("%sAPPROACH%s\n%s\n\n",
		colorBold, colorReset,
		wrapText(brief.Approach, 70, "  "),
	)

	if len(brief.Stack) > 0 {
		fmt.Printf("%sSTACK%s  %s\n\n",
			colorBold, colorReset, strings.Join(brief.Stack, "  ·  "))
	}

	if len(brief.Features) > 0 {
		fmt.Printf("%sFEATURES%s\n", colorBold, colorReset)
		mvpEnd := 3
		if len(brief.Features) < 3 {
			mvpEnd = len(brief.Features)
		}
		for i, f := range brief.Features {
			if i < mvpEnd {
				fmt.Printf("  %s●%s %s\n", colorGreen, colorReset, f)
			} else {
				fmt.Printf("  %s○%s %s%s%s\n", colorDim, colorReset, colorDim, f, colorReset)
			}
		}
		fmt.Println()
	}

	if len(brief.MVPTasks) > 0 {
		fmt.Printf("%sMVP TASKS%s\n", colorBold, colorReset)
		for i, t := range brief.MVPTasks {
			fmt.Printf("  %s%d.%s %s\n", colorDim, i+1, colorReset, t)
		}
		fmt.Println()
	}

	if brief.Effort != "" {
		fmt.Printf("%sEFFORT%s  %s\n\n", colorBold, colorReset, brief.Effort)
	}

	fmt.Printf("%s%s%s\n\n", colorDim, paper.URL, colorReset)
	fmt.Println(divider)
}

// exportMarkdown writes the digest and synthesis to a markdown file.
func exportMarkdown(papers []Paper, insights []PaperInsight, result *SynthesisResult, displayOrder []indexedPaper, path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	fmt.Fprintf(f, "# radar — AI Research Digest\n\n")
	fmt.Fprintf(f, "_Generated %s_\n\n", time.Now().Format("2 Jan 2006"))
	fmt.Fprintf(f, "---\n\n")

	for i, item := range displayOrder {
		p := item.paper
		ins := item.insight
		fmt.Fprintf(f, "## [%d] %s\n\n", i+1, p.Title)
		fmt.Fprintf(f, "**%s**  ·  `%s`  ·  %s\n\n",
			formatAuthors(p.Authors), p.ID, p.Published.Format("2 Jan 2006"))
		if ins.Error == nil {
			fmt.Fprintf(f, "> %s\n\n", ins.Claim)
			if len(ins.Edges) > 0 {
				fmt.Fprintf(f, "**Dependencies**\n\n")
				for _, e := range ins.Edges {
					fmt.Fprintf(f, "- `%s` → `%s` (%s)\n", e.From, e.To, e.Rel)
				}
				fmt.Fprintln(f)
			}
			fmt.Fprintf(f, "**Build signal:** %d/10 — %s\n\n", ins.Signal, ins.Build)
			if len(ins.Tags) > 0 {
				var tags []string
				for _, t := range ins.Tags {
					tags = append(tags, "`"+t+"`")
				}
				fmt.Fprintf(f, "Tags: %s\n\n", strings.Join(tags, " "))
			}
		} else {
			fmt.Fprintf(f, "_Analysis error: %v_\n\n", ins.Error)
		}
		fmt.Fprintf(f, "%s\n\n", p.URL)
		fmt.Fprintf(f, "---\n\n")
	}

	if result != nil && result.Error == nil {
		fmt.Fprintf(f, "## Synthesis\n\n")
		if len(result.TrendingConcepts) > 0 {
			fmt.Fprintf(f, "**Trending:** %s\n\n", strings.Join(result.TrendingConcepts, ", "))
		}
		if result.BuildStack != nil {
			fmt.Fprintf(f, "**Build stack:** papers %v\n\n", result.BuildStack.PaperIndices)
			fmt.Fprintf(f, "> %s\n\n", result.BuildStack.Explanation)
			fmt.Fprintf(f, "Combined build: %s\n\n", result.BuildStack.CombinedBuild)
		}
		if result.BestBuild != nil {
			fmt.Fprintf(f, "**Best build:** [%d] → `%s`\n\n%s\n\n",
				result.BestBuild.PaperIndex, result.BestBuild.ProjectName, result.BestBuild.Why)
		}
	}

	return nil
}

func formatAuthors(authors []string) string {
	switch len(authors) {
	case 0:
		return "unknown"
	case 1:
		return authors[0]
	case 2:
		return authors[0] + ", " + authors[1]
	default:
		return authors[0] + " et al."
	}
}

// wrapText wraps text at word boundaries. After the first line, each new line
// gets the indent prefix.
func wrapText(text string, width int, indent string) string {
	words := strings.Fields(text)
	if len(words) == 0 {
		return ""
	}

	var lines []string
	line := words[0]
	for _, w := range words[1:] {
		if len(line)+1+len(w) > width {
			lines = append(lines, line)
			line = indent + w
		} else {
			line += " " + w
		}
	}
	lines = append(lines, line)
	return strings.Join(lines, "\n")
}
