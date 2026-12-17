package kloakd

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// Browser sessions, and a Playwright-like page over them (0.9.0).
//
// A browser session is a real browser on Kloakd's crawlers, through a
// residential exit, that you drive one step at a time (kobe-scraper
// api/v1/browser_sessions.py, POST/GET/DELETE browser/sessions[/{id}][/actions]).
//
// Client.Browser.Page opens one and returns a *KloakdPage with the common
// calls of a Playwright Page (Goto, Click, Fill, Type, Press, SelectOption,
// Title, URL, Screenshot, GoBack, WaitForTimeout, Close), so moving a script
// off its own Playwright is mostly a change of calls. Each call is one
// Kloakd step: Kloakd's own browser does the work and sends none of the
// commands bot checks detect in a client's own CDP connection.
//
//	page, err := client.Browser.Page(ctx, &kloakd.BrowserOpenOptions{StartURL: "https://example.com"})
//	if err != nil { ... }
//	defer page.Close(ctx)
//	_ = page.Fill(ctx, "input[name=q]", "oolong")
//	_ = page.Click(ctx, "text=Search")
//	fmt.Println(page.Title())

const (
	browserSessions = "browser/sessions"
	// browserOpenWait is how long Open waits for a browser still starting.
	browserOpenWait = 120 * time.Second
	browserPollStep = 2 * time.Second
	refPrefix       = "ref="
)

// Ref is the selector for element number n of the last look (the API's
// ref). Every other selector is a Playwright selector (CSS, text=, xpath=,
// role=), sent as the step's selector.
func Ref(n int) string { return refPrefix + strconv.Itoa(n) }

// BrowserStepError is a step the browser could not do (ok: false): the
// element was not there, a page refused, a robots.txt stop. Page is the
// look after it, when the API sent one.
type BrowserStepError struct {
	KloakdError
	Page map[string]interface{}
}

func (e *BrowserStepError) Error() string {
	return "BrowserStepError: " + e.Message
}

// ApprovalRequiredError is a step that pays or deletes: a person must
// approve it first in the Kloakd dashboard (Browser sessions). Send the same
// step again with "approval_id" once approved.
type ApprovalRequiredError struct {
	BrowserStepError
	ApprovalID string
	Approval   map[string]interface{}
}

func (e *ApprovalRequiredError) Error() string {
	return "ApprovalRequiredError: " + e.Message
}

// As makes an ApprovalRequiredError also a *BrowserStepError for errors.As.
func (e *ApprovalRequiredError) As(target interface{}) bool {
	if be, ok := target.(**BrowserStepError); ok {
		*be = &e.BrowserStepError
		return true
	}
	return false
}

// BrowserOpenOptions are the API's options for a new session.
type BrowserOpenOptions struct {
	// StartURL is where the browser opens; a blank page when empty.
	StartURL string
	// Country is the exit country (ISO 3166 alpha-2).
	Country string
	// IdleS closes the session after this many seconds without a step
	// (API default 120); DeadlineS after this many seconds in all (600).
	IdleS     int
	DeadlineS int
	// SessionArtifactID is a saved Fetchyr login: the session opens signed in.
	SessionArtifactID string
	// AutoDismiss closes cookie banners and pop-ups (API default true).
	AutoDismiss *bool
	// CDP also gives a connect_url for your own Playwright, Puppeteer,
	// Stagehand or Browser Use client; CDPProtected holds back the commands
	// bot checks look for on that connection.
	CDP          bool
	CDPProtected bool
	// RobotsAcknowledgedHosts acknowledges robots.txt stops for the session.
	RobotsAcknowledgedHosts []string
	// Extra holds any other API field, sent as given.
	Extra map[string]interface{}
	// Wait is how long Open waits for a browser still starting (default
	// 120 s; a negative value does not wait).
	Wait time.Duration
}

func (o *BrowserOpenOptions) body() map[string]interface{} {
	body := map[string]interface{}{}
	if o == nil {
		return body
	}
	for k, v := range o.Extra {
		body[k] = v
	}
	if o.StartURL != "" {
		body["start_url"] = o.StartURL
	}
	if o.Country != "" {
		body["country"] = o.Country
	}
	if o.IdleS > 0 {
		body["idle_s"] = o.IdleS
	}
	if o.DeadlineS > 0 {
		body["deadline_s"] = o.DeadlineS
	}
	if o.SessionArtifactID != "" {
		body["session_artifact_id"] = o.SessionArtifactID
	}
	if o.AutoDismiss != nil {
		body["auto_dismiss"] = *o.AutoDismiss
	}
	if o.CDP {
		body["cdp"] = true
	}
	if o.CDPProtected {
		body["cdp_protected"] = true
	}
	applyRobotsAck(body, o.RobotsAcknowledgedHosts)
	return body
}

// BrowserNamespace is Client.Browser: open, drive and close browser sessions.
type BrowserNamespace struct {
	t    *transport
	poll time.Duration // tests shorten it
}

// Open opens a session (POST browser/sessions) and waits until it is ready,
// keeping the connect_* fields of a CDP session.
func (b *BrowserNamespace) Open(ctx context.Context, opts *BrowserOpenOptions) (map[string]interface{}, error) {
	state, err := b.t.request(ctx, http.MethodPost, browserSessions, opts.body(), nil)
	if err != nil {
		return nil, err
	}
	wait := browserOpenWait
	if opts != nil && opts.Wait != 0 {
		wait = opts.Wait
	}
	step := b.poll
	if step == 0 {
		step = browserPollStep
	}
	end := time.Now().Add(wait)
	for str(state, "status") == "starting" && time.Now().Before(end) {
		select {
		case <-ctx.Done():
			return state, ctx.Err()
		case <-time.After(step):
		}
		next, err := b.Get(ctx, str(state, "session_id"))
		if err != nil {
			return nil, err
		}
		for k, v := range state {
			if strings.HasPrefix(k, "connect_") {
				if _, ok := next[k]; !ok {
					next[k] = v
				}
			}
		}
		state = next
	}
	return state, nil
}

// Get is the session's state (GET browser/sessions/{id}).
func (b *BrowserNamespace) Get(ctx context.Context, sessionID string) (map[string]interface{}, error) {
	return b.t.get(ctx, pathf("browser/sessions/%s", sessionID), nil)
}

// Step does one step (POST browser/sessions/{id}/actions): observe, goto,
// click, type, press, scroll, select, back, wait. args are the step's
// fields; a "selector" made with Ref is sent as ref. It returns the answer
// with the new look under "page", or a *BrowserStepError
// (*ApprovalRequiredError for a step a person must approve).
func (b *BrowserNamespace) Step(ctx context.Context, sessionID, action string, args map[string]interface{}) (map[string]interface{}, error) {
	body := map[string]interface{}{"action": action}
	for k, v := range args {
		if v == nil {
			continue
		}
		body[k] = v
	}
	if sel, ok := body["selector"].(string); ok {
		if n, err := strconv.Atoi(strings.TrimPrefix(sel, refPrefix)); err == nil && strings.HasPrefix(sel, refPrefix) {
			delete(body, "selector")
			body["ref"] = n
		} else if sel == "" {
			delete(body, "selector")
		}
	}
	out, err := b.t.request(ctx, http.MethodPost, pathf("browser/sessions/%s/actions", sessionID), body, nil)
	if err != nil {
		return nil, err
	}
	return checkedStep(out)
}

// Close ends the session (DELETE browser/sessions/{id}).
func (b *BrowserNamespace) Close(ctx context.Context, sessionID string) (map[string]interface{}, error) {
	return b.t.request(ctx, http.MethodDelete, pathf("browser/sessions/%s", sessionID), nil, nil)
}

// Page opens a session and returns it as a *KloakdPage.
func (b *BrowserNamespace) Page(ctx context.Context, opts *BrowserOpenOptions) (*KloakdPage, error) {
	state, err := b.Open(ctx, opts)
	if err != nil {
		return nil, err
	}
	return newKloakdPage(b, state), nil
}

func checkedStep(out map[string]interface{}) (map[string]interface{}, error) {
	if ok, isBool := out["ok"].(bool); !isBool || ok {
		return out, nil
	}
	page, _ := out["page"].(map[string]interface{})
	if approval, ok := out["needs_approval"].(map[string]interface{}); ok {
		kind := str(approval, "kind")
		if kind == "" {
			kind = "this step"
		}
		id := fmt.Sprint(approval["approval_id"])
		return nil, &ApprovalRequiredError{
			BrowserStepError: BrowserStepError{
				KloakdError: KloakdError{
					Message: fmt.Sprintf("%s needs a person's approval in the Kloakd dashboard (approval %s)", kind, id),
					Code:    "needs_approval",
				},
				Page: page,
			},
			ApprovalID: id,
			Approval:   approval,
		}
	}
	msg := str(out, "error")
	if msg == "" {
		msg = "the step failed"
	}
	return nil, &BrowserStepError{KloakdError: KloakdError{Message: msg, Code: "step_failed"}, Page: page}
}

func str(m map[string]interface{}, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

// KloakdPage is a Kloakd browser session with the common calls of a
// Playwright Page. A selector is a Playwright selector (CSS, text=,
// xpath=, role=) or Ref(n), an element number from the last look.
type KloakdPage struct {
	SessionID string
	// State is the session as Open returned it (connect_url for a CDP session).
	State map[string]interface{}
	// Look is the page as the last step saw it (url, title, elements, outline).
	Look     map[string]interface{}
	Keyboard *Keyboard

	browser *BrowserNamespace
}

// Keyboard is KloakdPage.Keyboard.
type Keyboard struct{ page *KloakdPage }

// Press presses key (e.g. "Enter") on the focused element.
func (k *Keyboard) Press(ctx context.Context, key string) error {
	_, err := k.page.step(ctx, "press", "", map[string]interface{}{"key": key})
	return err
}

func newKloakdPage(b *BrowserNamespace, state map[string]interface{}) *KloakdPage {
	p := &KloakdPage{SessionID: str(state, "session_id"), State: state, browser: b}
	p.Look, _ = state["page"].(map[string]interface{})
	if p.Look == nil {
		p.Look = map[string]interface{}{}
	}
	p.Keyboard = &Keyboard{page: p}
	return p
}

func (p *KloakdPage) step(ctx context.Context, action, selector string, args map[string]interface{}) (map[string]interface{}, error) {
	if args == nil {
		args = map[string]interface{}{}
	}
	if selector != "" {
		args["selector"] = selector
	}
	out, err := p.browser.Step(ctx, p.SessionID, action, args)
	if err != nil {
		return nil, err
	}
	if look, ok := out["page"].(map[string]interface{}); ok {
		p.Look = look
	}
	return out, nil
}

func (p *KloakdPage) lookAfter(ctx context.Context, action string, args map[string]interface{}) (map[string]interface{}, error) {
	if _, err := p.step(ctx, action, "", args); err != nil {
		return nil, err
	}
	return p.Look, nil
}

// Goto goes to url and returns the new look.
func (p *KloakdPage) Goto(ctx context.Context, url string) (map[string]interface{}, error) {
	return p.lookAfter(ctx, "goto", map[string]interface{}{"url": url})
}

// GoBack goes back one page.
func (p *KloakdPage) GoBack(ctx context.Context) (map[string]interface{}, error) {
	return p.lookAfter(ctx, "back", nil)
}

// Reload loads the current URL again.
func (p *KloakdPage) Reload(ctx context.Context) (map[string]interface{}, error) {
	return p.Goto(ctx, p.URL())
}

// Click clicks the element.
func (p *KloakdPage) Click(ctx context.Context, selector string) error {
	_, err := p.step(ctx, "click", selector, nil)
	return err
}

// Fill clears the field, then types value into it.
func (p *KloakdPage) Fill(ctx context.Context, selector, value string) error {
	_, err := p.step(ctx, "type", selector, map[string]interface{}{"text": value, "clear": true})
	return err
}

// Type types text after what the field holds.
func (p *KloakdPage) Type(ctx context.Context, selector, text string) error {
	_, err := p.step(ctx, "type", selector, map[string]interface{}{"text": text, "clear": false})
	return err
}

// Press focuses the element (a click into it), then presses key.
func (p *KloakdPage) Press(ctx context.Context, selector, key string) error {
	if _, err := p.step(ctx, "type", selector, map[string]interface{}{"text": "", "clear": false}); err != nil {
		return err
	}
	return p.Keyboard.Press(ctx, key)
}

// SelectOption chooses the option with this label (or value).
func (p *KloakdPage) SelectOption(ctx context.Context, selector, value string) ([]string, error) {
	if _, err := p.step(ctx, "select", selector, map[string]interface{}{"value": value}); err != nil {
		return nil, err
	}
	return []string{value}, nil
}

// Scroll scrolls the page ("up" or "down"), or the element when selector is set.
func (p *KloakdPage) Scroll(ctx context.Context, direction, selector string) error {
	if direction == "" {
		direction = "down"
	}
	_, err := p.step(ctx, "scroll", selector, map[string]interface{}{"direction": direction})
	return err
}

// WaitForTimeout waits in the browser for d (at least 0.1 s).
func (p *KloakdPage) WaitForTimeout(ctx context.Context, d time.Duration) error {
	s := d.Seconds()
	if s < 0.1 {
		s = 0.1
	}
	_, err := p.step(ctx, "wait", "", map[string]interface{}{"seconds": s})
	return err
}

// URL is the page's address at the last look.
func (p *KloakdPage) URL() string { return str(p.Look, "url") }

// Title is the page's title at the last look.
func (p *KloakdPage) Title() string { return str(p.Look, "title") }

// Text is the page's visible text as Markdown.
func (p *KloakdPage) Text(ctx context.Context) (string, error) {
	look, err := p.lookAfter(ctx, "observe", map[string]interface{}{"markdown": true})
	if err != nil {
		return "", err
	}
	return str(look, "markdown"), nil
}

// Screenshot is the viewport as PNG bytes, also written to path when it is
// not empty.
func (p *KloakdPage) Screenshot(ctx context.Context, path string) ([]byte, error) {
	look, err := p.lookAfter(ctx, "observe", map[string]interface{}{"screenshot": true})
	if err != nil {
		return nil, err
	}
	png, err := base64.StdEncoding.DecodeString(str(look, "screenshot"))
	if err != nil {
		return nil, fmt.Errorf("kloakd: screenshot: %w", err)
	}
	if path != "" {
		if err := os.WriteFile(path, png, 0o644); err != nil {
			return nil, err
		}
	}
	return png, nil
}

// Observe looks again: the page's numbered elements and outline.
func (p *KloakdPage) Observe(ctx context.Context) (map[string]interface{}, error) {
	return p.lookAfter(ctx, "observe", nil)
}

// Close ends the session.
func (p *KloakdPage) Close(ctx context.Context) error {
	_, err := p.browser.Close(ctx, p.SessionID)
	return err
}
