package main

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

func main() {
	topic := flag.String("topic", "cs.AI", "arXiv category (e.g. cs.AI, cs.LG, cs.CV, cs.CL)")
	n := flag.Int("n", 10, "Number of papers to fetch (max 50)")
	buildOnly := flag.Bool("build", false, "Show only high build-signal papers (score ≥ 7)")
	verbose := flag.Bool("v", false, "Show full paper abstracts")
	noCache := flag.Bool("no-cache", false, "Skip cache, re-analyze all papers")
	flag.Parse()

	query := strings.Join(flag.Args(), " ")

	if os.Getenv("ANTHROPIC_API_KEY") == "" {
		fmt.Fprintln(os.Stderr, `error: ANTHROPIC_API_KEY is not set

radar uses the Claude API to analyze papers. To get started:

  1. Get a free API key at https://console.anthropic.com
  2. Set it in your shell:

       export ANTHROPIC_API_KEY=sk-ant-...

  3. Re-run radar`)
		os.Exit(1)
	}

	// ── Fetch papers ──────────────────────────────────────────────────
	fmt.Printf("\n%s%sradar%s  fetching from arXiv...", colorBold, colorCyan, colorReset)

	papers, err := fetchPapers(*topic, query, *n)
	if err != nil {
		fmt.Fprintf(os.Stderr, "\nerror fetching papers: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf(" %d found\n", len(papers))

	if len(papers) == 0 {
		fmt.Println("No papers found. Try a broader query or different topic.")
		return
	}

	// ── Load cache ────────────────────────────────────────────────────
	cache := loadCache()
	defer cache.save()
	cache.purge()

	// ── Analyze papers ────────────────────────────────────────────────
	fmt.Printf("analyzing")

	insights := make([]PaperInsight, len(papers))

	type result struct {
		idx     int
		insight PaperInsight
	}
	resultCh := make(chan result, len(papers))
	var wg sync.WaitGroup

	for i, p := range papers {
		// Check cache first
		if !*noCache {
			if cached, ok := cache.get(p.ID); ok {
				insights[i] = cached
				fmt.Print(".")
				continue
			}
		}
		// Analyze via API
		wg.Add(1)
		go func(idx int, paper Paper) {
			defer wg.Done()
			insight := analyzePaper(paper)
			cache.set(paper.ID, insight)
			resultCh <- result{idx, insight}
		}(i, p)
	}

	go func() { wg.Wait(); close(resultCh) }()

	for r := range resultCh {
		insights[r.idx] = r.insight
		fmt.Print(".")
	}
	fmt.Println()

	// ── Sort by build signal (highest first) ──────────────────────────
	type indexed struct {
		i       int
		paper   Paper
		insight PaperInsight
	}
	items := make([]indexed, len(papers))
	for i := range papers {
		items[i] = indexed{i, papers[i], insights[i]}
	}
	sort.Slice(items, func(a, b int) bool {
		return items[a].insight.Signal > items[b].insight.Signal
	})

	// ── Display ───────────────────────────────────────────────────────
	printHeader(*topic, query, len(papers), time.Now())

	shown := 0
	highSignal := 0
	for _, item := range items {
		if item.insight.Signal >= 7 {
			highSignal++
		}
		if *buildOnly && item.insight.Signal < 7 {
			continue
		}
		printPaper(shown, item.paper, item.insight, *verbose)
		shown++
	}

	printSummary(len(papers), shown, highSignal)
}
