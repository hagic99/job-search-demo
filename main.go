package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/hagic99/job-search-demo/reviewrag"
)

//go:embed dashboard.html
var dashboardHTML string

var dashboard = template.Must(template.New("dashboard").Parse(dashboardHTML))

type demoApp struct {
	db                    *sql.DB
	origin, host, token   string
	scope, source, action string
	collect               func(context.Context) (batch, error)
	mu                    sync.Mutex
}

type card struct {
	job
	Guidance []reviewrag.Passage
}

type view struct {
	Title, Source, Action, Token, Error string
	ReviewAll, WithGuidance, Export     bool
	Counts                              totals
	Recent                              runSummary
	Jobs                                []card
}

func (app *demoApp) render(w http.ResponseWriter, r *http.Request, message string) {
	showAll := r.URL.Query().Get("reviewed") == "1"
	guidance := r.URL.Query().Get("guidance") == "1"
	export := r.URL.Path == "/report.html"
	last, counts, jobs, err := readDashboard(r.Context(), app.db, app.scope, showAll)
	if err != nil {
		log.Printf("read dashboard: %v", err)
		http.Error(w, "The saved jobs could not be loaded.", http.StatusInternalServerError)
		return
	}
	data := view{Title: "Job search demo", Source: app.source, Action: app.action, Token: app.token,
		ReviewAll: showAll, WithGuidance: guidance, Export: export, Counts: counts, Recent: last, Error: message}
	for _, j := range jobs {
		entry := card{job: j}
		if guidance {
			entry.Guidance = reviewrag.Retrieve(j.Title, j.Description)
		}
		data.Jobs = append(data.Jobs, entry)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if export {
		w.Header().Set("Content-Disposition", `attachment; filename="job-search-report.html"`)
	}
	if message != "" {
		w.WriteHeader(http.StatusBadGateway)
	}
	if err := dashboard.Execute(w, data); err != nil {
		log.Printf("render dashboard: %v", err)
	}
}

func (app *demoApp) collectJobs(w http.ResponseWriter, r *http.Request) {
	if !app.mu.TryLock() {
		http.Error(w, "A collection is already running.", http.StatusConflict)
		return
	}
	defer app.mu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	jobs, err := app.collect(ctx)
	if err != nil {
		app.render(w, r, err.Error())
		return
	}
	if _, err := saveRun(ctx, app.db, app.scope, jobs); err != nil {
		log.Printf("save collection: %v", err)
		http.Error(w, "The collection could not be saved.", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (app *demoApp) markReviewed(w http.ResponseWriter, r *http.Request) {
	out, err := app.db.ExecContext(r.Context(), "UPDATE jobs SET reviewed=1 WHERE scope=? AND id=?", app.scope, r.PostFormValue("id"))
	if err != nil {
		log.Printf("mark reviewed: %v", err)
		http.Error(w, "The review could not be saved.", http.StatusInternalServerError)
		return
	}
	n, err := out.RowsAffected()
	if err != nil || n != 1 {
		http.NotFound(w, r)
		return
	}
	target := "/"
	if r.PostFormValue("guidance") == "1" {
		target = "/?guidance=1"
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (app *demoApp) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { app.render(w, r, "") })
	mux.HandleFunc("GET /report.html", func(w http.ResponseWriter, r *http.Request) { app.render(w, r, "") })
	mux.HandleFunc("POST /collect", app.collectJobs)
	mux.HandleFunc("POST /review", app.markReviewed)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		if r.Host != app.host {
			http.Error(w, "Use the local dashboard address printed at startup.", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodPost {
			r.Body = http.MaxBytesReader(w, r.Body, 4096)
			if r.Header.Get("Origin") != app.origin || r.ParseForm() != nil || r.PostFormValue("token") != app.token {
				http.Error(w, "Reload the local dashboard and try again.", http.StatusForbidden)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func fixtureBatch(context.Context) (batch, error) {
	return batch{Jobs: []job{
		{ID: "spruce-1", Title: "Backend Software Engineer", Company: "Spruce Works", Location: "Europe", Workplace: "remote", Description: "Build Go APIs and durable data pipelines. Remote within Europe only. Confirm eligible countries and core hours."},
		{ID: "marker-1", Title: "Frontend Engineer", Company: "Marker Labs", Location: "Amsterdam", Workplace: "hybrid", Description: "Build accessible React components. Two days a week at the Amsterdam office. The office attendance policy is part of the role."},
		{ID: "spruce-1", Title: "Backend Software Engineer", Company: "Spruce Works", Location: "Europe", Workplace: "remote", Description: "Build Go APIs and durable data pipelines. Remote within Europe only. Confirm eligible countries and core hours."},
		{ID: "daylight-1", Title: "Platform Engineer", Company: "Daylight Systems", Location: "Europe", Workplace: "remote", Description: "Build a Kubernetes-based developer platform. Own production reliability and cloud runtime. This role includes on-call ownership."},
		{ID: "strata-1", Title: "Full Stack Contractor", Company: "Strata Studio", Location: "Remote", Workplace: "remote", Description: "Six-month freelance B2B contract to ship TypeScript integrations. Billed hourly. Confirm the workload and any rate cap."},
		{ID: "marker-2", Title: "Solutions Engineer", Company: "Marker Labs", Location: "Amsterdam", Workplace: "hybrid", Description: "Build customer integrations, lead implementation workshops and support product deployments."},
	}}, nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	board := flag.String("board", "", "Lever board slug; leave empty for synthetic demo mode")
	port := flag.Int("port", 8765, "Dashboard port on 127.0.0.1; use 0 for an available port")
	flag.Parse()
	if flag.NArg() != 0 || *port < 0 || *port > 65535 {
		return errors.New("use -board and -port to configure the demo")
	}
	if *board != "" && !boardSlug.MatchString(*board) {
		return errors.New("enter a Lever board slug, such as the final part of its careers URL")
	}
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(*port)))
	if err != nil {
		return err
	}
	defer listener.Close()
	const directory = ".demo"
	if err := os.MkdirAll(directory, 0700); err != nil {
		return err
	}
	db, err := openStore(filepath.Join(directory, "portfolio.sqlite"))
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	host := listener.Addr().String()
	app := demoApp{db: db, host: host, origin: "http://" + host, token: rand.Text(),
		scope: "synthetic", source: "Synthetic demo", action: "Run demo again", collect: fixtureBatch}
	if *board != "" {
		client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}}
		app.scope, app.source, app.action = "lever:"+*board, "Lever · "+*board, "Collect published jobs"
		app.collect = func(ctx context.Context) (batch, error) { return collectLever(ctx, client, leverEndpoint, *board) }
	} else {
		_, counts, _, err := readDashboard(ctx, db, app.scope, false)
		if err != nil {
			return err
		}
		if counts.Runs == 0 {
			fixture, _ := fixtureBatch(ctx)
			if _, err := saveRun(ctx, db, app.scope, fixture); err != nil {
				return err
			}
		}
	}
	server := &http.Server{Handler: app.handler(), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 40 * time.Second}
	go func() {
		<-ctx.Done()
		timeout, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(timeout)
	}()
	fmt.Println(app.origin)
	err = server.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
