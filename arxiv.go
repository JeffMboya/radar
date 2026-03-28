package main

import (
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// fetchPaperByID retrieves a single arXiv paper by its ID (e.g. "2603.25293").
func fetchPaperByID(id string) ([]Paper, error) {
	// Strip any version suffix just in case
	if idx := strings.Index(id, "v"); idx > 0 {
		id = id[:idx]
	}
	apiURL := fmt.Sprintf(
		"https://export.arxiv.org/api/query?id_list=%s&max_results=1",
		id,
	)

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Get(apiURL)
	if err != nil {
		return nil, fmt.Errorf("HTTP GET: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}

	var feed atomFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		return nil, fmt.Errorf("XML parse: %w", err)
	}

	papers := make([]Paper, 0, len(feed.Entries))
	for _, e := range feed.Entries {
		rawID := e.IDText
		if idx := strings.LastIndex(rawID, "/"); idx >= 0 {
			rawID = rawID[idx+1:]
		}
		if idx := strings.Index(rawID, "v"); idx >= 0 {
			rawID = rawID[:idx]
		}

		var authors []string
		for _, a := range e.Authors {
			if name := strings.TrimSpace(a.Name); name != "" {
				authors = append(authors, name)
			}
		}

		t, _ := time.Parse(time.RFC3339, e.Published)
		paperURL := "https://arxiv.org/abs/" + rawID
		for _, l := range e.Links {
			if l.Type == "text/html" || l.Rel == "alternate" {
				paperURL = l.Href
				break
			}
		}

		papers = append(papers, Paper{
			ID:        rawID,
			Title:     strings.Join(strings.Fields(e.Title), " "),
			Abstract:  strings.Join(strings.Fields(e.Summary), " "),
			Authors:   authors,
			Published: t,
			URL:       paperURL,
		})
	}
	return papers, nil
}

// parseSince parses a --since value into a time.Time cutoff.
// Accepts: "2d", "3d", "1w", "2w", or a date like "2026-03-25".
func parseSince(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	now := time.Now()

	if strings.HasSuffix(s, "d") {
		var days int
		if _, err := fmt.Sscanf(s, "%dd", &days); err != nil {
			return time.Time{}, fmt.Errorf("invalid since value %q — use e.g. '2d', '1w', or '2026-03-25'", s)
		}
		return now.AddDate(0, 0, -days), nil
	}
	if strings.HasSuffix(s, "w") {
		var weeks int
		if _, err := fmt.Sscanf(s, "%dw", &weeks); err != nil {
			return time.Time{}, fmt.Errorf("invalid since value %q — use e.g. '2d', '1w', or '2026-03-25'", s)
		}
		return now.AddDate(0, 0, -7*weeks), nil
	}

	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid since value %q — use e.g. '2d', '1w', or '2026-03-25'", s)
	}
	return t, nil
}

// Paper holds metadata for a single arXiv paper.
type Paper struct {
	ID        string
	Title     string
	Abstract  string
	Authors   []string
	Published time.Time
	URL       string
}

// arXiv Atom feed structures
type atomFeed struct {
	XMLName xml.Name    `xml:"feed"`
	Entries []atomEntry `xml:"entry"`
}

type atomEntry struct {
	IDText    string       `xml:"id"`
	Title     string       `xml:"title"`
	Summary   string       `xml:"summary"`
	Authors   []atomAuthor `xml:"author"`
	Published string       `xml:"published"`
	Links     []atomLink   `xml:"link"`
}

type atomAuthor struct {
	Name string `xml:"name"`
}

type atomLink struct {
	Href string `xml:"href,attr"`
	Type string `xml:"type,attr"`
	Rel  string `xml:"rel,attr"`
}

// fetchPapers retrieves recent papers from the arXiv API.
// topic is a category like "cs.AI"; query is optional free-text search.
func fetchPapers(topic, query string, n int) ([]Paper, error) {
	if n < 1 {
		n = 1
	}
	if n > 50 {
		n = 50
	}

	// Build arXiv search query
	searchQuery := "cat:" + topic
	if query != "" {
		for _, word := range strings.Fields(query) {
			searchQuery += "+AND+ti:" + word
		}
	}

	apiURL := fmt.Sprintf(
		"https://export.arxiv.org/api/query?search_query=%s&sortBy=submittedDate&sortOrder=descending&start=0&max_results=%d",
		searchQuery, n,
	)

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Get(apiURL)
	if err != nil {
		return nil, fmt.Errorf("HTTP GET: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}

	var feed atomFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		return nil, fmt.Errorf("XML parse: %w", err)
	}

	papers := make([]Paper, 0, len(feed.Entries))
	for _, e := range feed.Entries {
		// Extract clean arXiv ID from URL like "http://arxiv.org/abs/2603.25293v1"
		id := e.IDText
		if idx := strings.LastIndex(id, "/"); idx >= 0 {
			id = id[idx+1:]
		}
		if idx := strings.Index(id, "v"); idx >= 0 {
			id = id[:idx]
		}

		var authors []string
		for _, a := range e.Authors {
			name := strings.TrimSpace(a.Name)
			if name != "" {
				authors = append(authors, name)
			}
		}

		t, _ := time.Parse(time.RFC3339, e.Published)

		// Prefer HTML link
		paperURL := "https://arxiv.org/abs/" + id
		for _, l := range e.Links {
			if l.Type == "text/html" || l.Rel == "alternate" {
				paperURL = l.Href
				break
			}
		}

		papers = append(papers, Paper{
			ID:        id,
			Title:     strings.Join(strings.Fields(e.Title), " "),
			Abstract:  strings.Join(strings.Fields(e.Summary), " "),
			Authors:   authors,
			Published: t,
			URL:       paperURL,
		})
	}

	return papers, nil
}
