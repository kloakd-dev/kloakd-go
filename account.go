package kloakd

import (
	"context"
	"fmt"
	"net/http"
)

// whoamiPath is from the API root, not under the organisation's prefix
// (kobe-scraper kernel/whoami_router.py).
const whoamiPath = "/api/v1/auth/whoami"

// WhoAmI is the organisation an API key acts for (Client.WhoAmI). PlanTier is
// the billing tier every route applies; Credential is "api_key", "test_key"
// or "session".
type WhoAmI struct {
	OrganizationID   string
	OrganizationSlug *string
	OrganizationName *string
	PlanTier         string
	EntitledModules  []string
	Credential       string
	// Raw is the whole response body.
	Raw map[string]interface{}
}

// UsagePeriod is one billing period's data use.
type UsagePeriod struct {
	PeriodStart *string
	PeriodEnd   *string
	GBUsed      float64
}

// Usage is the organisation's data use this billing period (Client.Usage).
// GBLimit and GBRemaining are nil on an unlimited plan; Allowed is false
// when new work would be refused (Reason, for example "gb_exhausted").
// ByKindBytes splits the bytes by kind of work (fetch, crawl, extract, ...).
type Usage struct {
	Tier             string
	Allowed          bool
	Reason           *string
	PeriodStart      *string
	PeriodEnd        *string
	GBUsed           float64
	GBLimit          *float64
	GBRemaining      *float64
	GBPct            *float64
	TopupGBRemaining float64
	ByKindBytes      map[string]int64
	Periods          []UsagePeriod
	// Raw is the whole response body.
	Raw map[string]interface{}
}

func parseWhoAmI(raw map[string]interface{}) *WhoAmI {
	return &WhoAmI{
		OrganizationID:   strField(raw, "organization_id"),
		OrganizationSlug: optStrField(raw, "organization_slug"),
		OrganizationName: optStrField(raw, "organization_name"),
		PlanTier:         strField(raw, "plan_tier"),
		EntitledModules:  strSliceField(raw, "entitled_modules"),
		Credential:       strField(raw, "credential"),
		Raw:              raw,
	}
}

func parseUsage(raw map[string]interface{}) *Usage {
	kinds := map[string]int64{}
	for k, v := range mapField(raw, "by_kind_bytes") {
		if f, ok := v.(float64); ok {
			kinds[k] = int64(f)
		}
	}
	var periods []UsagePeriod
	if list, ok := raw["periods"].([]interface{}); ok {
		for _, item := range list {
			if p, ok := item.(map[string]interface{}); ok {
				periods = append(periods, UsagePeriod{
					PeriodStart: optStrField(p, "period_start"),
					PeriodEnd:   optStrField(p, "period_end"),
					GBUsed:      float64Field(p, "gb_used"),
				})
			}
		}
	}
	return &Usage{
		Tier:             strField(raw, "tier"),
		Allowed:          boolField(raw, "allowed"),
		Reason:           optStrField(raw, "reason"),
		PeriodStart:      optStrField(raw, "period_start"),
		PeriodEnd:        optStrField(raw, "period_end"),
		GBUsed:           float64Field(raw, "gb_used"),
		GBLimit:          optFloatField(raw, "gb_limit"),
		GBRemaining:      optFloatField(raw, "gb_remaining"),
		GBPct:            optFloatField(raw, "gb_pct"),
		TopupGBRemaining: float64Field(raw, "topup_gb_remaining"),
		ByKindBytes:      kinds,
		Periods:          periods,
		Raw:              raw,
	}
}

func (t *transport) whoami(ctx context.Context) (*WhoAmI, error) {
	_, raw, err := t.doURL(ctx, http.MethodGet, t.baseURL+whoamiPath, nil)
	if err != nil {
		return nil, err
	}
	return parseWhoAmI(raw), nil
}

// WhoAmI returns the organisation this API key acts for: its id, slug, name,
// plan (the billing tier every route applies) and modules
// (GET /api/v1/auth/whoami). Not metered.
func (c *Client) WhoAmI(ctx context.Context) (*WhoAmI, error) {
	return c.t.whoami(ctx)
}

// Usage returns the organisation's data use this billing period: GB used,
// the plan's limit, what remains, top-ups and the bytes by kind of work
// (GET activity/usage). Not metered.
func (c *Client) Usage(ctx context.Context) (*Usage, error) {
	raw, err := c.t.get(ctx, "activity/usage", nil)
	if err != nil {
		return nil, err
	}
	return parseUsage(raw), nil
}

// OrganizationID is the organisation this client acts for.
func (c *Client) OrganizationID() string {
	return c.t.organizationID
}

// NewFromAPIKey creates a client for the organisation cfg.APIKey acts for,
// which it asks the API first (GET /api/v1/auth/whoami), so
// cfg.OrganizationID is not needed (it is ignored). An invalid key returns
// *AuthenticationError.
//
//	client, err := kloakd.NewFromAPIKey(ctx, kloakd.Config{APIKey: os.Getenv("KLOAKD_API_KEY")})
func NewFromAPIKey(ctx context.Context, cfg Config) (*Client, error) {
	if cfg.APIKey == "" {
		return nil, fmt.Errorf("kloakd: APIKey is required")
	}
	probeCfg := cfg
	probeCfg.OrganizationID = ""
	me, err := newTransport(probeCfg).whoami(ctx)
	if err != nil {
		return nil, err
	}
	if me.OrganizationID == "" {
		return nil, fmt.Errorf("kloakd: the API named no organisation for this key")
	}
	cfg.OrganizationID = me.OrganizationID
	return New(cfg)
}
