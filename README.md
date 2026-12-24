# Job Search Demo

A local Go dashboard for collecting job listings, deduplicating repeated observations, tracking manual reviews, and exporting an HTML report. Start with synthetic jobs or collect published listings from one Lever board.

## Install and run

Requires Go 1.26 or newer. From the repository directory, run:

```sh
bash scripts/install.sh
"$HOME/.local/share/job-search-demo/start"
```

The installer builds the executable and creates a launcher. It uses `$HOME/.local/share/job-search-demo` by default, or `$XDG_DATA_HOME/job-search-demo` when `XDG_DATA_HOME` is set. Pass a directory to the installer to choose a different location. On the first start, the demo creates its SQLite database at `.demo/portfolio.sqlite` inside that directory. Run the installer again with the same path to update the executable and keep your saved jobs and reviews.

For a quick start from source, run `go run .` in the checkout.

Open [the local dashboard](http://127.0.0.1:8765). The first start loads five fictional jobs from six observations. Click **Run demo again** to see how duplicates are handled. Mark a job reviewed and collect again to see the review state carry forward. **Include reviewed** shows the full saved list. **Export HTML** downloads the current view.

### Collect from Lever

```sh
"$HOME/.local/share/job-search-demo/start" -board YOUR_BOARD_SLUG
```

Use the site slug from a public Lever careers URL. If you're running from source, use `go run . -board YOUR_BOARD_SLUG`. Click **Collect published jobs** to request that board. The collector reads at most 10 pages of 50 postings per run and stops earlier when a page is short. Use **Show review guidance** to see passages retrieved from a bundled playbook for each role. No sign-in or API key is required.

Lever explicitly permits third parties to collect published postings through its public API. The demo links back to the hosted listing. Keep any collected role content local unless you have permission to publish it. [Lever Postings API](https://github.com/lever/postings-api#introduction)

## What it demonstrates

| Area | Behavior |
| --- | --- |
| Collection | Context-aware HTTP pagination, bounded responses, and explicit rate-limit failure. |
| Storage | SQLite records each completed run with its job changes in one transaction. |
| Deduplication | A posting is keyed by its source, board, and ID. Later observations refresh the job and preserve its review state. |
| Review guidance | BM25 retrieves up to three passages from a versioned playbook. The demo displays the retrieval results locally. |
| Reporting | The dashboard and offline HTML export use the same queries. |

The demo binds to loopback and stores its state at `.demo/portfolio.sqlite`. It starts in synthetic mode with no requests to external sites. Use `-port` to change the dashboard port.

## Verify

```sh
go test ./...
```

The tests cover Lever pagination with a local HTTP fixture, unsafe URL handling, persisted reviews across repeated collection, and deterministic retrieval. See the [architecture notes](docs/architecture.md) for the data flow.
