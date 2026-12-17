# kloakd-go

Official Go SDK for the [KLOAKD API](https://kloakd.dev) — the anti-bot intelligence platform.

## Requirements

- Go 1.18+
- KLOAKD API key and organization ID

## Installation

```bash
go get github.com/kloakd-dev/kloakd-go
```

## Quickstart

```go
package main

import (
    "context"
    "fmt"
    "log"

    kloakd "github.com/kloakd-dev/kloakd-go"
)

func main() {
    client, err := kloakd.New(kloakd.Config{
        APIKey:         "sk-live-...",
        OrganizationID: "your-org-uuid",
    })
    if err != nil {
        log.Fatal(err)
    }

    ctx := context.Background()

    // Anti-bot fetch
    fetch, err := client.Evadr.Fetch(ctx, "https://books.toscrape.com", nil)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Printf("Fetched via tier %d\n", fetch.TierUsed)

    // Site crawl (waits for the crawl, then returns every page)
    crawl, err := client.Webgrph.Crawl(ctx, "https://books.toscrape.com", &kloakd.CrawlOptions{
        MaxDepth: 2,
        MaxPages: 50,
    })
    if err != nil {
        log.Fatal(err)
    }
    fmt.Printf("Found %d pages\n", crawl.TotalPages)

    // Extract structured data ({field: "css:selector"} is converted to the
    // API's {"fields": [{"name", "selector"}]})
    data, err := client.Kolektr.Extract(ctx, "https://books.toscrape.com", &kloakd.ExtractOptions{
        SchemaSpec: map[string]interface{}{
            "title": "css:h3 a",
            "price": "css:p.price_color",
        },
    })
    if err != nil {
        log.Fatal(err)
    }
    fmt.Printf("Extracted %d records\n", data.TotalRecords)
}
```

## Your organisation and data use

Every route takes your organisation's id. `NewFromAPIKey` asks the API which
organisation the key acts for, so the key is all you need; `WhoAmI` and
`Usage` are not metered:

```go
client, err := kloakd.NewFromAPIKey(ctx, kloakd.Config{APIKey: os.Getenv("KLOAKD_API_KEY")}) // GET /api/v1/auth/whoami
me, err := client.WhoAmI(ctx)
fmt.Println(me.OrganizationID, me.PlanTier, me.EntitledModules)

used, err := client.Usage(ctx) // GET activity/usage
fmt.Println(used.GBUsed, used.GBLimit, used.GBRemaining, used.ByKindBytes)
```

`PlanTier` is the billing tier every route applies. `GBLimit` and
`GBRemaining` are nil on an unlimited plan; `Allowed` is false when new work
would be refused (`Reason`, for example `gb_exhausted`). An invalid key
returns `*AuthenticationError`.

## Configuration

```go
client, err := kloakd.New(kloakd.Config{
    APIKey:         "sk-live-...",   // required
    OrganizationID: "org-uuid",      // required
    BaseURL:        "https://api.kloakd.dev", // optional, default shown
    Timeout:        100 * time.Second,        // optional, default 100 s (per attempt; not applied to SSE streams)
    MaxRetries:     3,                        // optional, default 3
    HTTPClient:     customHTTPClient,         // optional, for testing/proxies
    PollInterval:   3 * time.Second,          // optional: first wait when following a 202
    PollTimeout:    15 * time.Minute,         // optional: longest wait for a handed-off job
})
```

### Long requests (HTTP 202 hand-off)

The API answers synchronous requests within about 85 s (it sits behind
Cloudflare, which closes requests at 100 s). A request still running then
continues as a job: the API answers 202 with a `job_id` and `poll_url`, and
the SDK polls `poll_url` (waits grow 1.5× from `PollInterval`, at most 15 s)
and returns the same typed result a direct answer would have. This applies to
`Evadr.Fetch`, `Kolektr.Extract`, `Fetchyr.Authenticate`, `DetectForms`,
`FillForm`, `DetectMFA`, `Nexus.Analyze`, `Synthesize` and
`Client.UnifiedScrape`. A
failed or expired job is an `*kloakd.ApiError` with `Code` `"job_failed"`; a
job still running at `PollTimeout` has `Code` `"job_timeout"`; `JobID` names
the job. A `poll_url` not on the base URL's scheme and host is a
`*kloakd.PollURLRefusedError` (`Code` `"poll_url_refused"`) before any poll:
the poll carries your API key, so it is never sent elsewhere. Cancelling
`ctx` stops the wait.

The default `Timeout` (100 s) is above the API's 85 s wait, so the 202
arrives before the client gives up. To resume a wait that ended with
`job_timeout`, call `client.WaitForHandoff(ctx, apiErr.JobID, nil)`;
`client.GetHandoff(ctx, jobID)` reads the job's state once
(`GET handoff/{job_id}`).

### Streams

`Evadr.FetchStream` / `JobEvents`, `Webgrph.CrawlStream` / `CrawlEvents`,
`Parlyr.ChatStream` and `Client.CrawlStream` return a channel. Streams are
not bound by `Timeout` (use `ctx`). If reading a stream fails, the last
value on the channel carries `Err`:

```go
for ev := range ch {
    if ev.Err != nil {
        log.Fatal(ev.Err)
    }
    // ...
}
```

## Modules

### `client.Evadr` — Anti-Bot Intelligence

```go
// Fetch a URL through anti-bot bypass
result, err := client.Evadr.Fetch(ctx, url, nil)

// A fetch handed off as a job (HTTP 202) is followed to its result.
// FetchOptions overrides Config.PollInterval / PollTimeout for one call:
fetch, err = client.Evadr.Fetch(ctx, url, &kloakd.FetchOptions{
    PollInterval: 3 * time.Second, PollTimeout: 15 * time.Minute,
})

// Async job
jobID, err := client.Evadr.FetchAsync(ctx, url, nil)

// Stream a fetch's progress (starts an async job, streams its events).
// A job with a live pipeline streams pipeline events (event.Pipeline);
// otherwise Type is STATUS, COMPLETE (TierUsed, ArtifactID), FAILED or ERROR.
ch, err := client.Evadr.FetchStream(ctx, url, nil)
for event := range ch {
    if event.Pipeline != nil {
        fmt.Println(event.Pipeline.EventType, event.Pipeline.Message)
    } else {
        fmt.Println(event.Type, event.Status)
    }
}

// Analyze anti-bot defenses
analysis, err := client.Evadr.Analyze(ctx, url, nil)
```

### `client.Webgrph` — Site Mapping

```go
// Crawl a site: starts the crawl, waits for it, returns every page
crawl, err := client.Webgrph.Crawl(ctx, url, &kloakd.CrawlOptions{MaxDepth: 3, MaxPages: 100})
// crawl.TotalPages and len(crawl.Pages) count every page found, fetched or
// not; crawl.PagesFetched and PagesUnfetched say how many were fetched

// Or start it and wait for it by id (nil: poll every 3 s, for 60 min)
started, err := client.Webgrph.StartCrawl(ctx, url, nil)
crawl, err = client.Webgrph.WaitForCrawl(ctx, started.CrawlID, nil)
status, err := client.Webgrph.GetCrawlStatus(ctx, started.CrawlID) // the raw status, once

// Crawl policy: scope, budget and capture mode
crawl, err = client.Webgrph.Crawl(ctx, url, &kloakd.CrawlOptions{
    CaptureMode: "content",
    Scope:       map[string]interface{}{"same_domain": true},
    Budget:      map[string]interface{}{"max_resources": 500},
})

// Stream a crawl's pipeline events
ch, err := client.Webgrph.CrawlStream(ctx, url, nil)
for event := range ch {
    fmt.Println(event.EventType, event.StageID, event.Message)
}

// The pages listing, one page at a time (Limit 1-1000, default 100). Every
// page found is listed, fetched or not (each page's fetch status says
// which); IncludeGrouping also returns the tree's grouping folders
// (PageNode.IsGrouping), which were not fetched.
pages, err := client.Webgrph.ListCrawlPages(ctx, crawl.CrawlID, &kloakd.CrawlPagesOptions{Limit: 500})
for pages.NextCursor != "" {
    pages, err = client.Webgrph.ListCrawlPages(ctx, crawl.CrawlID,
        &kloakd.CrawlPagesOptions{Cursor: pages.NextCursor, Limit: 500})
}

// Discovery sessions: active only (true) or all (false)
sessions, err := client.Webgrph.ListSessions(ctx, true)

// Reader view, from a crawl's cache or with an authenticated session
view, err := client.Webgrph.ReaderView(ctx, url, &kloakd.ReaderViewOptions{CrawlID: crawl.CrawlID})
```

#### Estimate, then start

A crawl maps the site's pages and links; crawl-extract also returns the items on each page as rows.

Before starting a job, ask the API what it will do. The estimate is not
metered (no charge, no work slot). It gives the depth and page cap after
your plan's limits (`Clamped` when a value was lowered), the pages the site
seems to have (`Site.SitemapPages`, `Site.HomepageLinks`), the pages the
job will fetch (`EstPages.Low`–`EstPages.High`, with `EstPages.Source`
`sitemap`, `homepage_links` or `limit`), the time budget the crawl will use
(`TimeBudgetS`), a duration range in seconds (`EstDurationS`), the data use
(`EstGB` against `GBRemaining`), any `Warning`, and an `Explanation` of the
mode. Then start with the values you accept, or adjust and estimate again.

```go
est, err := client.Webgrph.EstimateCrawl(ctx, url, &kloakd.CrawlEstimateOptions{MaxDepth: 2, MaxPages: 100})
if err != nil {
    return err
}
fmt.Printf("%d-%d pages (%s), %.0f-%.0f s, %.2f GB\n", est.EstPages.Low, est.EstPages.High,
    est.EstPages.Source, est.EstDurationS.Low, est.EstDurationS.High, est.EstGB)
if est.Warning != nil {
    fmt.Println(*est.Warning)
}
started, err := client.Webgrph.StartCrawl(ctx, url, &kloakd.CrawlOptions{MaxDepth: est.MaxDepth, MaxPages: est.MaxPages})

// The same for crawl-extract (the plan needs Kolektr)
est, err = client.Webgrph.EstimateCrawlExtract(ctx, url, &kloakd.CrawlExtractEstimateOptions{
    MaxPages: 200,
    Extract:  &kloakd.CrawlExtractSpec{Fields: []string{"title", "price"}},
})
```

While a crawl runs, its status has `TimeBudgetS`, `ElapsedS` and
`EstRemainingS` (`CrawlResult` and `CrawlExtractStatus`); they are nil until
the crawl reports them.

#### Page extras, data limits and consent

A page's extras (images, video and audio, fonts, stylesheets and tracking)
are **not loaded by default**; its document, scripts and data always are.
Ask for an extra per job with `IncludeResources` (`kloakd.ResourceImages`,
`ResourceMedia`, `ResourceFonts`, `ResourceStylesheets`, `ResourceTracking`)
on `CrawlOptions`, `CrawlExtractOptions` and the estimate options. With
`CaptureMode: "visual"`, images and stylesheets are included automatically:
give the estimate the job's `CaptureMode` and it lists them in
`IncludeResourcesLocked` (extras the user cannot turn off), while its
`IncludeResources` is the effective set.

Extras are off by default on every browser route, not only crawls:
`FetchOptions` (`Evadr.Fetch`), `FetchAsyncOptions` (`Evadr.FetchAsync`),
`FetchStreamOptions` (`Evadr.FetchStream`), `ExtractOptions`
(`Kolektr.Extract`) and `ExtractHTMLOptions` (`Kolektr.ExtractHTML`) take
the same `IncludeResources`; unset means none.

```go
res, err := client.Evadr.Fetch(ctx, url, &kloakd.FetchOptions{IncludeResources: []string{kloakd.ResourceImages}})
ext, err := client.Kolektr.Extract(ctx, url, &kloakd.ExtractOptions{IncludeResources: []string{kloakd.ResourceStylesheets}})
```

The estimate also says how much data the job should use and what that is
of your allowance:

| Field | Meaning |
|---|---|
| `Data.TotalMB` | `Low`, `Typical`, `High` MB for the job (`EstGB` is `Typical / 1000`) |
| `Data.PerPageMB` | `Typical` and `High` MB per page |
| `Data.TotalMBAllResources`, `Data.SavingMB` | the total with every extra loaded, and what leaving them out saves |
| `Data.ByCategoryMBPerPage`, `Data.SavingByCategoryMB` | the same per category (`images`, `fonts`, ...) |
| `Data.Source` | `site_profile` (measured pages of the host), `root_page` or `typical` |
| `ShareOfRemaining` | `Typical` and `High` share (0–1) of the remaining allowance; nil when unknown |
| `ConsentRequired`, `Risks` | whether the user must accept the estimate, and why it may cost more |
| `SuggestedMaxDataMB` | a data limit for the job (`Data.TotalMB.High`, rounded up) |
| `EstimateID` | the estimate's token, valid 30 minutes |

`MaxDataMB` caps the data a job may use. At the limit no new page starts,
the pages in flight finish, and the job ends partial with `PartialReason`
`"data_limit"` (`kloakd.PartialReasonDataLimit`); continue it with a higher
`ContinueOptions.MaxDataMB`. Without `MaxDataMB` there is no per-job limit.
Status results have `DataUsedMB`, `MaxDataMB` and `IncludeResources`.

Send the estimate's `EstimateID` and `CostAcknowledged: true` once the user
has accepted it. A dashboard session whose estimate has `ConsentRequired` is
refused without them (409, `*kloakd.CostAcknowledgementRequiredError`). API
keys are not refused: a program has no one to show the estimate to, so the
check is yours. The API records the acknowledgement with the job.

```go
est, err := client.Webgrph.EstimateCrawl(ctx, url, &kloakd.CrawlEstimateOptions{MaxPages: 200})
if err != nil {
    return err
}
opts := &kloakd.CrawlOptions{MaxPages: est.MaxPages, EstimateID: est.EstimateID}
if est.SuggestedMaxDataMB != nil {
    opts.MaxDataMB = *est.SuggestedMaxDataMB
}
if est.ConsentRequired {
    // show est.Data, est.ShareOfRemaining and est.Risks, and ask
    opts.CostAcknowledged = true
}
started, err := client.Webgrph.StartCrawl(ctx, url, opts)
```

#### Map the site first

`MapSite` lists a site's URLs by branch (from robots.txt, the sitemaps and
the start page's links; no other page is fetched). It is metered like a
crawl and needs the same plan. Then crawl only the branches you want with
`IncludePaths`, or exactly the pages you want with `URLs` (same registrable
domain, capped at `MaxPages`; links are not followed):

```go
m, err := client.Webgrph.MapSite(ctx, url, &kloakd.MapSiteOptions{MaxURLs: 5000})
// m.Source: sitemap, links or both; m.TotalURLs, m.Truncated, m.DataUsedMB
for _, b := range m.Branches { // up to 3 levels; b.Children, b.SampleURLs
    fmt.Println(b.Path, b.URLCount)
}
job, err := client.Webgrph.StartCrawlExtract(ctx, url, &kloakd.CrawlExtractOptions{IncludePaths: []string{"/products/"}})
// Try one page first
job, err = client.Webgrph.StartCrawlExtract(ctx, url, &kloakd.CrawlExtractOptions{URLs: []string{url}})
```

Both survive `ContinueCrawl` and a crawl's handoff to its next part.

#### Held crawls

When the organization's quota runs out, the API pauses a running crawl: its
status becomes `held_quota`. This is a pause, not a failure. `Crawl` and
`WaitForCrawl` stop waiting and return, without an error, a result with
`Status` `"held_quota"`, `Held` true, `Success` false, `Error` nil, `Message`
with the API's text, and no pages.

The crawl resumes by itself, on the same crawl id, when quota returns (an
upgrade, a top-up or the next billing period). Call `WaitForCrawl` with that
id again later. A crawl held for 30 days ends as `failed` with `ErrorCode`
`"held_quota_expired"`.

```go
crawl, err := client.Webgrph.Crawl(ctx, url, nil)
if err != nil {
    return err
}
if crawl.Held {
    fmt.Println(*crawl.Message)
    // later, with the same id:
    crawl, err = client.Webgrph.WaitForCrawl(ctx, crawl.CrawlID, nil)
}
```

`CrawlAll` returns only the pages: for a held crawl (as for a failed or
cancelled one) that is no pages and no error, so use `Crawl` when you need
to tell them apart. `client.Crawl` returns a `SiteCrawlResult` with `Held`
true, `Status`, `Message` and `CrawlID`, and fetches no page. The crawl's
event stream (`CrawlStream`, `CrawlEvents`) ends when the crawl is held.

#### What a crawl did, and continuing it

A crawl can end `completed` without having fetched every page it found.
The result says what happened:

| Field | Meaning |
|---|---|
| `IsPartial` | true: the crawl stopped before asking for every page it found |
| `PartialReason` | `time_budget`, `max_pages`, `error` or `data_limit` |
| `PagesDiscovered`, `PagesFetched`, `PagesUnfetched` | pages found, pages fetched, pages asked for and not obtained |
| `Resumable` | true: `ContinueCrawl` can fetch the rest |
| `ErrorCode` | the API's code for a failed crawl |

The counts and `IsPartial` are nil until the crawl has reported them. Each
`PageNode` has `FetchStatus` and `FetchError` when the API sends them.

`ContinueCrawl` is only for a crawl that has ended and whose result has
`Resumable` true (it stopped at its time budget). The crawl keeps its id;
wait for it again. For any other crawl the API answers 409, returned as an
`*kloakd.ApiError`.

```go
if crawl.Resumable {
    if _, err := client.Webgrph.ContinueCrawl(ctx, crawl.CrawlID); err != nil {
        return err
    }
    crawl, err = client.Webgrph.WaitForCrawl(ctx, crawl.CrawlID, nil)
}
```

`ContinueCrawl` also takes a `*kloakd.ContinueOptions` to raise
`MaxPages` or `MaxDepth`; without one it sends no body, as before. The API
clamps the values to your plan and only raises them (a lower value is a 422
with `Code` `"continue_cannot_lower"`). A crawl that stopped at `max_pages`
can be continued this way with a larger `MaxPages`. Estimate first with
`EstimateCrawl` to see what the larger crawl will take.

```go
_, err = client.Webgrph.ContinueCrawl(ctx, crawl.CrawlID, &kloakd.ContinueOptions{MaxPages: 500})

// A crawl-extract job: continues the crawl, then extracts the new pages
cont, err := client.Webgrph.ContinueCrawlExtract(ctx, job.JobID, &kloakd.ContinueOptions{MaxPages: 500})
// cont.MaxPages, cont.MaxDepth (the new limits), cont.Links, and
// cont.TimeBudgetS, cont.ElapsedS, cont.MaxDataMB when the API sends them
done, err = client.Webgrph.WaitForCrawlExtract(ctx, job.JobID, nil)
```

The API answers a crawl-extract continue with 202. A job that cannot be
continued is an `*kloakd.ApiError` whose `Code` says why: 409
`continue_needs_more_pages` (it stopped at `max_pages`: give a larger
`MaxPages`), `continue_needs_more_data` (it stopped at its data limit: give
a larger `MaxDataMB`), `not_continuable` or `already_continuing`, and 422
`continue_cannot_lower` for a lowered value.

### Crawl, extract and download in one job

One job crawls a site, extracts every page and keeps the rows for download.
It needs a plan with Kolektr, and a live key (a test key is refused).

```go
job, err := client.Webgrph.StartCrawlExtract(ctx, url, &kloakd.CrawlExtractOptions{
    MaxPages: 200,
    Extract:  &kloakd.CrawlExtractSpec{Fields: []string{"title", "price"}},
})
done, err := client.Webgrph.WaitForCrawlExtract(ctx, job.JobID, nil)
fmt.Println(done.Status, done.Progress.Items, done.Shapes)

// Rows, 100 a page by default (1-1000), following NextCursor
rows, err := client.Webgrph.AllCrawlExtractResults(ctx, job.JobID,
    &kloakd.CrawlExtractResultsOptions{Kind: "item"})

// The whole set as a file (json, ndjson or csv), streamed to disk
saved, err := client.Webgrph.DownloadCrawlExtract(ctx, job.JobID, "rows.csv",
    &kloakd.CrawlExtractExportOptions{Format: kloakd.ExportCSV})
fmt.Println(saved.Bytes, saved.JobStatus)

// Or as a stream
dl, err := client.Webgrph.ExportCrawlExtract(ctx, job.JobID, nil)
defer dl.Body.Close()
```

`CrawlExtract` starts the job and waits for it: a failed job is an
`*kloakd.ApiError` with `Code` `"job_failed"`, a cancelled one is returned.
`ListCrawlExtractPages` lists each page with its status and method;
`CancelCrawlExtract` stops a job (409 once it has ended).

The job's status has a `Crawl` object: what the job's crawl did (`Status`,
`IsPartial`, `PartialReason`, `PagesDiscovered`, `PagesFetched`,
`PagesUnfetched`, `Cancelled`, `RootUnfetched`, `Error`, `ErrorCode`). A
completed job whose crawl is partial holds the rows of the pages that crawl
fetched, not of the whole site.

A crawl-extract job is not itself held, but its crawl can be (see "Held
crawls"). `WaitForCrawlExtract` and `CrawlExtract` then stop waiting and
return the unfinished job, without an error, with `Held` true and
`Crawl.Status` `"held_quota"`. The crawl resumes by itself when quota
returns and the job goes on under the same id; call `WaitForCrawlExtract`
again later.

```go
done, err := client.Webgrph.WaitForCrawlExtract(ctx, job.JobID, nil)
if err == nil && done.Held {
    // not finished: wait again later with the same job id
}
```

#### Export headers

Exports are not bound by `Timeout`; `ctx` ends them. A crawl-extract export
(`ExportCrawlExtract`, `DownloadCrawlExtract`) carries two things read from
the response headers:

- `JobStatus` (`X-Job-Status`): the job's status when the export started.
  An export of a job that is still running, or that failed, holds the rows
  written so far.
- `Crawl` (the `X-Crawl-*` headers): `Status`, `IsPartial`, `PartialReason`,
  `PagesDiscovered`, `PagesFetched`, `PagesUnfetched`, `Cancelled`,
  `RootUnfetched`. Each is a pointer and is nil when the API left its header
  out (the crawl has not reported that value). `Crawl` itself is nil when
  the answer has no `X-Crawl-*` header.

```go
saved, err := client.Webgrph.DownloadCrawlExtract(ctx, job.JobID, "rows.csv",
    &kloakd.CrawlExtractExportOptions{Format: kloakd.ExportCSV})
if saved.Crawl != nil && saved.Crawl.IsPartial != nil && *saved.Crawl.IsPartial {
    fmt.Println("rows of a partial crawl:", *saved.Crawl.PartialReason)
}
```

`client.ExportBatchJob(ctx, batchJobID, format)` and
`client.DownloadBatchJob(ctx, batchJobID, path, format)` download a batch
job's results in the same formats. The batch export sends neither
`X-Job-Status` nor `X-Crawl-*`: `JobStatus` is `""` and `Crawl` is nil.

### Fetched pages (artifacts)

A fetch's stored page can be read back by its artifact id:

```go
a, err := client.GetArtifact(ctx, artifactID)
// a.Type: kloakd.ArtifactFetchedContent or kloakd.ArtifactDegradedFetchedContent
// a.URL, a.FinalURL, a.StatusCode, a.Verified, a.SizeBytes, a.ContentType, a.CreatedAt, a.ContentURL
dl, err := client.DownloadArtifact(ctx, artifactID) // the stored HTML, streamed
defer dl.Body.Close()                               // dl.Filename: "<host>-<id8>.html"
saved, err := client.SaveArtifact(ctx, artifactID, "page.html")
```

`FinalURL` and `StatusCode` are nil when the fetch did not record them. The
content is the raw HTML (`text/html; charset=utf-8`), sent as an attachment.
Only your organisation's fetched-content artifacts are served: an unknown
id, another organisation's, a session or cookie artifact, or one with no
HTML is a 404 `ApiError` ("Artifact not found"); the wrong organisation is a
403 `ForbiddenError`; an id that is not a UUID is a 422 `ApiError`. The
content is the site's own HTML: do not render it with scripts enabled.

### Batch jobs

A batch extracts a list of URLs, one item per URL, and holds one work slot
until it ends. It needs a live key (a test key is refused with 403).

`EntityType` and `Fields` ask the AI extractor for items of that kind: it
decides the field names itself, and may not use yours. For exact fields,
give CSS selectors instead:
`ExtractionConfig: map[string]interface{}{"selectors": map[string]interface{}{"title": "h1"}}`.

```go
batch, err := client.CreateBatchJob(ctx,
    []string{"https://shop.example/p/1", "https://shop.example/p/2"},
    &kloakd.BatchJobOptions{EntityType: "products", Fields: []string{"name", "price"}})

_, err = client.PauseBatchJob(ctx, batch.ID)    // items already running finish; the rest wait
_, err = client.ResumeBatchJob(ctx, batch.ID)   // the waiting items are queued again, each once
state, err := client.GetBatchJob(ctx, batch.ID) // Status, TotalItems, CompletedItems, Message

page, err := client.GetBatchJobResults(ctx, batch.ID, &kloakd.BatchJobResultsOptions{Limit: 100})
for _, item := range page.Results {
    fmt.Println(item.JobID, item.Status, item.ExtractedData)
}

_, err = client.CancelBatchJob(ctx, batch.ID) // items not yet ended are cancelled; finished ones keep their results
```

- `Status` is `pending`, `running`, `paused`, `held_quota`, `completed`,
  `failed` or `cancelled`. Only a running batch can be paused, only a
  paused one resumed, and a batch that has completed or failed cannot be
  cancelled: the API answers 409 and the SDK returns an `*ApiError` with
  `Code` `invalid_batch_transition` (the message names the batch's status).
- Repeating a call is not an error: pausing a paused batch, resuming a
  running one and cancelling a cancelled one answer the batch as it is.
- `ResumeBatchJob` can return a 503 `*ApiError` with `Code`
  `dispatch_failed`: the items could not be queued and the batch is paused
  again, so call it again. `CreateBatchJob` returns the same when the batch
  could not be queued; nothing was started. Neither is retried by the SDK.
- Creating or resuming over the plan's running batches returns a
  `*ConcurrencyLimitError`; more URLs than the plan's limit is a 413
  `*ApiError` with `Code` `batch_too_large`.
- `ListBatchJobs(ctx, &kloakd.ListBatchJobsOptions{Page: 1, PageSize: 20})`
  lists the organisation's batches, newest first. `ExportBatchJob` and
  `DownloadBatchJob` (above) give the rows as a file.

### Unified scrape

`client.UnifiedScrape(ctx, url, opts)` lets the API choose how to scrape a
URL: level 1 (direct extraction) or level 2 (the Strategy Engine),
escalating when the first fails. It needs a live key whose plan has Kolektr
and Nexus (403 `test_key_not_allowed` or `module_not_entitled` otherwise).

```go
scrape, err := client.UnifiedScrape(ctx, "https://shop.example/list", &kloakd.UnifiedScrapeOptions{
    Prompt: "product names and prices",
    Mode:   "auto", // or "level1", "level2"
    Schema: map[string]string{"name": "product name", "price": "price"},
})
if scrape.AuthRequired {
    // The URL is behind a login: nothing was scraped. scrape.DiscoveryID names the auth-chain discovery.
} else if scrape.Status == "failed" {
    // The scrape failed. Success is still true and there is no error text;
    // JobID names no stored job (GetUnifiedScrape would be a 404).
} else {
    job, err := client.GetUnifiedScrape(ctx, scrape.JobID) // Status, Level, Progress, Result, EscalationPath
}
```

Check `Status`: when the scrape fails the API still answers with `Success`
true and `Status` `"failed"`, without the error text, and that answer's
`JobID` names no stored job, so `GetUnifiedScrape` on it is a 404.

Options: `Prompt`, `Mode`, `Schema`, `Options`, `Context`, `Constraints`,
`SessionArtifactID` (a login session), and `PollInterval` / `PollTimeout`
for a request the API hands off (202), which is followed like every other
long request.

### `client.Crawl` — discover, fetch and extract in one call

```go
site, err := client.Crawl(ctx, url, &kloakd.CrawlOrchestratorOptions{
    ExtractSchema: map[string]string{"title": "css:h1"},
})
fmt.Println(site.Success, site.PagesFetched, site.PagesFailed)

// One record per repeated item on each page (CrawlPage.Records)
site, err = client.Crawl(ctx, url, &kloakd.CrawlOrchestratorOptions{
    ExtractItemSelector: "article.product_pod",
    ExtractSchema:       map[string]string{"title": "css:h3 a", "price": "css:.price_color"},
})
```

A page that fails is recorded on the result; billing, entitlement,
authentication and rate-limit errors stop the crawl and are returned. When
the discovery crawl is held for quota, the result has `Held` true and no
pages (see "Held crawls").

### `client.Skanyr` — Site Knowledge

```go
site, err := client.Skanyr.CreateSiteFromCrawl(ctx, crawl.CrawlID)
siteID := site["site_id"].(string)
sync, err := client.Skanyr.Sync(ctx, siteID, &kloakd.SyncOptions{Policy: "incremental"})
_, err = client.Skanyr.UpdateSite(ctx, siteID, "conditional") // default sync policy
hits, err := client.Skanyr.Search(ctx, "pricing", &kloakd.SearchOptions{SiteID: siteID})

resources, err := client.Skanyr.SiteResources(ctx, siteID, &kloakd.ResourceListOptions{Limit: 100})
techs, err := client.Skanyr.GetTechnologies(ctx, siteID)
graph, err := client.Skanyr.GetGraph(ctx, siteID, nil)
diff, err := client.Skanyr.Diff(ctx, siteID, "", "")
zip, err := client.Skanyr.ExportSite(ctx, siteID, nil) // ZIP bytes
```

Sync policies are `full`, `incremental`, `conditional` and `head_first`.

Detected APIs, the reader view and discovery sessions are on `client.Webgrph`.

### `client.Nexus` — Strategy Engine

```go
page, _       := client.Evadr.Fetch(ctx, url, nil)
perception, _ := client.Nexus.Analyze(ctx, url, *page.HTML, nil)
strategy, _   := client.Nexus.Synthesize(ctx, url, *page.HTML, "product prices")
verified, _   := client.Nexus.Verify(ctx, strategy.StrategyID)
fmt.Println(verified.Verified, verified.SafetyChecks)
```

The API has no execute route, and its knowledge route is not part of the
public API; the SDK has neither.

### `client.Parlyr` — Conversational NLP

```go
parse, err := client.Parlyr.Parse(ctx, "scrape example.com", nil)

// Blocking chat: collects the turn's events until "end"
turn, err := client.Parlyr.Chat(ctx, sessionID, "scrape example.com")
fmt.Println(turn.Response)       // the text and clarification content
fmt.Println(turn.Interpretation) // url, entity, fields, summary, ...
for _, r := range turn.Results {
    fmt.Println(r["count"], r["items"])
}
if !turn.OK {
    fmt.Println(*turn.Errors[0].Content) // error events are collected, not returned
}

// SSE streaming: thinking, interpretation, progress, results, error,
// warning, auth_required, mfa_required, clarification, export_ready, text
ch, err := client.Parlyr.ChatStream(ctx, sessionID, message)
for event := range ch {
    fmt.Println(event.Type, event.Content, event.Data)
}
```

### `client.Fetchyr` — RPA & Authentication

```go
_, err := client.Fetchyr.StoreCredentials(ctx, "my-login", map[string]interface{}{"username": "u", "password": "p"})
session, err := client.Fetchyr.Authenticate(ctx, "my-login", loginURL)
page, err    := client.Evadr.Fetch(ctx, protectedURL, &kloakd.FetchOptions{SessionArtifactID: *session.ArtifactID})

// A fetch that meets a login page reports it and starts an auth-chain discovery
if page.AuthRequired {
    status, _ := client.Fetchyr.GetAuthChainStatus(ctx, *page.DiscoveryID)
    _, _ = client.Fetchyr.ResumeAuthChainCredentials(ctx, *page.DiscoveryID, "user", "password", false)
    _, _ = client.Fetchyr.ResumeAuthChainMFA(ctx, *page.DiscoveryID, "123456")
    fmt.Println(status)
}
```

#### Login sessions: your own account

`StartLoginSession` logs in to a site with your own account
(`POST fetchyr/login-sessions`). There are two ways:

- `Method: "interactive"` (the default): KLOAKD opens the site's login in a
  browser. The answer (202) has `Status` `"waiting_for_login"` and a
  `DiscoveryID`; supply the credentials, and an MFA code if asked, with
  `ResumeAuthChainCredentials` and `ResumeAuthChainMFA`.
- `Method: "cookies"`: use a session you already have in your own browser.
  Send its cookies for the site and that browser's user agent (required).
  The answer (201) has `Status` `"ready"` and the `SessionArtifactID`;
  `CookiesKept` and `CookiesDropped` say which cookies were used.

Only the options you set are sent. A request the API refuses is a 422
`*kloakd.ApiError`.

```go
login, err := client.Fetchyr.StartLoginSession(ctx, "https://shop.example/account",
    &kloakd.LoginSessionOptions{
        Method:    "cookies",
        Cookies:   []kloakd.LoginCookie{{Name: "sid", Value: sid, Domain: ".shop.example"}},
        UserAgent: browserUserAgent,
        Country:   "KE",
    })
page, err := client.Evadr.Fetch(ctx, protectedURL,
    &kloakd.FetchOptions{SessionArtifactID: *login.SessionArtifactID})

// The session's state: active, paused (PauseReason, PauseMessage), EXPIRED or INVALIDATED
state, err := client.Fetchyr.GetSession(ctx, *login.SessionArtifactID)
if state.Status == "paused" {
    state, err = client.Fetchyr.ResumeSession(ctx, state.ArtifactID)
}
```

A paused session has `PauseReason` `logged_out`, `rate_limited` or
`challenged`, and a `PauseMessage`. `ResumeSession` puts a paused session back to use; for a session that is not
paused, or that the site logged out (log in again), the API answers 409.
`ListSessions` and `TerminateSession` list and end sessions.

When an extraction meets a login page, `ExtractionResult.AuthRequired` is
true and `LoginOptions` says how to log in with your own account.

### `client.Kolektr` — Data Extraction

```go
data, err := client.Kolektr.Extract(ctx, url, &kloakd.ExtractOptions{
    SchemaSpec: map[string]interface{}{"title": "css:h1", "price": "css:.price"},
})

// The explicit field list
data, err = client.Kolektr.Extract(ctx, url, &kloakd.ExtractOptions{
    Fields: []kloakd.SchemaField{{Name: "image", Selector: "img", Attribute: "src"}},
})

// A list page: one record per repeated item. Each field's selector is read
// inside the item: the first match (every match for Type "list"), its text
// or Attribute; no match is nil; a field without Selector reads the item.
books, err := client.Kolektr.Extract(ctx, "https://books.toscrape.com", &kloakd.ExtractOptions{
    ItemSelector: "article.product_pod",
    Fields: []kloakd.SchemaField{
        {Name: "title", Selector: "h3 a", Attribute: "title"},
        {Name: "price", Selector: ".price_color"},
        {Name: "rating", Selector: "p.star-rating", Attribute: "class"},
    },
})
fmt.Println(books.TotalRecords) // 20 records, one per book

// The shorthand takes the item selector under "item_selector"
books, err = client.Kolektr.Extract(ctx, "https://books.toscrape.com", &kloakd.ExtractOptions{
    SchemaSpec: map[string]interface{}{
        "item_selector": "article.product_pod",
        "title":         "css:h3 a",
        "price":         "css:.price_color",
    },
})

// From raw HTML (ExtractHTMLOptions takes ItemSelector too)
data, err = client.Kolektr.ExtractHTML(ctx, html, url, nil)

// Lists take paging options
jobs, err := client.Kolektr.ListJobs(ctx, &kloakd.ListJobsOptions{Page: 1, Limit: 50, StatusFilter: "completed"})
```

### `client.Browser` — Browser sessions and KloakdPage (0.9.0)

A browser session is a real browser on Kloakd's crawlers, through a residential exit, that you drive one step at a time. `client.Browser.Page` opens one and gives it the common calls of a Playwright `Page`:

```go
page, err := client.Browser.Page(ctx, &kloakd.BrowserOpenOptions{StartURL: "https://example.com", Country: "US"})
if err != nil {
    log.Fatal(err)
}
defer page.Close(ctx)

_ = page.Fill(ctx, "input[name=q]", "oolong") // Playwright selectors: CSS, text=, xpath=, role=
_ = page.Click(ctx, "text=Search")
_ = page.Press(ctx, "input[name=q]", "Enter")
_, _ = page.SelectOption(ctx, "select#size", "Large")
fmt.Println(page.Title(), page.URL())
_, _ = page.Screenshot(ctx, "shot.png")
text, _ := page.Text(ctx) // the page as Markdown
_ = page.Click(ctx, kloakd.Ref(4)) // element 4 of the last look (page.Look)
```

Each call is one Kloakd step: Kloakd's own browser does the work, so the page sees none of the commands bot checks detect in a client's own DevTools (CDP) connection. A step that pays or deletes returns `*ApprovalRequiredError` until a person approves it in the dashboard (Browser sessions); send it again with `client.Browser.Step(ctx, page.SessionID, "click", map[string]interface{}{"selector": ..., "approval_id": e.ApprovalID})`. A step that cannot be done returns `*BrowserStepError` (`Page` is the look after it).

`client.Browser.Open`, `Get`, `Step` and `Close` are the raw routes. `BrowserOpenOptions{CDP: true}` also gives a `connect_url` for your own Playwright, Puppeteer, Stagehand or Browser Use client, and `CDPProtected: true` holds back the commands bot checks detect.

## Error Handling

```go
import "errors"

result, err := client.Evadr.Fetch(ctx, url, nil)
if err != nil {
    var rlErr *kloakd.RateLimitError
    var quotaErr *kloakd.QuotaExceededError
    var payErr *kloakd.PaymentRequiredError
    var authErr *kloakd.AuthenticationError
    var concErr *kloakd.ConcurrencyLimitError
    switch {
    case errors.As(err, &quotaErr):
        log.Printf("GB used up (%.1f of %.1f): buy a top-up", quotaErr.GBUsed, quotaErr.GBLimit)
    case errors.As(err, &payErr):
        log.Printf("payment failed: update it at %s", payErr.UpgradeURL)
    case errors.As(err, &rlErr) && rlErr.QuotaExhausted:
        log.Printf("playground quota used (%d/%d): %s", rlErr.QuotaUsed, rlErr.QuotaLimit, rlErr.UpgradeURL)
    case errors.As(err, &rlErr):
        time.Sleep(time.Duration(rlErr.RetryAfter) * time.Second)
    case errors.As(err, &concErr):
        log.Printf("all %d work slots in use (%d crawls, %d requests); try again when one finishes",
            concErr.ConcurrentLimit, concErr.ActiveCrawls, concErr.ActiveRequests)
    case errors.As(err, &authErr):
        log.Fatal("invalid API key")
    default:
        log.Printf("error: %v", err)
    }
}
```

**Error types:** `KloakdError` (with `Code`, the API's error word), `AuthenticationError` (401), `PaymentRequiredError` (402), `NotEntitledError` (403 `not_entitled` / `tier_access_denied`, with `Module`, `Feature`, `CurrentTier`, `RequiredTier`), `ForbiddenError` (any other 403; `errors.As` with a `*ForbiddenError` also matches a `NotEntitledError`), `ConcurrencyLimitError` (409 `concurrent_limit`, with `Tier`, `ConcurrentLimit`, `ActiveCrawls`, `ActiveRequests`; not retried), `CostAcknowledgementRequiredError` (409 `cost_acknowledgement_required`: start with the estimate's `EstimateID` and `CostAcknowledged`; not retried), `QuotaExceededError` (429 `gb_exhausted`), `RateLimitError` (429; `QuotaExhausted` for the playground quota), `UpstreamError` (502), `BillingUnavailableError` (503 `billing_unavailable`), `RobotsDisallowedError` (409 `ROBOTS_DISALLOWED`, with `Reason`, `Host`, `Rule`, `URL`, `RedirectedFrom`, `TermsVersion`, `AcknowledgeField`; see [robots.txt](#robotstxt); not retried), `RobotsCheckUnavailableError` (503 `ROBOTS_CHECK_UNAVAILABLE`, with `Reason`, `Host`, `RetryAfter`), `RobotsExitsRefusedError` (the same 503 with reason `exits_refused`; not retried), `CrawlerTaskNotRunError` (503 `crawler_task_not_run` from `Fetchyr.Authenticate`, `DetectForms` or `FillForm`: the task did not run to its end on a crawler; `Reason` is `no_crawler_free`, `episode_overran`, `episode_task_failed` or `not_run`, `Message` the API's text; `errors.As` with an `*ApiError` also matches it; not retried), `ApiError` (other 4xx/5xx; `JobID` on `job_failed` / `job_timeout` / `crawl_timeout`; `Code` holds the API's error code, for example 409 `invalid_batch_transition` and 503 `dispatch_failed` on the batch calls). A body that is not JSON becomes the message; a 422's `detail[]` is kept as `field: message; ...`.

## robots.txt

KLOAKD reads a site's robots.txt before it fetches a page, on every route
that fetches a site. When the file disallows the page, or cannot be read
(a 5xx, a timeout, a dropped connection), the call stops with HTTP 409
`ROBOTS_DISALLOWED`, returned as `*kloakd.RobotsDisallowedError`, and
nothing is fetched. A missing robots.txt (404) allows everything.

| Field | Meaning |
|---|---|
| `Reason` | `"disallowed"` (a rule forbids the page) or `"unreadable"` (the file could not be read) |
| `Host` | the host to acknowledge, e.g. `www.reddit.com` |
| `Rule` | the rule that stopped it, e.g. `Disallow: /` |
| `URL`, `RedirectedFrom` | the page stopped, and the URL asked for when the stop was where it redirected |
| `TermsVersion` | the Terms an acknowledgement is recorded under |
| `AcknowledgeField` | `robots_acknowledged_hosts` |

To go past a stop, call again with the host in `RobotsAcknowledgedHosts`
(sent as `robots_acknowledged_hosts`). By naming a host you confirm that
you have the right to access its content despite its robots.txt, and you
accept responsibility for doing so under the Terms. KLOAKD records each
acknowledgement (who, the organisation, the host, when, the reason shown,
the Terms version). It counts for that request and those exact hosts only:
nothing is remembered, so the next call is stopped again unless it names the
host too. Bare host names only (as `Host` gives them), at most 50 a request;
anything else is a 422. The SDK never acknowledges a stop by itself and does
not retry one.

```go
res, err := client.Evadr.Fetch(ctx, "https://www.reddit.com/r/Python/", nil)
var stop *kloakd.RobotsDisallowedError
if errors.As(err, &stop) {
    log.Printf("%s robots.txt (%s): %s", stop.Host, stop.Reason, stop.Rule)
    // Only once you (or your user) have confirmed the right to access it:
    res, err = client.Evadr.Fetch(ctx, "https://www.reddit.com/r/Python/",
        &kloakd.FetchOptions{RobotsAcknowledgedHosts: []string{stop.Host}})
}
```

`RobotsAcknowledgedHosts` is on `FetchOptions`, `FetchAsyncOptions`,
`FetchStreamOptions`, `ScanOptions` and `ProfileOptions` (`Evadr.Scan` and
`Evadr.Profile` take them as an optional last argument), `ExtractOptions`,
`ExtractAllAPIDataOptions` (sent as a query parameter), `CrawlOptions`,
`CrawlStreamOptions`, `CrawlEstimateOptions`, `CrawlExtractEstimateOptions`,
`CrawlExtractOptions`, `ContinueOptions`, `MapSiteOptions`,
`ReaderViewOptions`, `SyncOptions`, `ChatOptions` (`Parlyr.Chat` and
`ChatStream`, optional last argument), `UnifiedScrapeOptions`,
`BatchJobOptions` and `CrawlOrchestratorOptions` (`client.Crawl`: the
discovery crawl and each page's fetch and extraction). A batch is not
refused with a 409: an item that robots.txt stops fails with
`ROBOTS_DISALLOWED` in its error.

Two answers are not stops, and there is nothing to acknowledge:

- 503 `ROBOTS_CHECK_UNAVAILABLE` (`*kloakd.RobotsCheckUnavailableError`,
  with `Host`, `Reason`, `RetryAfter`): KLOAKD could not read the file for
  reasons of its own capacity. The SDK retries it after `RetryAfter`
  seconds, like `billing_unavailable`.
- 503 `ROBOTS_CHECK_UNAVAILABLE` with reason `exits_refused`
  (`*kloakd.RobotsExitsRefusedError`): every one of KLOAKD's network exits
  refused to connect to the site, so its robots.txt could not be read. Not
  the site's answer, and acknowledging does not help. Not retried.
  `errors.As` with a `*RobotsCheckUnavailableError` also matches it, so test
  for `*RobotsExitsRefusedError` first.

## Concurrency (work slots)

Every metered call holds one of the organisation's work slots while it runs; a crawl or batch that is running or queued holds one too. The plan sets how many run at once: Free 2, Starter 5, Pro 10, Pro+ 20, Developer 50, Enterprise 100. A call made when every slot is in use is refused with 409 `concurrent_limit` (`ConcurrencyLimitError`: `ActiveCrawls` are the crawls and batches, `ActiveRequests` the other calls in flight). The SDK does not retry it; keep your own concurrency at or below the plan's limit, or try again when a call finishes.

## Retry Policy

- 5xx answers (500, 502, 503, 504) and network errors: retried for `GET`, `HEAD` and `DELETE` only; a `POST`, `PUT` or `PATCH` may already have done its work, so it is not sent again
- 429 `rate_limited`: retried on any method, waiting for the `Retry-After` header, else `retry_after`, else `reset_at`
- 503 `billing_unavailable`: retried on any method (the request was not started)
- 503 `ROBOTS_CHECK_UNAVAILABLE`: retried on any method after `Retry-After` (else `retry_after_s`), except reason `exits_refused` (every exit refused the site), which is not retried
- Not retried: 4xx other than the above (including 409 `concurrent_limit` and 409 `ROBOTS_DISALLOWED`), 429 `gb_exhausted` and the playground quota (429 with `retry_after` 0 and no reset; waiting does not clear either)
- Backoff without a hint: `1s × 2^attempt`, capped at 60 s
- Default max retries: 3 (override via `Config.MaxRetries`; negative for none)
- `Config.Timeout` applies to each attempt

## Running the Quickstart

```bash
export KLOAKD_API_KEY=sk-live-...
export KLOAKD_ORG_ID=your-org-uuid
go run ./examples/quickstart/main.go
```

## Running Tests

```bash
go vet ./...
go test ./...
```

## License

MIT
