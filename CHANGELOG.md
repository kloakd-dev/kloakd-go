# Changelog

All notable changes to the KLOAKD Go SDK are documented here.

## [0.9.0] — Unreleased

### Added
- `Client.Browser`: browser sessions (`Open`, `Get`, `Step`, `Close`;
  kobe-scraper `api/v1/browser_sessions.py`). `Open` waits for a browser
  still starting and keeps the `connect_url` of a `CDP: true` session.
- `Client.Browser.Page(ctx, opts)` returns a `*KloakdPage` with the common
  calls of a Playwright `Page`: `Goto`, `Click`, `Fill`, `Type`, `Press`,
  `SelectOption`, `Scroll`, `WaitForTimeout`, `GoBack`, `Reload`, `Title`,
  `URL`, `Text`, `Screenshot`, `Observe`, `Keyboard.Press`, `Close`.
  Selectors are Playwright selectors, sent as the step's `selector` (needs
  the API of 17 Dec 2026 or later); `kloakd.Ref(n)` is element `n` of the
  last look.
- `*BrowserStepError` (a step that could not be done) and
  `*ApprovalRequiredError` (a step that pays or deletes waits for a person;
  `ApprovalID`).
- `testdata/routes.tsv`: the four browser-session routes.

## [0.8.1] — 2026-12-10

From the end-to-end test against the live API of 10 December 2026.

### Added
- `Client.WhoAmI(ctx)` (`GET /api/v1/auth/whoami`): the organisation the
  key acts for (`*WhoAmI`: `OrganizationID`, `OrganizationSlug`,
  `OrganizationName`, `PlanTier`, `EntitledModules`, `Credential`, `Raw`).
- `Client.Usage(ctx)` (`GET activity/usage`): the billing period's data use
  (`*Usage`: `GBUsed`, `GBLimit`, `GBRemaining`, `GBPct`,
  `TopupGBRemaining`, `Allowed`, `Reason`, `ByKindBytes`, `Periods`, `Raw`).
- `NewFromAPIKey(ctx, cfg)`: a client for the key's organisation, asked of
  whoami, so `OrganizationID` is not needed; `Client.OrganizationID()`
  names it. The whoami request is sent without `X-Kloakd-Organization`.

### Fixed
- README: `TotalPages` counts every page the crawl found, fetched or not.
- README: batch `Fields` are a request to the AI extractor, which names
  the fields itself; exact fields need `ExtractionConfig` selectors.

## [0.8.0] — 2026-12-09

### Changed: a refused poll_url is a typed error (GAP-SEC-37)

- A 202's `poll_url` that is not on the base URL's scheme and host (or
  cannot be parsed) is now a `*PollURLRefusedError` (`Code`
  `"poll_url_refused"`, `PollURL`, `AllowedOrigin`) instead of a plain
  error; the message still says "not on the API host". It was already
  refused before any request; the host comparison now ignores case.

### Fetchyr's 503 when no crawler ran the task (29 November 2026; GAP-SDK-34)

For kobe-scraper f947fdc9 and later (`modules/fetchyr/router.py`
`_not_run`, GAP-R1W-453).

#### Added
- `CrawlerTaskNotRunError` (and `CrawlerTaskNotRunCode`): 503
  `crawler_task_not_run` from `Fetchyr.Authenticate`, `DetectForms` and
  `FillForm` when the task did not run to its end on a crawler. `Reason`
  is the API's `detail.reason` (`no_crawler_free`, `episode_overran`,
  `episode_task_failed` or `not_run`) and `Message` its `detail.message`.
  It embeds `ApiError`, and `errors.As` with an `*ApiError` also matches
  it, so code that checked for `*ApiError` still does. Not retried (a
  `POST`). A 503 whose `detail` is a string is still an `*ApiError` with
  that text.

### Batch list by status, and crawl data notes (28 November 2026; GAP-SDK-32, GAP-SDK-33)

For kobe-scraper main fdc554a4 and later (`kernel/jobs_runs_router.py`
`list_batch_jobs`, `BatchJobCreate`; `modules/webgrph/module.py`,
`modules/webgrph/crawl_estimate.py`). `ROUTES.md` lists the routes.

#### Added
- `ListBatchJobsOptions.Status []string`: only batches in these states
  (`pending`, `running`, `paused`, `completed`, `failed`, `cancelled`,
  `held_quota`), sent as the repeated `status` query parameter; empty sends
  none. `Total` then counts the matching batches. A state the API does not
  know is an `*ApiError` (422). GAP-SDK-32.

#### Changed
- `CrawlResult.ResourceBytes` docs: the crawl's status also counts
  `outside_pages`, the crawl's requests that belong to no page (robots.txt,
  sitemaps, API probes); a `PageNode`'s own `ResourceBytes` never has it.
  The map is read whole, so the key was already passed through. GAP-SDK-33.
- `CrawlEstimateSite.ProbeError` docs: it says why the probe found less,
  for example that the sitemap could not be read within the probe's 12 s
  and no page of it was counted (which does not mean the site has none).
  GAP-SDK-33.

#### API changes seen through the SDK (no SDK code changed)
- `POST batch-jobs` checks its body: a body that is not an object, or
  `urls` that is not a list, is an `*ApiError` 422 with FastAPI's
  validation list in `detail` (kobe-scraper fdc554a4, `BatchJobCreate`,
  GAP-BATCH-12). An empty `urls` list is still 422 with the sentence
  `urls must be a non-empty list`.
- Evadr and Fetchyr answer an unexpected failure with a fixed text, never
  its cause (kobe-scraper `modules/evadr/router.py:319`,
  `modules/fetchyr/router.py:31`; GAP-SEC-63): a failed `Evadr.Fetch` is an
  `*UpstreamError` whose message is `Fetch failed`. A fetch that used up
  the organisation's data allowance while it ran is now a
  `*QuotaExceededError` (429 `gb_exhausted`), not a 502 whose text began
  `Fetch failed: gb_exhausted`.

### Crawl resource counts (28 November 2026; GAP-SDK-31)

For kobe-scraper main 3ea9db55 (`modules/webgrph/router.py:112-113`,
`:197-198`). `ROUTES.md` lists the routes.

- `CrawlResult.ResourceBytes` and `BlockedRequests`, and the same two on
  `PageNode` (`map[string]int`): bytes fetched and requests the extras
  setting blocked, by request category; nil when the API reports none.
- `ContinueCrawl` and `ContinueCrawlExtract` docs: pages an earlier part did
  not get are asked for again, and each attempt uses data.
- `ExtractOptions.Level` docs: with no level, a Level 1 run that falls short
  moves to Level 2 once, which uses more data.
- `ListJobs`, `ListContent`, `ListScrapers` docs: page sizes 1 to 100, page
  from 1 (the API answers 422 outside them).

For the robots.txt acknowledgement (GAP-DOC-35; the API's contract in
kobe-scraper `core/compliance/robots.py`, deployed 19 Nov 2026).

### Added
- `RobotsAcknowledgedHosts []string`, sent as `robots_acknowledged_hosts`
  only when set, on `FetchOptions`, `FetchAsyncOptions`,
  `FetchStreamOptions`, `ExtractOptions`, `ExtractAllAPIDataOptions` (query
  parameter, once per host), `CrawlOptions`, `CrawlStreamOptions`,
  `CrawlEstimateOptions`, `CrawlExtractEstimateOptions`,
  `CrawlExtractOptions`, `ContinueOptions`, `MapSiteOptions`,
  `ReaderViewOptions`, `SyncOptions`, `UnifiedScrapeOptions`,
  `BatchJobOptions` and `CrawlOrchestratorOptions`.
- `Evadr.Scan` and `Evadr.Profile` take an optional `*ScanOptions` /
  `*ProfileOptions`, and `Parlyr.Chat` / `ChatStream` an optional
  `*ChatOptions`, as a variadic last argument; existing calls compile and
  send the same body.
- `RobotsDisallowedError` (409 `ROBOTS_DISALLOWED`: `Reason`, `Host`,
  `Rule`, `URL`, `RedirectedFrom`, `TermsVersion`, `AcknowledgeField`; not
  retried), `RobotsCheckUnavailableError` (503 `ROBOTS_CHECK_UNAVAILABLE`;
  retried like `billing_unavailable`) and `RobotsExitsRefusedError` (the
  same 503 with reason `exits_refused`; not retried; `errors.As` also
  matches it as a `*RobotsCheckUnavailableError`). Constants
  `RobotsDisallowedCode`, `RobotsCheckUnavailableCode`, `RobotsReason*`,
  `RobotsAcknowledgedHostsField`, `MaxRobotsAcknowledgedHosts`.
- The retry hint also reads `retry_after_s`.

For the crawl estimate contract of 14 Nov 2026 (CRAWL-ESTIMATE-CONTRACT.md),
which the API builds on feature/2026-11-14-crawl-estimate.

### Added
- `Webgrph.EstimateCrawl` and `Webgrph.EstimateCrawlExtract`
  (`POST webgrph/crawl/estimate`, `POST webgrph/crawl-extract/estimate`),
  returning a `CrawlEstimate` (`CrawlEstimatePlanLimits`,
  `CrawlEstimateSite`, `CrawlEstimatePages`, `CrawlEstimateDuration`);
  options `CrawlEstimateOptions`, `CrawlExtractEstimateOptions`. Not metered.
- `Webgrph.ContinueCrawl` takes an optional `*ContinueOptions`
  (`MaxPages`, `MaxDepth`) to raise the crawl's limits; existing calls
  compile and send no body, as before.
- `Webgrph.ContinueCrawlExtract`
  (`POST webgrph/crawl-extract/{job_id}/continue`), returning
  `CrawlExtractContinueResult`.
- `CrawlResult` and `CrawlExtractStatus`: `TimeBudgetS`, `ElapsedS`,
  `EstRemainingS` (nil until the crawl reports them).
- `testdata/routes.tsv`: the three new routes, added by hand from the
  contract (283 rows).

For the cost-control contract of 15 Nov 2026 (COST-CONTROL-CONTRACT.md),
which the API builds on feature/2026-11-15-cost-control.

### Added
- `CrawlOptions` and `CrawlExtractOptions`: `IncludeResources`,
  `MaxDataMB`, `EstimateID`, `CostAcknowledged`, `URLs`, `IncludePaths`
  (sent only when set; existing calls send the same body as before).
  Constants `ResourceImages`, `ResourceMedia`, `ResourceFonts`,
  `ResourceStylesheets`, `ResourceTracking`.
- `FetchOptions.IncludeResources` (`Evadr.Fetch`, `POST evadr/fetch`) and
  `ExtractOptions.IncludeResources` (`Kolektr.Extract`,
  `POST kolektr/extract`), sent only when set: page extras are off by
  default on every browser route. With `CaptureMode` "visual", a crawl
  includes images and stylesheets automatically.
- `ContinueOptions.MaxDataMB`: raise a job's data limit when continuing it.
- `CrawlEstimateOptions` and `CrawlExtractEstimateOptions`:
  `IncludeResources`. `CrawlEstimate`: `IncludeResources`, `Data`
  (`CrawlEstimateData` with `DataRange`s and per-category maps),
  `ShareOfRemaining`, `ConsentRequired`, `Risks`, `SuggestedMaxDataMB`,
  `EstimateID`.
- `CrawlResult` and `CrawlExtractStatus`: `DataUsedMB`, `MaxDataMB`,
  `IncludeResources`. `PartialReasonDataLimit` (`"data_limit"`).
- `Webgrph.MapSite` (`POST webgrph/map`), returning a `SiteMap` with a
  `SiteMapBranch` tree; `MapSiteOptions.MaxURLs`.
- `Client.GetArtifact` (`GET artifacts/{artifact_id}`, `Artifact` with
  `FinalURL`, `StatusCode`, `Verified` and `ContentURL`; constants
  `ArtifactFetchedContent`, `ArtifactDegradedFetchedContent`),
  `Client.DownloadArtifact` (`GET artifacts/{artifact_id}/content`, a
  streamed `*ExportDownload`) and `Client.SaveArtifact`.
- `CostAcknowledgementRequiredError` for 409
  `cost_acknowledgement_required` (in `detail` or at the top level).
- `testdata/routes.tsv`: the three new routes, added by hand from the
  contract (286 rows).

Checked against kobe-scraper feature/2026-11-15-cost-control @ 964ba78c:

### Added
- `CrawlEstimate.IncludeResourcesLocked` (`include_resources_locked`): the
  extras the user cannot turn off (capture mode "visual" locks images and
  stylesheets); `IncludeResources` is the effective set. nil from an older
  API.
- `CrawlEstimateOptions.CaptureMode` and
  `CrawlExtractEstimateOptions.CaptureMode`, sent as `capture_mode` when set.
- `FetchAsyncOptions.IncludeResources` (`POST evadr/fetch/async`),
  `FetchStreamOptions.IncludeResources` (through `FetchAsync`) and
  `ExtractHTMLOptions.IncludeResources` (`POST kolektr/extract/html`), sent
  only when set.
- `CrawlExtractContinueResult`: `MaxPages`, `MaxDepth` (from `limits`),
  `Links`, `TimeBudgetS`, `ElapsedS`, `MaxDataMB`.

### Changed
- `ContinueCrawlExtract` docs: the API answers 202; the 501 note is gone.
  Its errors are 409 `continue_needs_more_pages`,
  `continue_needs_more_data`, `not_continuable`, `already_continuing` and
  422 `continue_cannot_lower` (`ApiError.Code`).

## [0.7.0] — 2026-11-12

For the API at kobe-scraper 6bd19e9b; the batch and unified scrape
methods and the route list are of integration/2026-11-12b (228857dc).
**Breaking**: two methods are removed, so this release is v0.7.0.

### Removed
- `Nexus.Execute` and `NexusExecuteResult`: the API removed
  `POST nexus/execute`; the call could only fail.
- `Nexus.Knowledge` and `NexusKnowledgeResult`: the route now takes
  `{strategy_id, url, outcome}` (the old `{execution_result_id}` body is
  refused) and is not part of the public API.

### Added
- Crawl, extract and download in one job (`client.Webgrph`):
  `StartCrawlExtract`, `CrawlExtract`, `GetCrawlExtract`,
  `WaitForCrawlExtract`, `ListCrawlExtractResults`,
  `AllCrawlExtractResults`, `ListCrawlExtractPages`, `ExportCrawlExtract`
  (an open `io.ReadCloser`), `DownloadCrawlExtract` (to a file),
  `CancelCrawlExtract`, with their option and result types;
  `ErrInvalidCrawlExtractLimit`, `ErrInvalidExportFormat`, `ExportJSON`,
  `ExportNDJSON`, `ExportCSV`.
- `Client.ExportBatchJob` and `Client.DownloadBatchJob`: a batch job's
  results as json, ndjson or csv.
- `NexusVerifyResult.Status`, `RiskScore`, `SafetyChecks`
  (`NexusSafetyCheck`), `VerificationResultID`, `DurationMs`.
- Held crawls. A crawl the account cannot pay for now is paused by the
  API with status `held_quota`; it is not a failure. `CrawlResult.Held`
  and `Message`, `SiteCrawlResult.CrawlID`, `Status`, `Held`, `Message`,
  `CrawlExtractStatus.Held`; `Client.CrawlStream` puts `held`, `status`
  and `crawl_id` in the metadata of its `discovery_complete` and
  `crawl_complete` events.
- `Webgrph.WaitForCrawl(ctx, crawlID, poll)`: waits for a crawl that was
  started earlier, or resumes waiting for a held one.
- What a crawl did: `CrawlResult.IsPartial`, `PartialReason`, `Resumable`,
  `PagesDiscovered`, `PagesFetched`, `PagesUnfetched`, `ErrorCode`;
  `PageNode.FetchStatus`, `FetchError`.
- `Webgrph.ContinueCrawl(ctx, crawlID)` (`CrawlContinueResult`):
  `POST webgrph/crawl/{crawl_id}/continue`, for a crawl with
  `Resumable` true.
- `CrawlExtractStatus.Crawl` (`CrawlExtractCrawl`): the crawl's own
  status, partial reason and page counts on a crawl-extract job.
- `ExportDownload.Crawl` and `SavedExport.Crawl` (`ExportCrawl`): the
  `X-Crawl-*` headers of a crawl-extract export; nil when the response
  has none (a batch export has none).
- Login sessions for the caller's own account (`client.Fetchyr`):
  `StartLoginSession` (`LoginSessionOptions`, `LoginCookie`,
  `LoginSession`), `GetSession` (`SessionStatus`), `ResumeSession`.
- `ExtractionResult.Level`, `LevelReason`, `LoginOptions`.
- Batch jobs (`Client`): `CreateBatchJob(ctx, urls, opts)`, `GetBatchJob`,
  `ListBatchJobs`, `GetBatchJobResults`, `PauseBatchJob`, `ResumeBatchJob`,
  `CancelBatchJob`. A control the batch's state does not allow is a 409
  `*ApiError` with `Code` `invalid_batch_transition`; repeating a control
  answers the batch as it is; a resume or a create that could not be queued
  is a 503 `*ApiError` with `Code` `dispatch_failed` and is not retried.
  Types `BatchJob`, `BatchJobsPage`, `BatchJobItem`, `BatchJobResults`,
  `BatchJobOptions`, `ListBatchJobsOptions`, `BatchJobResultsOptions`.
- Unified scrape (`Client`): `UnifiedScrape(ctx, url, opts)` (`POST
  scraping/unified`, a 202 hand-off is followed) and
  `GetUnifiedScrape(ctx, jobID)`. Types `UnifiedScrapeOptions`,
  `UnifiedScrapeResult`, `UnifiedScrapeStatus`, `UnifiedScrapeProgress`,
  `UnifiedEscalation`.
- `ConcurrencyLimitError.ActiveCrawls` is also filled from the batch
  limit's 409 (`CreateBatchJob`, `ResumeBatchJob`), which sends the count
  as `active_batches`.

### Changed
- Exports are streamed and are not bound by `Config.Timeout`.
- `Webgrph.Crawl` and `Client.Crawl` return when the crawl is held
  (`Held` true, `Success` false, no error); `Webgrph.CrawlAll` then
  returns no pages and no error. Before, they polled until
  `crawl_timeout`.
- `Webgrph.WaitForCrawlExtract` and `Webgrph.CrawlExtract` return when
  the job's crawl is held (`Held` true). Before, they polled until
  `job_timeout`.
- `testdata/routes.tsv` is the route list of kobe-scraper
  integration/2026-11-12b (228857dc): 280 routes. The API removed its 12
  `performance/...` routes; the SDK called none.
- Version 0.7.0 (`User-Agent: kloakd-sdk-go/0.7.0`, `X-Kloakd-SDK: go/0.7.0`).

## [0.6.0] — 2026-11-03

For the API deployed on 2 November 2026 (kobe-scraper 0bb0c6b5). No
breaking changes: 0.5.0 code builds and behaves as before.

### Added
- Kolektr: `ExtractOptions.ItemSelector` and `ExtractHTMLOptions.ItemSelector`
  send `schema_spec.item_selector` (GAP-API-11): one record per element
  the CSS selector matches, each field's selector read inside it (first
  match, or every match for `Type: "list"`; `Attribute` reads an attribute;
  no match is nil; a field without `Selector` reads the item element). The
  `{field: "css:selector"}` shorthand takes the item selector under the
  key `"item_selector"` (not a field), and a full spec's `item_selector`
  is sent as given. An empty or invalid selector, or one without fields,
  is a 422 `ApiError` from the API. Without it the request is unchanged.
- `CrawlOrchestratorOptions.ExtractItemSelector` for `Client.Crawl` /
  `CrawlStream`, and `CrawlPage.Records` (every extracted record;
  `StructuredData` is still the first).
- Webgrph: `ListCrawlPages(ctx, crawlID, *CrawlPagesOptions{Cursor, Limit,
  IncludeGrouping})` returns `*CrawlPagesResult{CrawlID, Nodes []PageNode,
  NextCursor, Total, Raw}` (GAP-API-9/10). `IncludeGrouping` also lists the
  tree's grouping folders; by default only fetched pages are listed.
  `CrawlOptions.IncludeGrouping` does the same for `Webgrph.Crawl`.
- `PageNode.IsGrouping` (`metadata.is_grouping` or a stored record's
  `is_grouping`) and `PageNode.CrawlParentURL` (`crawl_parent_url`, carried
  by stored page records such as a crawl stream's `discovery_response`; the
  pages listing does not send it). A stored record's flat `title` now fills
  `PageNode.Title`.
- `ConcurrencyLimitError.ActiveRequests` (409 `concurrent_limit`
  `active_requests`, GAP-BILL-13): every metered call holds one of the
  organisation's work slots (Free 2, Starter 5, Pro 10, Pro+ 20, Developer
  50, Enterprise 100). The 409 is not retried (unchanged).
- `CrawlPagesDefaultLimit` (100), `CrawlPagesMaxLimit` (1000) and
  `ErrInvalidPagesLimit`.

### Changed
- `GetCrawlPages` / `ListCrawlPages` refuse a limit outside 1–1000 (0 is the
  API's default) before sending the request, with an error wrapping
  `ErrInvalidPagesLimit` (the API answers 422). A cursor that is not a
  non-negative integer is now a 422 `ApiError` from the API (it used to
  restart at 0).
- The API now counts only fetched pages in crawl status `total_pages` and
  `max_depth_reached`, and lists only fetched pages by default; so do
  `CrawlResult.TotalPages` and `Pages`.
- Version 0.6.0 (`User-Agent: kloakd-sdk-go/0.6.0`, `X-Kloakd-SDK: go/0.6.0`).

## [0.5.0] — 2026-10-28

### Breaking changes
- `Parlyr.Chat` / `ChatStream` read the events the API sends
  ({type, content, data, actions, timestamp}). `ChatEvent` is now
  `{Type, Content, Data, Actions, Timestamp, Raw, Err}` (`Event` removed;
  `Data` is the payload's `data`). `ChatTurn` drops `Confidence`, `Tier`,
  `Entities` and `RequiresAction` (never sent) and gains `OK`,
  `Interpretation`, `Results`, `Warnings`, `Errors`, `Actions`, `Events`;
  `Response` joins the text and clarification content with "\n"; `Intent`
  is the interpretation data's `intent` when present (the API sends none
  today). An `error` event sets `OK` false and is collected in `Errors`.
  `ChatStream` ends at `end` (not yielded).
- `FetchEvent` is `{Type, JobID, Status, TierUsed, ArtifactID, Error,
  Pipeline, Raw, Err}` (`Tier`, `Vendor`, `Metadata` removed: never sent).
  `CrawlEvent` is now `PipelineEvent` ({EventType, StageID, Status,
  Message, ProgressPct, Metadata, Error, Sequence, ...}).
- `Evadr.JobEvents` returns `<-chan FetchEvent` and `Webgrph.CrawlEvents`
  `<-chan CrawlEvent` (were raw maps).
- `Nexus.Reason(ctx, queryType, parameters []string, *ReasonOptions)`
  returns `*NexusReasonResult` (was a free map in and out).
- `Skanyr.ListSites`, `SiteResources`, `SiteAPIs` return
  `[]map[string]interface{}` (the API answers arrays); `SiteResources` and
  `SiteAPIs` take options.
- `Webgrph.ReaderView(ctx, url, *ReaderViewOptions)` (was a crawlID string).
- `Fetchyr.CreateMultiSiteWorkflow` takes `*MultiSiteWorkflowOptions`;
  `ListWorkflows` takes `*ListWorkflowsOptions`.
- `Kolektr.ListJobs`, `ListScrapers`, `ListContent`, `GetAPIData`,
  `GetAPIDataPaginated` and `ExtractAllAPIData` take options (paging,
  endpoint_hash, max_records).
- 403: only `not_entitled` and `tier_access_denied` are `NotEntitledError`;
  any other 403 is the new `ForbiddenError` (`errors.As` with a
  `*ForbiddenError` matches both).
- Retries: a 5xx answer or a network error is retried only for GET, HEAD and
  DELETE (POST, PUT and PATCH are no longer re-sent). Network errors on
  GET/HEAD/DELETE are now retried.
- `Client.Crawl` returns the discovery crawl's `Success`/`Error` (was always
  true) and stops on billing, entitlement, authentication and rate-limit
  errors instead of recording them on every page. It no longer sends
  `max_depth` 3 / `max_pages` 100 unless set.
- `CrawlOrchestratorOptions.OutputFormat` removed (never sent).
- `go.mod` declares `go 1.18` (was 1.26.2; the README said 1.21).

### Added
- Default `Timeout` 100 s (was 30 s), above the API's 85 s synchronous wait,
  so the 202 hand-off arrives. SSE streams use the client without a
  `Timeout` (ctx ends them), and a stream read error is delivered as the
  last value's `Err` (was dropped). SSE lines up to 16 MiB.
- `Client.GetHandoff` and `Client.WaitForHandoff` (`GET handoff/{job_id}`);
  a `crawl_timeout` `ApiError` carries the crawl id in `JobID`.
- `ConcurrencyLimitError` (409 `concurrent_limit`).
- `NotEntitledError.Feature`, `CurrentTier`, `RequiredTier`;
  `QuotaExceededError.Tier`; `RateLimitError.QuotaExhausted`, `QuotaUsed`,
  `QuotaLimit`, `UpgradeURL` (the playground quota, not retried).
- 429 `rate_limited` is retried on any method, waiting for Retry-After /
  `retry_after` / `reset_at`; 503 `billing_unavailable` on any method.
- Error messages: a non-JSON body's text; a 422's `detail[]` as
  `field: message; ...`.
- Extraction schemas: the shorthand `{field: "css:selector"}` (prefix
  optional) is sent as `{fields: [{name, selector}]}`, in `Kolektr.Extract`,
  `ExtractHTML` and `Client.Crawl`; `SchemaField` and
  `ExtractOptions.Fields` / `CrawlOrchestratorOptions.ExtractFields` for an
  explicit list.
- `FetchResult` and `ExtractionResult`: `AuthRequired`, `DiscoveryID`.
- Skanyr: `UpdateSite`, `ListResources`, `GetResource`, `GetExtractionText`,
  `GetExtractionStructure`, `ExportSite` (ZIP bytes), `Diff`, `GetFindings`,
  `GetGraph`, `GetGraphStats`, `GetSubgraph`, `SearchSite`, `ListSnapshots`,
  `GetTechnologies`, `GetTechnologyEvidence`, `GetTimeline`,
  `GetTimelineSnapshot`.
- Fetchyr: `ResumeAuthChainCredentials`, `ResumeAuthChainMFA`; multi-site
  workflow `Dependencies`, `Description`, `GlobalConfig`.
- Crawl `Scope` and `Budget` (`CrawlOptions`, `CrawlStreamOptions`,
  `CrawlOrchestratorOptions`, with `CaptureMode`); reader view
  `SessionArtifactID`.
- `User-Agent: kloakd-sdk-go/0.5.0`; `X-Kloakd-SDK: go/0.5.0`.

### Fixed
- `Webgrph.ListSessions(ctx, false)` lists every session (it sent nothing,
  and the API defaults to active only).
- Path arguments are escaped as one segment (IDs, credential and proxy
  names, domains, the api-data endpoint URL).
- `Fetchyr.StoreCredentials` no longer adds `name` to the caller's map.
- README: errors checked in the quickstart, real sync policies, stream and
  event fields that exist.

### Deprecated
- `Skanyr.SetSitePolicy`: use `UpdateSite`.

## [0.4.0] — 2026-10-28

### Added
- Every route that can hand off to a job is followed: past about 85 s
  `Kolektr.Extract`, `Fetchyr.Authenticate`, `DetectForms`, `FillForm`,
  `DetectMFA` and `Nexus.Analyze`, `Synthesize`, `Execute` (as well as
  `Evadr.Fetch`) answer 202 with `job_id` and `poll_url`; the SDK polls
  `poll_url` with backoff (×1.5 from the poll interval, at most 15 s) and
  returns the same typed result as a direct answer. One follower serves all
  nine.
- `Config.PollInterval` / `PollTimeout` (defaults 3 s / 15 min) for every
  follow; `FetchOptions.PollInterval` / `PollTimeout` still override them
  for one fetch.
- `ApiError.JobID`: the job of a `job_failed` / `job_timeout` error. A poll
  that finds the job gone (404, expired after an hour) is `job_failed`; a
  202 without `job_id`/`poll_url` is `unexpected_handoff`.
- `NexusExecuteResult.ExecutionResultID` (`execution_result_id`, the same
  value as the execution's artifact id), the id to pass to `Nexus.Knowledge`.
- `DefaultPollInterval`, `DefaultPollTimeout`, `PollOptions`.

### Changed
- `Evadr.Fetch` follows the 202's `poll_url` rather than building
  `evadr/jobs/{id}` itself (the same route), and its poll waits now grow
  1.5× per poll instead of staying fixed.

### Removed (breaking)
- The 13 `nexus/recommendations/*` methods (`RecommendAnalyze`,
  `ListRecommendationApplications`, `GetCacheStatistics`, `CleanupCache`,
  `InvalidateCache`, `GetHooksStatus`, `EnableHook`, `DisableHook`,
  `CreatePreference`, `GetPreferences`, `UpdatePreference`,
  `DeletePreference`, `GetRecommendationStatistics`) and
  `Kolektr.CreateJob`: the API deletes these routes, which returned invented
  results.
- Kolektr's progress and pipeline methods: `GetJobProgress`,
  `GetJobProgressSummary`, `GetJobProgressEvents`, `GetJobProgressLatest`,
  `ListProgressPhases`, `GetProgressPhase`, `GetProgressPhaseSteps`,
  `GetProgressSummary`, `GetPipelineStream`, `GetPipelineEvents` (routes
  deleted, invented results). `ListJobs` and `GetJob` stay.
- `Webgrph.GetJobTrends`, `GetErrorSummary` (routes deleted) and
  `GetDashboardSummary`, `GetDiscoveryPatterns`, `GetEfficiencyMetrics`,
  `GetSiteMappingTrends`, `GetUserBehaviorInsights` (dashboard-only routes,
  not part of the public API).
- `Evadr.ListProfiles` (route deleted). `ListVendors` stays.

### Fixed
- README: the module path is `github.com/kloakd-dev/kloakd-go` (as in
  `go.mod`).

## [0.3.0] — 2026-10-27

Every call now targets a live API route (`ROUTES.md`; a contract test checks
each call against `testdata/routes.tsv`). Of 125 calls in 0.2.0, 78 were
right, 32 had a wrong path, fields or behaviour, and 15 had no live route.

### Added
- `Evadr.Fetch` follows a hand-off: past about 85 s the API answers 202 with
  a job; the SDK polls `evadr/jobs/{id}` and returns the job's result.
  `FetchOptions.PollInterval` / `PollTimeout` (defaults 3 s / 15 min) and the
  context bound the wait.
- Typed errors: `PaymentRequiredError` (402), `QuotaExceededError` (429
  `gb_exhausted`, not retried), `BillingUnavailableError` (503
  `billing_unavailable`, honours `Retry-After`); every error has `Code`, the
  API's error word.
- `Webgrph.StartCrawl`, `CancelCrawl`, `CrawlEvents` (stream), and the
  session, detected-API and reader-view methods (moved from Skanyr).
- `Evadr.Profile`, `Evadr.JobEvents` (stream); `Fetchyr.Authenticate`,
  `ResolveMFA`, `ResumeExecution`, `DiscoverAuthChain`, `GetAuthChainStatus`;
  `Kolektr.Extract`; Skanyr's site API (`ListSites`, `CreateSiteFromCrawl`,
  `GetSite`, `SetSitePolicy`, `DeleteSite`, `SiteResources`, `SiteAPIs`,
  `Sync`, `Search`, `Extract`).

### Changed (breaking)
- `Webgrph.Crawl` waits for the crawl (crawls run asynchronously) and
  returns every page, read by cursor; `CrawlOptions` loses `Limit`/`Offset`
  and gains `PollInterval`/`PollTimeout`, `FastMode`, `CaptureMode`.
  `PageNode` follows the API's node (`ID`, `ParentURL`, `Category`,
  `Metadata`; `Children` from `children_urls`).
- `Evadr.FetchStream` starts an async fetch and streams its job events (no
  POST stream route exists). `Evadr.Scan(ctx, url)` takes the URL only.
- `Fetchyr.CreateWorkflow(ctx, name, steps, *CreateWorkflowOptions)`;
  `ExecuteWorkflow(ctx, id, targetURL, *ExecuteWorkflowOptions)`;
  `FillForm` loses `submit`; `CreateMultiSiteWorkflow(ctx, name, sites)`;
  `CheckDuplicates` → `CheckDuplicate(ctx, url, *CheckDuplicateOptions)`;
  result types follow the API's fields.
- `Kolektr.Page` → `Extract` (`Page` remains as a deprecated alias);
  `ExtractOptions.SchemaSpec` (sent as `schema_spec`); `PageAll` removed
  (extraction is not paginated); `ExtractHTML` posts to `kolektr/extract/html`.
- `Nexus.Analyze(ctx, url, html, opts)`; `Synthesize(ctx, url, html, goal)`;
  `Execute(ctx, strategyID, url, options)`; result types follow the API.
- A JSON array response is returned as `{"items": [...]}` (it was dropped).
- `Config.MaxRetries`: negative means no retries (0 still means the default, 3).

### Removed (no live route)
- `Fetchyr.Login` (use `StoreCredentials` + `Authenticate`), `Fetchyr.Fetch`
  (use `Evadr.Fetch` with `SessionArtifactID`), `Fetchyr.SubmitMFA`.
- `Webgrph.GetHierarchy`, `Webgrph.GetJob`, `Evadr.GetJobEvents` (now `JobEvents`).
- Skanyr's discovery API: `Discover`, `DiscoverAll`, `DiscoverStream`,
  `GetDiscovery`, `GetDiscoveryEvents`, `AnalyzeBundle`, `DiscoverPageLive`,
  `Hierarchy`, `ExpandNode`, `Retry`, `Health`, `GetApiMap`, `GetJob`.

## [0.2.0] — 2026-05-13

### Added
- Full API coverage for all 117 kernel module operations across 7 modules
- **Transport**: `put()` and `patch()` methods for full CRUD HTTP support
- **EvadrNamespace**: `Scan`, `GetJob`, `GetJobEvents`, `ListVendors`, `ListProfiles`, `ListProxies`, `DeleteProxy`
- **FetchyrNamespace**: `StoreCredentials`, `ListCredentials`, `DeleteCredentials`, `ListSessions`, `TerminateSession`, `FillForm`, `ListMFAChallenges`, `GetMFAChallenge`, `GetMFAStatistics`, `ListWorkflows`, `GetWorkflow`, `UpdateWorkflow`, `DeleteWorkflow`, `GetWorkflowStatistics`, `CreateMultiSiteWorkflow`, `CreateDedupSession`, `ListDedupSessions`, `GetDedupSession`, `GetDedupSessionStatistics`, `GetDedupDomainStatistics`
- **KolektrNamespace**: `GetAPIData`, `GetAPIDataPaginated`, `ExtractAllAPIData`, `ListContent`, `GetContent`, `DeleteContent`, `ListJobs`, `CreateJob`, `GetJob`, `GetJobStatus`, `GetJobProgress`, `GetJobProgressEvents`, `GetJobProgressLatest`, `GetJobProgressSummary`, `GetPipelineEvents`, `GetPipelineStream`, `ListProgressPhases`, `GetProgressPhase`, `GetProgressPhaseSteps`, `GetProgressSummary`, `ListScrapers`, `CreateScraper`, `GetScraper`, `UpdateScraper`, `DeleteScraper`
- **NexusNamespace**: `Reason`, `RecommendAnalyze`, `ListRecommendationApplications`, `GetCacheStatistics`, `CleanupCache`, `InvalidateCache`, `GetHooksStatus`, `EnableHook`, `DisableHook`, `CreatePreference`, `GetPreferences`, `UpdatePreference`, `DeletePreference`, `GetRecommendationStatistics`
- **SkanyrNamespace**: `GetDiscovery`, `GetDiscoveryEvents`, `AnalyzeBundle`, `DiscoverPageLive`, `DetectedAPIs`, `Hierarchy`, `ExpandNode`, `ReaderView`, `Retry`, `Health`, `ListSessions`, `SaveSession`, `GetSession`, `DeleteSession`, `EndSession`, `UpdateSessionJob`
- **WebgrphNamespace**: `GetCrawlStatus`, `GetCrawlEvents`, `GetCrawlPages`, `GetDashboardSummary`, `GetErrorSummary`, `GetJobTrends`, `GetDiscoveryPatterns`, `GetEfficiencyMetrics`, `GetSiteMappingTrends`, `GetUserBehaviorInsights`

### Changed
- `CheckDuplicates` endpoint corrected to `fetchyr/deduplication/check`

## [0.1.0] — 2026-04-09

### Added

- **`kloakd.New(Config)`** — client constructor with validation; `MustNew` variant for panic-on-error
- **`Config`** — `APIKey`, `OrganizationID`, `BaseURL`, `Timeout`, `MaxRetries`, `HTTPClient`
- **Transport layer** (`transport.go`) — shared HTTP client with:
  - Retry with exponential backoff (base 1s, cap 60s, max 3 retries by default)
  - `Retry-After` header / body field respected for 429
  - Retryable: 429, 500, 502, 503, 504 — Non-retryable: 400, 401, 403, 404
  - Auth headers: `Authorization`, `X-Kloakd-Organization`, `X-Kloakd-SDK: go/0.1.0`
  - SSE streaming via `transport.stream` (data-only) and `transport.streamWithEvents` (event+data)
- **Error hierarchy** — `KloakdError`, `AuthenticationError`, `NotEntitledError`, `RateLimitError`, `UpstreamError`, `ApiError`
- **`EvadrNamespace`** — `Fetch`, `FetchAsync`, `FetchStream`, `Analyze`, `StoreProxy`
- **`WebgrphNamespace`** — `Crawl`, `CrawlAll`, `CrawlStream`, `GetHierarchy`, `GetJob`
- **`SkanyrNamespace`** — `Discover`, `DiscoverAll`, `DiscoverStream`, `GetApiMap`, `GetJob`
- **`NexusNamespace`** — `Analyze`, `Synthesize`, `Verify`, `Execute`, `Knowledge`
- **`ParlyrNamespace`** — `Parse`, `Chat`, `ChatStream`, `DeleteSession`
- **`FetchyrNamespace`** — `Login`, `Fetch`, `CreateWorkflow`, `ExecuteWorkflow`, `GetExecution`, `DetectForms`, `DetectMFA`, `SubmitMFA`, `CheckDuplicates`
- **`KolektrNamespace`** — `Page`, `PageAll`, `ExtractHTML`
- **All pagination** — `*All()` auto-paginators on Webgrph, Skanyr, Kolektr
- **Models** — typed result and event structs for all 7 modules
- **71 tests** — 82.7% statement coverage, all pass; `net/http/httptest` only, zero external test deps
- **`examples/quickstart/main.go`** — canonical 10-line scenario (Evadr → Webgrph → Kolektr)
