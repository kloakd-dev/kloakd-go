// Package kloakd provides the Go SDK for the KLOAKD API.
package kloakd

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// KloakdError is the base error type for all SDK errors.
// Every error carries StatusCode and Message.
type KloakdError struct {
	StatusCode int
	Message    string
	// Code is the API's error word (detail.error), e.g. "gb_exhausted".
	Code string
}

func (e *KloakdError) Error() string {
	return fmt.Sprintf("KloakdError(%d): %s", e.StatusCode, e.Message)
}

// AuthenticationError is returned for HTTP 401 — invalid or expired API key.
type AuthenticationError struct {
	KloakdError
}

func (e *AuthenticationError) Error() string {
	return fmt.Sprintf("AuthenticationError(%d): %s", e.StatusCode, e.Message)
}

// NotEntitledError is returned for HTTP 403 with code "not_entitled" (the
// organisation's plan does not include the module) or "tier_access_denied"
// (the tier does not include the feature; Feature, CurrentTier and
// RequiredTier say which).
type NotEntitledError struct {
	KloakdError
	Module       string
	Feature      string
	CurrentTier  string
	RequiredTier string
	UpgradeURL   string
}

// As makes a NotEntitledError also a *ForbiddenError for errors.As: every
// NotEntitledError is a 403.
func (e *NotEntitledError) As(target interface{}) bool {
	if fe, ok := target.(**ForbiddenError); ok {
		*fe = &ForbiddenError{KloakdError: e.KloakdError}
		return true
	}
	return false
}

func (e *NotEntitledError) Error() string {
	what := e.Module
	if e.Feature != "" {
		what = e.Feature
	}
	return fmt.Sprintf("NotEntitledError(%d): %s (%s)", e.StatusCode, e.Message, what)
}

// ForbiddenError is returned for any other HTTP 403: the key may not do
// this (for example another organisation's resource). errors.As with a
// *ForbiddenError also matches a NotEntitledError.
type ForbiddenError struct {
	KloakdError
}

func (e *ForbiddenError) Error() string {
	return fmt.Sprintf("ForbiddenError(%d): %s", e.StatusCode, e.Message)
}

// ConcurrencyLimitError is returned for HTTP 409 "concurrent_limit": all
// of the organisation's work slots are in use. Every metered call holds one
// slot while it runs (crawls and batches running or queued hold one each);
// the plan sets how many run at once (Free 2, Starter 5, Pro 10, Pro+ 20,
// Developer 50, Enterprise 100). The SDK does not retry it: try again when
// one of the running calls or crawls finishes.
type ConcurrencyLimitError struct {
	KloakdError
	// Tier is the organisation's plan (detail.tier).
	Tier string
	// ConcurrentLimit is how many slots the plan has (detail.concurrent_limit).
	ConcurrentLimit int
	// ActiveCrawls is the crawls and batches running or queued
	// (detail.active_crawls). For the batch limit (CreateBatchJob,
	// ResumeBatchJob) it is detail.active_batches: the batches pending or
	// running.
	ActiveCrawls int
	// ActiveRequests is the other metered requests in flight
	// (detail.active_requests; 0.6.0).
	ActiveRequests int
	// TestKeyID is set for a playground test key's own limit.
	TestKeyID string
}

func (e *ConcurrencyLimitError) Error() string {
	return fmt.Sprintf("ConcurrencyLimitError(%d): %s (limit=%d)", e.StatusCode, e.Message, e.ConcurrentLimit)
}

// CostAcknowledgementRequiredError is returned for HTTP 409
// "cost_acknowledgement_required": the job's estimate requires the user's
// consent and the request has no valid EstimateID with CostAcknowledged
// true. The API refuses this for dashboard sessions only, not for API
// keys. Estimate again (Webgrph.EstimateCrawl or EstimateCrawlExtract),
// show the estimate, and start with its EstimateID and CostAcknowledged.
type CostAcknowledgementRequiredError struct {
	KloakdError
}

func (e *CostAcknowledgementRequiredError) Error() string {
	return fmt.Sprintf("CostAcknowledgementRequiredError(%d): %s", e.StatusCode, e.Message)
}

// RobotsDisallowedError is returned for HTTP 409 "ROBOTS_DISALLOWED": the
// site's robots.txt stops the request and nothing was fetched. Reason is
// "disallowed" (a rule forbids the page; Rule names it) or "unreadable"
// (the file could not be read: a 5xx, a timeout or a dropped connection).
// The SDK does not retry it and never acknowledges a stop on its own: an
// acknowledgement is your confirmation that you have the right to access
// the host's content despite its robots.txt, and that you accept
// responsibility for doing so under the Terms (TermsVersion). To go past
// it, send the same request again with Host in the method's
// RobotsAcknowledgedHosts option. The acknowledgement counts for that
// request only and is recorded by KLOAKD.
type RobotsDisallowedError struct {
	KloakdError
	// Reason is "disallowed" or "unreadable".
	Reason string
	// Host is the host to name in RobotsAcknowledgedHosts.
	Host string
	// Rule is the robots.txt rule that stopped the page, e.g. "Disallow: /".
	Rule string
	// URL is the page that was stopped.
	URL string
	// RedirectedFrom is the requested URL when the stop was where it
	// redirected to; "" otherwise.
	RedirectedFrom string
	// TermsVersion is the version of the Terms an acknowledgement is
	// recorded under.
	TermsVersion string
	// AcknowledgeField is the request field that acknowledges the stop
	// ("robots_acknowledged_hosts").
	AcknowledgeField string
}

func (e *RobotsDisallowedError) Error() string {
	return fmt.Sprintf("RobotsDisallowedError(%d): %s (host=%s, reason=%s)", e.StatusCode, e.Message, e.Host, e.Reason)
}

// RobotsCheckUnavailableError is returned for HTTP 503
// "ROBOTS_CHECK_UNAVAILABLE": KLOAKD could not read the site's robots.txt
// because of its own capacity, so nothing was fetched. It is not a stop and
// there is nothing to acknowledge. The SDK retries it itself (on any
// method) after RetryAfter seconds, up to Config.MaxRetries, as it does
// billing_unavailable. errors.As with a *RobotsCheckUnavailableError also
// matches a *RobotsExitsRefusedError.
type RobotsCheckUnavailableError struct {
	KloakdError
	// Reason is the API's reason when it gave one ("exits_refused" is a
	// *RobotsExitsRefusedError); "" for KLOAKD's own capacity.
	Reason string
	// Host is the site's host.
	Host string
	// RetryAfter is the Retry-After header, else detail.retry_after_s,
	// else 30 (seconds).
	RetryAfter int
}

func (e *RobotsCheckUnavailableError) Error() string {
	return fmt.Sprintf("RobotsCheckUnavailableError(%d): %s (host=%s, retry_after=%ds)", e.StatusCode, e.Message, e.Host, e.RetryAfter)
}

// RobotsExitsRefusedError is returned for HTTP 503
// "ROBOTS_CHECK_UNAVAILABLE" with reason "exits_refused": every one of
// KLOAKD's network exits refused to open a connection to the site, so its
// robots.txt could not be read and nothing was fetched. This is not the
// site's answer and there is nothing to acknowledge; RobotsAcknowledgedHosts
// does not help. The SDK does not retry it. errors.As with a
// *RobotsCheckUnavailableError also matches it.
type RobotsExitsRefusedError struct {
	RobotsCheckUnavailableError
}

// As makes a RobotsExitsRefusedError also a *RobotsCheckUnavailableError
// for errors.As.
func (e *RobotsExitsRefusedError) As(target interface{}) bool {
	if rc, ok := target.(**RobotsCheckUnavailableError); ok {
		*rc = &e.RobotsCheckUnavailableError
		return true
	}
	return false
}

func (e *RobotsExitsRefusedError) Error() string {
	return fmt.Sprintf("RobotsExitsRefusedError(%d): %s (host=%s)", e.StatusCode, e.Message, e.Host)
}

// RateLimitError is returned for HTTP 429 "rate_limited". For the tier's
// request rate, RetryAfter (seconds) and ResetAt say when to retry; the SDK
// retries it itself up to Config.MaxRetries. QuotaExhausted is true for the
// playground key's permanent quota (retry_after 0, no reset): waiting does
// not clear it, so it is not retried; QuotaUsed, QuotaLimit and UpgradeURL
// describe it.
type RateLimitError struct {
	KloakdError
	RetryAfter     int    // seconds
	ResetAt        string // ISO timestamp
	QuotaExhausted bool
	QuotaUsed      int
	QuotaLimit     int
	UpgradeURL     string
}

func (e *RateLimitError) Error() string {
	if e.QuotaExhausted {
		return fmt.Sprintf("RateLimitError(%d): %s (playground quota %d/%d)", e.StatusCode, e.Message, e.QuotaUsed, e.QuotaLimit)
	}
	return fmt.Sprintf("RateLimitError(%d): %s (retry_after=%ds)", e.StatusCode, e.Message, e.RetryAfter)
}

// PaymentRequiredError is returned for HTTP 402: the organisation's paid
// plan has a failed payment; new billable work is refused until it is paid.
type PaymentRequiredError struct {
	KloakdError
	UpgradeURL string
}

func (e *PaymentRequiredError) Error() string {
	return fmt.Sprintf("PaymentRequiredError(%d): %s", e.StatusCode, e.Message)
}

// QuotaExceededError is returned for HTTP 429 "gb_exhausted": the plan's
// GB allocation and this period's top-ups are used up. Retrying does not
// help; buy a top-up or upgrade.
type QuotaExceededError struct {
	KloakdError
	Tier               string
	UpgradeURL         string
	GBUsed             float64
	GBLimit            float64
	PurchasedGBBalance float64
}

func (e *QuotaExceededError) Error() string {
	return fmt.Sprintf("QuotaExceededError(%d): %s", e.StatusCode, e.Message)
}

// BillingUnavailableError is returned for HTTP 503 "billing_unavailable":
// usage could not be checked, so the request was not started. The SDK
// retries it itself (on any method) up to Config.MaxRetries.
type BillingUnavailableError struct {
	KloakdError
	RetryAfter int
}

func (e *BillingUnavailableError) Error() string {
	return fmt.Sprintf("BillingUnavailableError(%d): %s (retry_after=%ds)", e.StatusCode, e.Message, e.RetryAfter)
}

// UpstreamError is returned for HTTP 502 — upstream site fetch failed.
type UpstreamError struct {
	KloakdError
}

func (e *UpstreamError) Error() string {
	return fmt.Sprintf("UpstreamError(%d): %s", e.StatusCode, e.Message)
}

// ApiError is returned for any other 4xx/5xx response. It is also the error
// of a handed-off job that failed or expired (Code "job_failed") or was still
// running at the poll timeout (Code "job_timeout", and "crawl_timeout" for
// Webgrph.Crawl); JobID names the job (or crawl), so the wait can be resumed
// with Client.WaitForHandoff (or Webgrph.WaitForCrawl).
type ApiError struct {
	KloakdError
	JobID string
}

func (e *ApiError) Error() string {
	if e.JobID != "" {
		return fmt.Sprintf("ApiError(%d): %s (job=%s)", e.StatusCode, e.Message, e.JobID)
	}
	return fmt.Sprintf("ApiError(%d): %s", e.StatusCode, e.Message)
}

// PollURLRefusedError is returned when a 202's poll_url is not on the
// configured base URL's scheme and host (or cannot be parsed). The poll
// carries the API key, so it is not followed and nothing is sent there
// (GAP-SEC-37). Code is "poll_url_refused".
type PollURLRefusedError struct {
	KloakdError
	// PollURL is the poll_url the API answered with.
	PollURL string
	// AllowedOrigin is the base URL's scheme://host, the only one polled.
	AllowedOrigin string
}

func (e *PollURLRefusedError) Error() string {
	return fmt.Sprintf("PollURLRefusedError: %s", e.Message)
}

// CrawlerTaskNotRunCode is the API's error code for a Fetchyr task that no
// crawler ran to its end.
const CrawlerTaskNotRunCode = "crawler_task_not_run"

// CrawlerTaskNotRunError is returned for HTTP 503 "crawler_task_not_run":
// Fetchyr.Authenticate, DetectForms or FillForm did not run to its end on
// a crawler (kobe-scraper modules/fetchyr/router.py _not_run). Message is
// the API's detail.message. Reason is detail.reason: "no_crawler_free"
// (try again shortly), "episode_overran", "episode_task_failed" or
// "not_run". It is not retried (a POST). errors.As with an *ApiError also
// matches it.
type CrawlerTaskNotRunError struct {
	ApiError
	Reason string
}

// As makes a CrawlerTaskNotRunError also an *ApiError for errors.As.
func (e *CrawlerTaskNotRunError) As(target interface{}) bool {
	if ae, ok := target.(**ApiError); ok {
		*ae = &e.ApiError
		return true
	}
	return false
}

func (e *CrawlerTaskNotRunError) Error() string {
	return fmt.Sprintf("CrawlerTaskNotRunError(%d): %s (reason=%s)", e.StatusCode, e.Message, e.Reason)
}

// detailMap returns body["detail"] when the API sent a structured detail.
func detailMap(body map[string]interface{}) map[string]interface{} {
	if d, ok := body["detail"].(map[string]interface{}); ok {
		return d
	}
	return map[string]interface{}{}
}

func numField(m map[string]interface{}, key string) float64 {
	if v, ok := m[key].(float64); ok {
		return v
	}
	return 0
}

// validationMessage joins a 422's detail[] ({loc, msg}) into one message.
func validationMessage(items []interface{}) string {
	parts := make([]string, 0, len(items))
	for _, item := range items {
		m, ok := item.(map[string]interface{})
		if !ok {
			parts = append(parts, fmt.Sprintf("%v", item))
			continue
		}
		var loc []string
		if l, ok := m["loc"].([]interface{}); ok {
			for _, p := range l {
				if s := fmt.Sprintf("%v", p); s != "body" {
					loc = append(loc, s)
				}
			}
		}
		msg, _ := m["msg"].(string)
		if len(loc) > 0 {
			msg = strings.Join(loc, ".") + ": " + msg
		}
		parts = append(parts, msg)
	}
	return strings.Join(parts, "; ")
}

// errorMessage reads the message of an error answer: detail.message, a
// string detail, a 422's detail[], a top-level message, or the body's text
// when it is not JSON.
func errorMessage(statusCode int, body map[string]interface{}, raw []byte) string {
	if msg, _ := detailMap(body)["message"].(string); msg != "" {
		return msg
	}
	switch d := body["detail"].(type) {
	case string:
		if d != "" {
			return d
		}
	case []interface{}:
		if msg := validationMessage(d); msg != "" {
			return msg
		}
	}
	if m, ok := body["message"].(string); ok && m != "" {
		return m
	}
	if len(body) == 0 {
		if text := strings.TrimSpace(string(raw)); text != "" {
			const maxLen = 500
			if len(text) > maxLen {
				text = text[:maxLen] + "…"
			}
			return text
		}
	}
	return fmt.Sprintf("HTTP %d", statusCode)
}

// raiseForStatus maps an HTTP status code to the appropriate SDK error.
// Returns nil if the status is successful (2xx). The gateway's errors carry
// {"detail": {"error": <code>, "message": <text>, ...}}; raw is the body as
// received (its text is the message when it is not JSON).
func raiseForStatus(statusCode int, body map[string]interface{}, headers http.Header, raw []byte) error {
	if statusCode >= 200 && statusCode < 300 {
		return nil
	}
	detail := detailMap(body)
	code, _ := detail["error"].(string)
	if top, _ := body["error"].(string); code == "" && top == "cost_acknowledgement_required" {
		// COST-CONTROL-CONTRACT.md writes this refusal as a top-level
		// {"error": ...}; the detail form is read as for every other code.
		code = top
	}
	base := KloakdError{StatusCode: statusCode, Message: errorMessage(statusCode, body, raw), Code: code}
	str := func(key string) string {
		for _, m := range []map[string]interface{}{detail, body} {
			if v, ok := m[key]; ok && v != nil {
				return fmt.Sprintf("%v", v)
			}
		}
		return ""
	}
	num := func(key string) float64 {
		if n := numField(detail, key); n != 0 {
			return n
		}
		return numField(body, key)
	}
	retryAfter := func(def int) int {
		if headers != nil {
			if n, err := strconv.Atoi(strings.TrimSpace(headers.Get("Retry-After"))); err == nil && n > 0 {
				return n
			}
		}
		if n := num("retry_after"); n > 0 {
			return int(n)
		}
		return def
	}

	switch {
	case statusCode == 401:
		return &AuthenticationError{KloakdError: base}
	case statusCode == 402:
		return &PaymentRequiredError{KloakdError: base, UpgradeURL: str("upgrade_url")}
	case statusCode == 403 && (code == "not_entitled" || code == "tier_access_denied"):
		return &NotEntitledError{
			KloakdError:  base,
			Module:       str("module"),
			Feature:      str("feature"),
			CurrentTier:  str("current_tier"),
			RequiredTier: str("required_tier"),
			UpgradeURL:   str("upgrade_url"),
		}
	case statusCode == 403:
		return &ForbiddenError{KloakdError: base}
	case statusCode == 409 && code == "concurrent_limit":
		// The batch limit (kernel/jobs_runs_router.py
		// _check_batch_concurrency) sends its count as active_batches.
		active := num("active_crawls")
		if _, ok := detail["active_crawls"]; !ok {
			active = num("active_batches")
		}
		return &ConcurrencyLimitError{
			KloakdError:     base,
			Tier:            str("tier"),
			ConcurrentLimit: int(num("concurrent_limit")),
			ActiveCrawls:    int(active),
			ActiveRequests:  int(num("active_requests")),
			TestKeyID:       str("test_key_id"),
		}
	case statusCode == 409 && code == "cost_acknowledgement_required":
		return &CostAcknowledgementRequiredError{KloakdError: base}
	case statusCode == 409 && code == RobotsDisallowedCode:
		return &RobotsDisallowedError{
			KloakdError:      base,
			Reason:           str("reason"),
			Host:             str("host"),
			Rule:             str("rule"),
			URL:              str("url"),
			RedirectedFrom:   str("redirected_from"),
			TermsVersion:     str("terms_version"),
			AcknowledgeField: str("acknowledge_field"),
		}
	case statusCode == 503 && code == RobotsCheckUnavailableCode:
		after := retryAfter(0)
		if after == 0 {
			after = 30
			if n := num("retry_after_s"); n > 0 {
				after = int(n)
			}
		}
		unavailable := RobotsCheckUnavailableError{KloakdError: base, Reason: str("reason"), Host: str("host"), RetryAfter: after}
		if unavailable.Reason == RobotsReasonExitsRefused {
			return &RobotsExitsRefusedError{RobotsCheckUnavailableError: unavailable}
		}
		return &unavailable
	case statusCode == 429 && code == "gb_exhausted":
		return &QuotaExceededError{
			KloakdError:        base,
			Tier:               str("tier"),
			UpgradeURL:         str("upgrade_url"),
			GBUsed:             numField(detail, "residential_gb_used"),
			GBLimit:            numField(detail, "residential_gb_limit"),
			PurchasedGBBalance: numField(detail, "purchased_gb_balance"),
		}
	case statusCode == 429:
		// The playground quota is a rate_limited answer with retry_after 0
		// and no reset (kernel/gateway/rate_limiter.py): it does not clear.
		_, hasRetryAfter := detail["retry_after"]
		if hasRetryAfter && num("retry_after") == 0 && str("reset_at") == "" {
			return &RateLimitError{
				KloakdError:    base,
				QuotaExhausted: true,
				QuotaUsed:      int(num("quota_used")),
				QuotaLimit:     int(num("quota_limit")),
				UpgradeURL:     str("upgrade_url"),
			}
		}
		return &RateLimitError{KloakdError: base, RetryAfter: retryAfter(60), ResetAt: str("reset_at"),
			QuotaUsed: int(num("quota_used")), QuotaLimit: int(num("quota_limit")), UpgradeURL: str("upgrade_url")}
	case statusCode == 503 && code == CrawlerTaskNotRunCode:
		// modules/fetchyr/router.py _not_run (GAP-R1W-453).
		return &CrawlerTaskNotRunError{ApiError: ApiError{KloakdError: base}, Reason: str("reason")}
	case statusCode == 503 && code == "billing_unavailable":
		return &BillingUnavailableError{KloakdError: base, RetryAfter: retryAfter(30)}
	case statusCode == 502:
		return &UpstreamError{KloakdError: base}
	default:
		return &ApiError{KloakdError: base}
	}
}
