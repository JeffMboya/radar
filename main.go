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

// indexedPaper pairs a paper+insight with its original fetch index.
// Used to preserve sort order for last-run references and synthesis display.
type indexedPaper struct {
	origIdx int
	paper   Paper
	insight PaperInsight
}

func main() {
	// Subcommand routing — must happen before flag.Parse()
	if len(os.Args) > 1 && os.Args[1] == "build" {
		runBuild(os.Args[2:])
		return
	}

	fs := flag.NewFlagSet("radar", flag.ExitOnError)
	topic := fs.String("topic", "cs.AI", "arXiv category (e.g. cs.AI, cs.LG, cs.CV)")
	topics := fs.String("topics", "", "Comma-separated arXiv categories — fetches from each in parallel (overrides --topic)")
	n := fs.Int("n", 10, "Number of papers to fetch per topic (max 50)")
	buildOnly := fs.Bool("build", false, "Show only high build-signal papers (score ≥ 7)")
	verbose := fs.Bool("v", false, "Show full paper abstracts")
	noCache := fs.Bool("no-cache", false, "Skip cache and re-analyze all papers")
	brief := fs.Bool("brief", false, "One-line summary mode (fast overview)")
	export := fs.String("export", "", "Export digest to a markdown file (e.g. --export digest.md)")
	since := fs.String("since", "", "Filter to papers published after date: '2d', '1w', '2026-03-25'")
	noSynthesis := fs.Bool("no-synthesis", false, "Skip cross-paper synthesis pass")
	_ = fs.Parse(os.Args[1:])

	query := strings.Join(fs.Args(), " ")

	if os.Getenv("ANTHROPIC_API_KEY") == "" {
		fmt.Fprintln(os.Stderr, `error: ANTHROPIC_API_KEY is not set

radar uses the Claude API to analyze papers. To get started:

  1. Get a free API key at https://console.anthropic.com
  2. Set it in your shell:

       export ANTHROPIC_API_KEY=sk-ant-...

  3. Re-run radar`)
		os.Exit(1)
	}

	// ── Resolve topics list ───────────────────────────────────────────
	var topicList []string
	if *topics != "" {
		for _, t := range strings.Split(*topics, ",") {
			t = strings.TrimSpace(t)
			if t != "" {
				topicList = append(topicList, t)
			}
		}
	} else {
		topicList = []string{*topic}
	}

	// ── Parse --since cutoff ──────────────────────────────────────────
	var sinceCutoff time.Time
	if *since != "" {
		t, err := parseSince(*since)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		sinceCutoff = t
	}

	// ── Fetch papers (parallel across topics, dedup by ID) ────────────
	fmt.Printf("\n%s%sradar%s  fetching from arXiv...", colorBold, colorCyan, colorReset)

	type fetchResult struct {
		papers []Paper
		err    error
	}
	fetchCh := make(chan fetchResult, len(topicList))
	for _, t := range topicList {
		go func(tp string) {
			papers, err := fetchPapers(tp, query, *n)
			fetchCh <- fetchResult{papers, err}
		}(t)
	}

	seen := make(map[string]bool)
	var papers []Paper
	for range topicList {
		r := <-fetchCh
		if r.err != nil {
			fmt.Fprintf(os.Stderr, "\nerror fetching papers: %v\n", r.err)
			os.Exit(1)
		}
		for _, p := range r.papers {
			if !seen[p.ID] {
				seen[p.ID] = true
				papers = append(papers, p)
			}
		}
	}

	// Apply --since filter
	if !sinceCutoff.IsZero() {
		filtered := papers[:0]
		for _, p := range papers {
			if !p.Published.IsZero() && p.Published.After(sinceCutoff) {
				filtered = append(filtered, p)
			}
		}
		papers = filtered
	}

	fmt.Printf(" %d found\n", len(papers))

	if len(papers) == 0 {
		fmt.Println("No papers found. Try a broader query, different topic, or wider --since window.")
		return
	}

	// ── Load cache ────────────────────────────────────────────────────
	cache := loadCache()
	defer cache.save()
	cache.purge()

	// ── Analyze papers ────────────────────────────────────────────────
	fmt.Printf("analyzing")

	insights := make([]PaperInsight, len(papers))

	type analyzeResult struct {
		idx     int
		insight PaperInsight
	}
	resultCh := make(chan analyzeResult, len(papers))
	var wg sync.WaitGroup

	for i, p := range papers {
		if !*noCache {
			if cached, ok := cache.get(p.ID); ok {
				insights[i] = cached
				fmt.Print(".")
				continue
			}
		}
		wg.Add(1)
		go func(idx int, paper Paper) {
			defer wg.Done()
			insight := analyzePaper(paper)
			cache.set(paper.ID, insight)
			resultCh <- analyzeResult{idx, insight}
		}(i, p)
	}

	go func() { wg.Wait(); close(resultCh) }()
	for r := range resultCh {
		insights[r.idx] = r.insight
		fmt.Print(".")
	}
	fmt.Println()

	// ── Sort by build signal (highest first) ──────────────────────────
	items := make([]indexedPaper, len(papers))
	for i := range papers {
		items[i] = indexedPaper{i, papers[i], insights[i]}
	}
	sort.Slice(items, func(a, b int) bool {
		return items[a].insight.Signal > items[b].insight.Signal
	})

	// Save last run so `radar build <N>` works
	saveLastRun(items)

	// ── Synthesis ─────────────────────────────────────────────────────
	var synthResult *SynthesisResult
	if !*noSynthesis && len(papers) > 1 {
		fmt.Printf("synthesizing")
		r := synthesizePapers(papers, insights)
		synthResult = &r
		fmt.Println()
	}

	// ── Display ───────────────────────────────────────────────────────
	topicLabel := strings.Join(topicList, ", ")
	printHeader(topicLabel, query, len(papers), time.Now())

	shown := 0
	highSignal := 0
	for i, item := range items {
		if item.insight.Signal >= 7 {
			highSignal++
		}
		if *buildOnly && item.insight.Signal < 7 {
			continue
		}
		if *brief {
			printBriefLine(i+1, item.paper, item.insight)
		} else {
			printPaper(i+1, item.paper, item.insight, *verbose)
		}
		shown++
	}

	if !*brief {
		printSummary(len(papers), shown, highSignal)
	} else {
		fmt.Println()
	}

	// Synthesis footer
	if synthResult != nil {
		printSynthesis(papers, insights, *synthResult, items)
	}

	// Export
	if *export != "" {
		if err := exportMarkdown(papers, insights, synthResult, items, *export); err != nil {
			fmt.Fprintf(os.Stderr, "error exporting: %v\n", err)
		} else {
			fmt.Printf("%s✓ exported to %s%s\n\n", colorGreen, *export, colorReset)
		}
	}
}
