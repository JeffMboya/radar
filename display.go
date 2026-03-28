package main

import (
	"fmt"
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
		colorBold, colorCyan, idx+1, colorReset,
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
