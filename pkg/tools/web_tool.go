package tools

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/robertpelloni/hermes-agent/pkg/toolregistry"
)

const (
	webHTTPTimeout = 15 * time.Second
	webMaxBodyBytes = 2 << 20 // 2 MiB
)

var webHTTPClient = &http.Client{Timeout: webHTTPTimeout}

func fetchWebBody(rawURL string) ([]byte, error) {
	resp, err := webHTTPClient.Get(rawURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("unexpected HTTP status %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, webMaxBodyBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > webMaxBodyBytes {
		return nil, fmt.Errorf("response body exceeds %d bytes", webMaxBodyBytes)
	}
	return body, nil
}

func init() {
	// Register web_search
	toolregistry.Global().Register(&toolregistry.Tool{
		Name:        "web_search",
		Description: "Search the web for information. Returns a list of results with URLs and snippets.",
		Category:    "web",
		Parameters: map[string]any{
			"query": map[string]string{"type": "string", "description": "The search query"},
			"max_results": map[string]any{
				"type":        "integer",
				"description": "Maximum number of results",
				"default":     5,
			},
		},
		Handler: webSearchHandler,
		Native:  true,
	})

	// Register web_extract
	toolregistry.Global().Register(&toolregistry.Tool{
		Name:        "web_extract",
		Description: "Extract text content from a web page.",
		Category:    "web",
		Parameters: map[string]any{
			"url": map[string]string{"type": "string", "description": "The URL to extract content from"},
		},
		Handler: webExtractHandler,
		Native:  true,
	})
}

type WebSearchResult struct {
	Query   string              `json:"query"`
	Results []WebSearchItem     `json:"results"`
}

type WebSearchItem struct {
	URL     string `json:"url"`
	Title   string `json:"title"`
	Snippet string `json:"snippet"`
}

// clampWebMaxResults reads the max_results argument through the
// shared strict integer parser (fractional, NaN, and infinite
// values fall back to the default instead of being truncated by an
// int conversion), then clamps to the documented 1-20 range.
func clampWebMaxResults(args map[string]any) int {
	maxResults := getArgInt(args, "max_results", 5)
	if maxResults < 1 {
		maxResults = 1
	}
	if maxResults > 20 {
		maxResults = 20
	}
	return maxResults
}

func webSearchHandler(args map[string]any, _ map[string]any) (any, error) {
	qRaw, ok := args["query"]
	if !ok {
		return nil, fmt.Errorf("missing 'query' argument")
	}
	query, ok := qRaw.(string)
	if !ok {
		return nil, fmt.Errorf("'query' must be a string")
	}
	// An empty or blank query is not a search that found nothing: it
	// previously went to the network with q= and returned an empty
	// success, so the model could not tell "no results" from "never
	// searched" — the same empty-needle class fixed for the memory,
	// session, and model searches. Trim before use so a padded query
	// searches for (and reports) the intended terms.
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("'query' must be a non-empty string")
	}

	maxResults := clampWebMaxResults(args)

	// Use DuckDuckGo's instant answer API (no API key required)
	// Fallback: JSON endpoint
	apiURL := fmt.Sprintf("https://api.duckduckgo.com/?q=%s&format=json&no_html=1&skip_disambig=1",
		url.QueryEscape(query))

	body, err := fetchWebBody(apiURL)
	if err != nil {
		log.Printf("[web_search] HTTP error: %v", err)
		return nil, fmt.Errorf("search request failed: %w", err)
	}

	return parseWebSearchResults(query, body, maxResults)
}

// ddgTopic is one DuckDuckGo RelatedTopics entry. An entry is
// either a plain topic (Text/FirstURL) or a group: a Name with a
// nested Topics array of plain topics (the disambiguation and
// category forms). Groups carry no Text of their own.
type ddgTopic struct {
	Text     string     `json:"Text"`
	FirstURL string     `json:"FirstURL"`
	Topics   []ddgTopic `json:"Topics"`
}

// flattenDDGTopics returns the plain topics in topics, expanding
// any nested groups depth-first in document order.
func flattenDDGTopics(topics []ddgTopic) []ddgTopic {
	flat := make([]ddgTopic, 0, len(topics))
	for _, topic := range topics {
		if topic.Text != "" || len(topic.Topics) == 0 {
			flat = append(flat, ddgTopic{Text: topic.Text, FirstURL: topic.FirstURL})
		}
		if len(topic.Topics) > 0 {
			flat = append(flat, flattenDDGTopics(topic.Topics)...)
		}
	}
	return flat
}

// parseWebSearchResults parses a DuckDuckGo instant-answer body. A
// body that is not valid JSON (for example an HTML error page served
// with 200) is an error, not an empty result set: returning empty
// success made a broken search response look like a search that
// simply found nothing.
func parseWebSearchResults(query string, body []byte, maxResults int) (WebSearchResult, error) {
	result := WebSearchResult{
		Query:   query,
		Results: make([]WebSearchItem, 0),
	}

	var ddgResponse struct {
		AbstractURL    string     `json:"AbstractURL"`
		AbstractText   string     `json:"AbstractText"`
		AbstractSource string     `json:"AbstractSource"`
		Heading        string     `json:"Heading"`
		RelatedTopics  []ddgTopic `json:"RelatedTopics"`
	}

	if err := json.Unmarshal(body, &ddgResponse); err != nil {
		return WebSearchResult{}, fmt.Errorf("parsing search response: %w", err)
	}

	// Abstract result is the main answer
	if ddgResponse.AbstractURL != "" && ddgResponse.AbstractText != "" {
		result.Results = append(result.Results, WebSearchItem{
			URL:     ddgResponse.AbstractURL,
			Title:   ddgResponse.Heading,
			Snippet: ddgResponse.AbstractText,
		})
	}

	// Related topics provide search results. Group entries (a Name
	// with nested Topics, and no Text) previously contributed
	// nothing, so a response whose topics were all grouped returned
	// an empty result set even though it carried results.
	for _, topic := range flattenDDGTopics(ddgResponse.RelatedTopics) {
		if len(result.Results) >= maxResults {
			break
		}
		if topic.Text != "" {
			result.Results = append(result.Results, WebSearchItem{
				URL:     topic.FirstURL,
				Title:   topic.Text,
				Snippet: topic.Text,
			})
		}
	}

	return result, nil
}

func webExtractHandler(args map[string]any, _ map[string]any) (any, error) {
	urlRaw, ok := args["url"]
	if !ok {
		return nil, fmt.Errorf("missing 'url' argument")
	}
	pageURL, ok := urlRaw.(string)
	if !ok {
		return nil, fmt.Errorf("'url' must be a string")
	}

	parsed, err := url.Parse(pageURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("'url' must be an absolute http or https URL")
	}

	body, err := fetchWebBody(pageURL)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch URL: %w", err)
	}

	return map[string]any{
		"url":   pageURL,
		"body":  string(body),
		"bytes": len(body),
	}, nil
}
