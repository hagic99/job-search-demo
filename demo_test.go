package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestLeverCollectsPublishedPages(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/example" || q.Get("mode") != "json" || q.Get("limit") != "50" {
			t.Errorf("unexpected request %s", r.URL)
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		var postings []leverPosting
		switch q.Get("skip") {
		case "0":
			for i := 0; i < 50; i++ {
				id := fmt.Sprint(i)
				postings = append(postings, leverPosting{
					ID: id, Text: "Sample role", HostedURL: "https://jobs.lever.co/example/" + id + "?tracking=sample",
				})
			}
		case "50":
			postings = []leverPosting{{ID: "last", Text: "Last role", HostedURL: "https://unknown.example/hidden", DescriptionPlain: "Public posting."}}
		default:
			t.Errorf("unnecessary page request: %s", q.Get("skip"))
			http.Error(w, "unexpected page", http.StatusBadRequest)
			return
		}
		json.NewEncoder(w).Encode(postings)
	}))
	defer server.Close()
	out, err := collectLever(context.Background(), server.Client(), server.URL, "example")
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Jobs) != 51 || out.Limited || out.Jobs[0].URL != "https://jobs.lever.co/example/0" || out.Jobs[50].URL != "" {
		t.Fatalf("unexpected collection result: %d postings, limited=%v", len(out.Jobs), out.Limited)
	}
	if _, err := collectLever(context.Background(), server.Client(), server.URL, "../internal"); err == nil {
		t.Fatal("collector accepted an unsafe board name")
	}
}

func TestDemoRetainsReviewsAcrossCollectionsAndExports(t *testing.T) {
	path := filepath.Join(t.TempDir(), "portfolio.sqlite")
	db, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	app := demoApp{db: db, host: "127.0.0.1:8765", origin: "http://127.0.0.1:8765", token: "fixture-token",
		scope: "synthetic", source: "Synthetic demo", collect: fixtureBatch}
	handler := app.handler()
	call := func(method, path string, fields url.Values, origin string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, app.origin+path, strings.NewReader(fields.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		return rec
	}
	form := url.Values{"token": {app.token}}
	if result := call("POST", "/collect", form, "https://example.invalid"); result.Code != http.StatusForbidden {
		t.Fatalf("expected request from outside the dashboard to be rejected, got %d", result.Code)
	}
	if result := call("POST", "/collect", form, app.origin); result.Code != http.StatusSeeOther {
		t.Fatalf("fixture collection failed, status %d", result.Code)
	}
	form.Set("id", "spruce-1")
	if result := call("POST", "/review", form, app.origin); result.Code != http.StatusSeeOther {
		t.Fatalf("fixture review failed, status %d", result.Code)
	}
	if result := call("POST", "/collect", form, app.origin); result.Code != http.StatusSeeOther {
		t.Fatalf("repeated fixture collection failed, status %d", result.Code)
	}
	run, counts, jobs, err := readDashboard(context.Background(), db, "synthetic", false)
	if err != nil || run.Added != 0 || run.Repeated != 6 || counts.Saved != 5 || counts.Reviewed != 1 || len(jobs) != 4 {
		t.Fatalf("review or deduplication changed: run=%+v counts=%+v err=%v", run, counts, err)
	}
	report := call("GET", "/report.html?reviewed=1&guidance=1", nil, "").Body.String()
	if strings.Contains(report, app.token) || !strings.Contains(report, "Backend Software Engineer") ||
		!strings.Contains(report, "Check eligible countries") {
		t.Fatal("export must show the saved role and guidance with no dashboard token")
	}
}
