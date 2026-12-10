package kloakd

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Tests for WhoAmI, Usage and NewFromAPIKey (SDK end-to-end test,
// 10 Dec 2026; GAP-SDK-38).

var meBody = map[string]interface{}{
	"organization_id": testOrgID, "organization_slug": "acme-org", "organization_name": "Acme",
	"plan_tier": "pro", "entitled_modules": []interface{}{"evadr", "webgrph"}, "credential": "api_key",
}

var usedBody = map[string]interface{}{
	"tier": "pro", "allowed": true, "reason": nil,
	"period_start": "2026-12-04T22:34:20+00:00", "period_end": "2027-01-04T22:34:20+00:00",
	"gb_used": 0.000768, "gb_limit": 10.0, "gb_remaining": 9.999232, "gb_pct": 0.0,
	"topup_gb_remaining": 0.0, "by_kind_bytes": map[string]interface{}{"crawl": 727459, "fetch": 12551},
	"periods": []interface{}{map[string]interface{}{"period_start": "2026-12-04T22:34:20+00:00",
		"period_end": "2027-01-04T22:34:20+00:00", "gb_used": 0.000768}},
}

func accountServer(t *testing.T, orgHeaders *[]string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*orgHeaders = append(*orgHeaders, r.Header.Get("X-Kloakd-Organization"))
		switch r.URL.Path {
		case "/api/v1/auth/whoami":
			jsonHandler(200, meBody)(w, r)
		case "/api/v1/organizations/" + testOrgID + "/activity/usage":
			jsonHandler(200, usedBody)(w, r)
		default:
			w.WriteHeader(404)
		}
	}))
}

func TestWhoAmIAndUsage(t *testing.T) {
	var seen []string
	srv := accountServer(t, &seen)
	defer srv.Close()
	c := newTestClient(srv)
	me, err := c.WhoAmI(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if me.OrganizationID != testOrgID || me.PlanTier != "pro" || me.Credential != "api_key" ||
		len(me.EntitledModules) != 2 || *me.OrganizationSlug != "acme-org" {
		t.Fatalf("whoami: %+v", me)
	}
	used, err := c.Usage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if used.GBUsed != 0.000768 || used.GBLimit == nil || *used.GBLimit != 10 || !used.Allowed ||
		used.ByKindBytes["crawl"] != 727459 || len(used.Periods) != 1 || used.Reason != nil {
		t.Fatalf("usage: %+v", used)
	}
}

func TestUsageWithoutALimitIsNil(t *testing.T) {
	body := map[string]interface{}{}
	for k, v := range usedBody {
		body[k] = v
	}
	body["gb_limit"], body["gb_remaining"] = nil, nil
	srv := httptest.NewServer(jsonHandler(200, body))
	defer srv.Close()
	used, err := newTestClient(srv).Usage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if used.GBLimit != nil || used.GBRemaining != nil {
		t.Fatalf("usage: %+v", used)
	}
}

func TestNewFromAPIKey(t *testing.T) {
	var seen []string
	srv := accountServer(t, &seen)
	defer srv.Close()
	c, err := NewFromAPIKey(context.Background(), Config{APIKey: testAPIKey, BaseURL: srv.URL,
		MaxRetries: -1, HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	if c.OrganizationID() != testOrgID {
		t.Fatalf("org %q", c.OrganizationID())
	}
	if _, err := c.Usage(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 2 || seen[0] != "" || seen[1] != testOrgID {
		t.Fatalf("X-Kloakd-Organization headers: %q", seen)
	}
}

func TestNewFromAPIKeyBadKey(t *testing.T) {
	srv := httptest.NewServer(jsonHandler(401, map[string]interface{}{
		"detail": map[string]interface{}{"error": "invalid_api_key", "message": "Invalid API key"}}))
	defer srv.Close()
	_, err := NewFromAPIKey(context.Background(), Config{APIKey: "sk-live-nope", BaseURL: srv.URL,
		MaxRetries: -1, HTTPClient: srv.Client()})
	var auth *AuthenticationError
	if !errorsAs(err, &auth) {
		t.Fatalf("want AuthenticationError, got %v", err)
	}
	if _, err := NewFromAPIKey(context.Background(), Config{}); err == nil {
		t.Fatal("an empty key must be refused")
	}
}
