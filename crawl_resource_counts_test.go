package kloakd

// A crawl's resource counts (GAP-SDK-31), against kobe-scraper main
// 3ea9db55: CrawlStatusResponse.resource_bytes and blocked_requests
// (modules/webgrph/router.py:197-198) and the same two on each page node's
// metadata (NodeMetadata, :112-113, filled at :1426-1427): maps of request
// category to number, null when not reported.

import (
	"context"
	"net/http"
	"reflect"
	"testing"
	"time"
)

func resourceCountsServer(status, node map[string]interface{}) (*routeServer, *Client, func()) {
	rs, server := newRouteServer(map[string]http.HandlerFunc{
		"GET webgrph/crawl/c1": jsonHandler(200, status),
		"GET webgrph/crawl/c1/pages": jsonHandler(200, map[string]interface{}{
			"crawl_id": "c1", "nodes": []interface{}{node}, "next_cursor": nil, "total": float64(1),
		}),
	})
	return rs, newTestClient(server), server.Close
}

func TestWaitForCrawl_ReadsResourceCountsOnTheResultAndItsPages(t *testing.T) {
	_, client, done := resourceCountsServer(
		map[string]interface{}{
			"crawl_id": "c1", "status": "completed", "organization_id": testOrgID,
			"total_pages": float64(1), "max_depth_reached": float64(0), "error": nil,
			// outside_pages: on the status only (kobe-scraper a91d6788
			// modules/webgrph/module.py:1275, GAP-R1W-425).
			"resource_bytes":   map[string]interface{}{"document": float64(52340), "script": float64(310200), "data": float64(4100), "outside_pages": float64(34909)},
			"blocked_requests": map[string]interface{}{"images": float64(41), "fonts": float64(6), "tracking": float64(12)},
		},
		map[string]interface{}{
			"id": "1", "url": "https://s.test/", "depth": float64(0), "category": "page", "children_urls": []interface{}{},
			"metadata": map[string]interface{}{
				"title": "Home", "fetch_status": "fetched",
				"resource_bytes":   map[string]interface{}{"document": float64(52340), "script": float64(310200)},
				"blocked_requests": map[string]interface{}{"images": float64(41)},
			},
		},
	)
	defer done()

	result, err := client.Webgrph.WaitForCrawl(context.Background(), "c1", &PollOptions{Interval: time.Millisecond})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := map[string]int{"document": 52340, "script": 310200, "data": 4100, "outside_pages": 34909}; !reflect.DeepEqual(result.ResourceBytes, want) {
		t.Errorf("ResourceBytes = %v, want %v", result.ResourceBytes, want)
	}
	if want := map[string]int{"images": 41, "fonts": 6, "tracking": 12}; !reflect.DeepEqual(result.BlockedRequests, want) {
		t.Errorf("BlockedRequests = %v, want %v", result.BlockedRequests, want)
	}
	if len(result.Pages) != 1 {
		t.Fatalf("expected one page, got %d", len(result.Pages))
	}
	page := result.Pages[0]
	if want := map[string]int{"document": 52340, "script": 310200}; !reflect.DeepEqual(page.ResourceBytes, want) {
		t.Errorf("page ResourceBytes = %v, want %v", page.ResourceBytes, want)
	}
	if want := map[string]int{"images": 41}; !reflect.DeepEqual(page.BlockedRequests, want) {
		t.Errorf("page BlockedRequests = %v, want %v", page.BlockedRequests, want)
	}
}

func TestWaitForCrawl_ResourceCountsNotReportedAreNil(t *testing.T) {
	_, client, done := resourceCountsServer(
		map[string]interface{}{
			"crawl_id": "c1", "status": "completed", "organization_id": testOrgID,
			"total_pages": float64(1), "error": nil, "resource_bytes": nil,
		},
		map[string]interface{}{
			"id": "1", "url": "https://s.test/", "depth": float64(0), "category": "page",
			"metadata": map[string]interface{}{"title": "Home"},
		},
	)
	defer done()

	result, err := client.Webgrph.WaitForCrawl(context.Background(), "c1", &PollOptions{Interval: time.Millisecond})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.ResourceBytes != nil || result.BlockedRequests != nil {
		t.Errorf("expected nil counts, got %v and %v", result.ResourceBytes, result.BlockedRequests)
	}
	if len(result.Pages) != 1 || result.Pages[0].ResourceBytes != nil || result.Pages[0].BlockedRequests != nil {
		t.Errorf("expected one page with nil counts, got %+v", result.Pages)
	}
}
