# Architecture

The dashboard uses Go HTTP handlers and embedded HTML templates. Synthetic and Lever modes provide the same job batch structure. The Lever adapter reads the official public Postings API. It validates the board slug and hosted listing URL, limits response size and page count, and stops on a rate limit.

```mermaid
flowchart LR
    A["Synthetic fixture or public Lever API"] --> B["Normalize job batch"]
    B --> C["SQLite transaction"]
    C --> D["Local dashboard and HTML report"]
    E["Bundled guidance"] --> F["Local BM25 retrieval"]
    C --> F
    F --> D
```

The database keys records by source scope and posting ID. A collection inserts new rows, refreshes duplicates, and records the totals in the same transaction. Each scope has its own saved list and run history. The review flag survives repeated collection.

The review guidance uses titles and descriptions to query a small, bundled playbook. The retrieved passages are general guidance. The demo leaves the final review decision to the user and makes no calls to a model provider. A full retrieval-augmented reviewer can pass the same passages to its assessment model.

The server listens on loopback. Write requests require an origin match and a per-process form token. The HTML export omits live controls and session data. The demo runtime uses a standalone SQLite file under the ignored `.demo` directory.

## Share fixes with another app

The retrieval playbook is an importable Go package at `github.com/hagic99/job-search-demo/reviewrag`. A separate app can pin a release of this module and call `reviewrag.Retrieve` using its own descriptions. To apply a fix to a shared package, change and test it here, publish a version, and update the private app's dependency after its regression tests pass. Both apps then use the same implementation.

For other reusable features, move the portable logic and fixtures into a public package with a small API. Keep application-specific adapters in their own app. Dashboard or storage behavior can be shared once both apps use the same interface.
