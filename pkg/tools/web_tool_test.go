package tools

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFetchWebBodyOK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("hello"))
	}))
	defer srv.Close()

	body, err := fetchWebBody(srv.URL)
	if err != nil {
		t.Fatalf("fetchWebBody error: %v", err)
	}
	if string(body) != "hello" {
		t.Fatalf("body = %q, want %q", body, "hello")
	}
}

func TestFetchWebBodyRejectsNon2xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("boom"))
	}))
	defer srv.Close()

	if _, err := fetchWebBody(srv.URL); err == nil {
		t.Fatal("expected error for non-2xx status, got nil")
	}
}

func TestFetchWebBodyEnforcesCap(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(strings.Repeat("a", webMaxBodyBytes+1)))
	}))
	defer srv.Close()

	if _, err := fetchWebBody(srv.URL); err == nil {
		t.Fatal("expected error for body over cap, got nil")
	}
}

func TestFetchWebBodyHonorsTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	old := webHTTPClient
	webHTTPClient = &http.Client{Timeout: 50 * time.Millisecond}
	defer func() { webHTTPClient = old }()

	if _, err := fetchWebBody(srv.URL); err == nil {
		t.Fatal("expected timeout error, got nil")
	}
}

func TestWebExtractRejectsBadURLs(t *testing.T) {
	cases := []map[string]any{
		{},
		{"url": 42},
		{"url": "ftp://example.com/file"},
		{"url": "/relative/path"},
		{"url": "https://"},
		{"url": "not a url"},
	}
	for i, args := range cases {
		if _, err := webExtractHandler(args, nil); err == nil {
			t.Errorf("case %d (%v): expected error, got nil", i, args)
		}
	}
}

func TestWebExtractSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("page text"))
	}))
	defer srv.Close()

	out, err := webExtractHandler(map[string]any{"url": srv.URL}, nil)
	if err != nil {
		t.Fatalf("webExtractHandler error: %v", err)
	}
	m, ok := out.(map[string]any)
	if !ok {
		t.Fatalf("result type = %T, want map[string]any", out)
	}
	if m["body"] != "page text" || m["bytes"] != len("page text") || m["url"] != srv.URL {
		t.Fatalf("unexpected result: %v", m)
	}
}

func TestParseWebSearchResultsRejectsInvalidJSON(t *testing.T) {
	if _, err := parseWebSearchResults("go", []byte("<html>not json</html>"), 5); err == nil {
		t.Fatal("expected error for invalid JSON body, got nil")
	}
}

func TestParseWebSearchResultsParsesAbstractAndTopics(t *testing.T) {
	body := []byte(`{"AbstractURL":"https://example.com/a","AbstractText":"abstract text","Heading":"Heading","RelatedTopics":[{"Text":"topic one","FirstURL":"https://example.com/1"},{"Text":"topic two","FirstURL":"https://example.com/2"}]}`)
	result, err := parseWebSearchResults("go", body, 2)
	if err != nil {
		t.Fatalf("parseWebSearchResults error: %v", err)
	}
	if result.Query != "go" || len(result.Results) != 2 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if result.Results[0].URL != "https://example.com/a" || result.Results[0].Snippet != "abstract text" {
		t.Fatalf("unexpected first result: %+v", result.Results[0])
	}
	if result.Results[1].URL != "https://example.com/1" {
		t.Fatalf("unexpected second result: %+v", result.Results[1])
	}
}

func TestParseWebSearchResultsFlattensGroupedTopics(t *testing.T) {
	// DuckDuckGo groups related topics on disambiguation/category
	// responses: the group carries a Name and a nested Topics array
	// and no Text of its own, so the plain-topic loop found nothing.
	body := []byte(`{"RelatedTopics":[{"Name":"Group A","Topics":[{"Text":"grouped one","FirstURL":"https://example.com/g1"},{"Text":"grouped two","FirstURL":"https://example.com/g2"}]},{"Text":"plain","FirstURL":"https://example.com/p"}]}`)
	result, err := parseWebSearchResults("go", body, 5)
	if err != nil {
		t.Fatalf("parseWebSearchResults error: %v", err)
	}
	if len(result.Results) != 3 {
		t.Fatalf("expected 3 results, got %+v", result.Results)
	}
	wantURLs := []string{"https://example.com/g1", "https://example.com/g2", "https://example.com/p"}
	for i, want := range wantURLs {
		if result.Results[i].URL != want {
			t.Fatalf("result %d URL = %q, want %q (all: %+v)", i, result.Results[i].URL, want, result.Results)
		}
	}
}

func TestParseWebSearchResultsGroupedTopicsRespectLimit(t *testing.T) {
	body := []byte(`{"RelatedTopics":[{"Name":"Group A","Topics":[{"Text":"one","FirstURL":"https://example.com/1"},{"Text":"two","FirstURL":"https://example.com/2"},{"Text":"three","FirstURL":"https://example.com/3"}]}]}`)
	result, err := parseWebSearchResults("go", body, 2)
	if err != nil {
		t.Fatalf("parseWebSearchResults error: %v", err)
	}
	if len(result.Results) != 2 || result.Results[1].URL != "https://example.com/2" {
		t.Fatalf("expected first 2 grouped topics, got %+v", result.Results)
	}
}

func TestFlattenDDGTopicsNestedGroups(t *testing.T) {
	topics := []ddgTopic{
		{Topics: []ddgTopic{{Topics: []ddgTopic{{Text: "deep", FirstURL: "https://example.com/deep"}}}}},
		{Text: "plain", FirstURL: "https://example.com/plain"},
		{},
	}
	flat := flattenDDGTopics(topics)
	if len(flat) != 3 || flat[0].Text != "deep" || flat[1].Text != "plain" || flat[2].Text != "" {
		t.Fatalf("unexpected flattened topics: %+v", flat)
	}
}

func TestParseWebSearchResultsValidEmptyIsNotError(t *testing.T) {
	result, err := parseWebSearchResults("go", []byte(`{}`), 5)
	if err != nil {
		t.Fatalf("parseWebSearchResults error: %v", err)
	}
	if len(result.Results) != 0 {
		t.Fatalf("expected no results, got %+v", result.Results)
	}
}

func TestClampWebMaxResults(t *testing.T) {
	cases := []struct {
		name string
		args map[string]any
		want int
	}{
		{"missing uses default", map[string]any{}, 5},
		{"integral float", map[string]any{"max_results": float64(3)}, 3},
		{"fractional uses default not truncation", map[string]any{"max_results": float64(3.9)}, 5},
		{"zero clamps to one", map[string]any{"max_results": float64(0)}, 1},
		{"negative clamps to one", map[string]any{"max_results": float64(-2)}, 1},
		{"above range clamps to twenty", map[string]any{"max_results": float64(99)}, 20},
		{"numeric string", map[string]any{"max_results": "7"}, 7},
		{"junk string uses default", map[string]any{"max_results": "7x"}, 5},
	}
	for _, c := range cases {
		if got := clampWebMaxResults(c.args); got != c.want {
			t.Errorf("%s: clampWebMaxResults = %d, want %d", c.name, got, c.want)
		}
	}
}

func TestWebSearchMissingQuery(t *testing.T) {
	if _, err := webSearchHandler(map[string]any{}, nil); err == nil {
		t.Fatal("expected error for missing query, got nil")
	}
	if _, err := webSearchHandler(map[string]any{"query": 7}, nil); err == nil {
		t.Fatal("expected error for non-string query, got nil")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestWebSearchRejectsBlankQueryWithoutNetwork(t *testing.T) {
	called := false
	old := webHTTPClient
	webHTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		called = true
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{}`)),
		}, nil
	})}
	defer func() { webHTTPClient = old }()

	for _, q := range []string{"", "   ", "\t\n"} {
		called = false
		_, err := webSearchHandler(map[string]any{"query": q}, nil)
		if err == nil || !strings.Contains(err.Error(), "non-empty") {
			t.Fatalf("query %q: error = %v, want non-empty query error", q, err)
		}
		if called {
			t.Fatalf("query %q: network was called for a blank query", q)
		}
	}
}

func TestWebSearchTrimsQuery(t *testing.T) {
	var gotQ string
	old := webHTTPClient
	webHTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		gotQ = r.URL.Query().Get("q")
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body: io.NopCloser(strings.NewReader(
				`{"AbstractURL":"https://example.com/a","AbstractText":"abstract","Heading":"Heading"}`)),
		}, nil
	})}
	defer func() { webHTTPClient = old }()

	out, err := webSearchHandler(map[string]any{"query": "  go  "}, nil)
	if err != nil {
		t.Fatalf("webSearchHandler error: %v", err)
	}
	result, ok := out.(WebSearchResult)
	if !ok {
		t.Fatalf("result type = %T, want WebSearchResult", out)
	}
	if result.Query != "go" || gotQ != "go" {
		t.Fatalf("trimmed query: result.Query=%q sent q=%q, want both %q", result.Query, gotQ, "go")
	}
	if len(result.Results) != 1 {
		t.Fatalf("expected 1 result, got %+v", result.Results)
	}
}
