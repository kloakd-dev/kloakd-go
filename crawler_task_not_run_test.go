package kloakd

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

// Fetchyr's 503 for a task no crawler ran (kobe-scraper
// modules/fetchyr/router.py _not_run, GAP-R1W-453): detail is an object
// {"error": "crawler_task_not_run", "reason", "message"}.
func notRunHandler(reason, message string) http.HandlerFunc {
	return jsonHandler(503, map[string]interface{}{
		"detail": map[string]interface{}{"error": "crawler_task_not_run", "reason": reason, "message": message},
	})
}

func TestCrawlerTaskNotRun_ObjectDetail(t *testing.T) {
	const msg = "No crawler was free to run this request; try again shortly"
	calls := map[string]func(c *Client) error{
		"POST fetchyr/authenticate": func(c *Client) error {
			_, err := c.Fetchyr.Authenticate(context.Background(), "acme", "https://example.com/login")
			return err
		},
		"POST fetchyr/form/detect": func(c *Client) error {
			_, err := c.Fetchyr.DetectForms(context.Background(), "https://example.com/", "")
			return err
		},
		"POST fetchyr/form/fill": func(c *Client) error {
			_, err := c.Fetchyr.FillForm(context.Background(), "https://example.com/", map[string]string{"q": "x"}, "")
			return err
		},
	}
	for route, call := range calls {
		t.Run(route, func(t *testing.T) {
			_, server := newRouteServer(map[string]http.HandlerFunc{route: notRunHandler("no_crawler_free", msg)})
			defer server.Close()
			err := call(newTestClient(server))
			var nr *CrawlerTaskNotRunError
			if !errors.As(err, &nr) {
				t.Fatalf("want *CrawlerTaskNotRunError, got %T: %v", err, err)
			}
			if nr.StatusCode != 503 || nr.Code != CrawlerTaskNotRunCode || nr.Reason != "no_crawler_free" || nr.Message != msg {
				t.Errorf("unexpected error: %+v", nr)
			}
			var api *ApiError
			if !errors.As(err, &api) || api.StatusCode != 503 || api.Message != msg {
				t.Errorf("errors.As *ApiError: %+v", api)
			}
			if shouldRetry(http.MethodPost, err) {
				t.Error("a POST's crawler_task_not_run must not be retried")
			}
		})
	}
}

func TestCrawlerTaskNotRun_StringDetailStillReadsAsText(t *testing.T) {
	_, server := newRouteServer(map[string]http.HandlerFunc{
		"POST fetchyr/authenticate": jsonHandler(503, map[string]interface{}{"detail": "authenticate did not run on a crawler"}),
	})
	defer server.Close()
	_, err := newTestClient(server).Fetchyr.Authenticate(context.Background(), "acme", "https://example.com/login")
	var nr *CrawlerTaskNotRunError
	if errors.As(err, &nr) {
		t.Fatalf("a string detail is not a CrawlerTaskNotRunError: %v", err)
	}
	var api *ApiError
	if !errors.As(err, &api) || api.StatusCode != 503 || api.Message != "authenticate did not run on a crawler" {
		t.Errorf("unexpected error %T: %v", err, err)
	}
}
