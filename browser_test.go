package kloakd

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type browserFake struct {
	mu    sync.Mutex
	steps []map[string]interface{}
	gets  int
	opens []map[string]interface{}
	// answer is the next step answer; nil means ok with a look.
	answer map[string]interface{}
	closed bool
}

func (f *browserFake) server(t *testing.T) *httptest.Server {
	prefix := "/api/v1/organizations/" + testOrgID + "/browser/sessions"
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		body := map[string]interface{}{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		path := r.URL.Path
		var out interface{}
		switch {
		case r.Method == "POST" && path == prefix:
			f.opens = append(f.opens, body)
			out = map[string]interface{}{
				"session_id": "s1", "status": "starting",
				"connect_url": "wss://api.kloakd.dev/api/v1/browser/sessions/s1/cdp?token=t",
			}
		case r.Method == "GET" && path == prefix+"/s1":
			f.gets++
			out = map[string]interface{}{
				"session_id": "s1", "status": "ready",
				"page": map[string]interface{}{"url": "https://shop.test/", "title": "Shop"},
			}
		case r.Method == "POST" && path == prefix+"/s1/actions":
			f.steps = append(f.steps, body)
			if f.answer != nil {
				out, f.answer = f.answer, nil
				break
			}
			look := map[string]interface{}{"url": "https://shop.test/after", "title": "After"}
			if body["screenshot"] == true {
				look["screenshot"] = base64.StdEncoding.EncodeToString([]byte("PNG!"))
			}
			if body["markdown"] == true {
				look["markdown"] = "# After"
			}
			out = map[string]interface{}{"ok": true, "page": look}
		case r.Method == "DELETE" && path == prefix+"/s1":
			f.closed = true
			out = map[string]interface{}{"session_id": "s1", "status": "closed"}
		default:
			t.Errorf("unexpected %s %s", r.Method, path)
			w.WriteHeader(404)
			return
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
}

func TestBrowser_PageOpensWaitsAndActsLikePlaywright(t *testing.T) {
	f := &browserFake{}
	server := f.server(t)
	defer server.Close()
	c := newTestClient(server)
	c.Browser.poll = time.Millisecond
	ctx := context.Background()

	page, err := c.Browser.Page(ctx, &BrowserOpenOptions{StartURL: "https://shop.test/", Country: "us", CDP: true, CDPProtected: true})
	if err != nil {
		t.Fatal(err)
	}
	if f.gets != 1 || page.Title() != "Shop" || page.URL() != "https://shop.test/" {
		t.Fatalf("open did not wait for the browser: gets=%d look=%v", f.gets, page.Look)
	}
	if page.State["connect_url"] == nil {
		t.Fatal("connect_url was lost while waiting")
	}
	open := f.opens[0]
	if open["start_url"] != "https://shop.test/" || open["country"] != "us" || open["cdp"] != true || open["cdp_protected"] != true {
		t.Fatalf("open body %v", open)
	}

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(page.Fill(ctx, "input[name=q]", "oolong"))
	must(page.Click(ctx, Ref(4)))
	must(page.Press(ctx, "#q", "Enter"))
	_, err = page.SelectOption(ctx, "select#size", "Large")
	must(err)
	must(page.WaitForTimeout(ctx, 10*time.Millisecond))
	text, err := page.Text(ctx)
	must(err)
	png, err := page.Screenshot(ctx, "")
	must(err)
	must(page.Close(ctx))

	want := []map[string]interface{}{
		{"action": "type", "selector": "input[name=q]", "text": "oolong", "clear": true},
		{"action": "click", "ref": float64(4)},
		{"action": "type", "selector": "#q", "text": "", "clear": false},
		{"action": "press", "key": "Enter"},
		{"action": "select", "selector": "select#size", "value": "Large"},
		{"action": "wait", "seconds": 0.1},
		{"action": "observe", "markdown": true},
		{"action": "observe", "screenshot": true},
	}
	if len(f.steps) != len(want) {
		t.Fatalf("steps %v", f.steps)
	}
	for i, w := range want {
		got, _ := json.Marshal(f.steps[i])
		exp, _ := json.Marshal(w)
		if string(got) != string(exp) {
			t.Errorf("step %d: got %s want %s", i, got, exp)
		}
	}
	if text != "# After" || string(png) != "PNG!" || page.Title() != "After" || !f.closed {
		t.Fatalf("text=%q png=%q title=%q closed=%v", text, png, page.Title(), f.closed)
	}
}

func TestBrowser_FailedStepAndApprovalAreTypedErrors(t *testing.T) {
	f := &browserFake{}
	server := f.server(t)
	defer server.Close()
	c := newTestClient(server)
	ctx := context.Background()
	page := newKloakdPage(c.Browser, map[string]interface{}{"session_id": "s1"})

	f.answer = map[string]interface{}{"ok": false, "error": "no element matches", "page": map[string]interface{}{"url": "u"}}
	err := page.Click(ctx, "text=Nope")
	var se *BrowserStepError
	if !errors.As(err, &se) || !strings.Contains(se.Message, "no element") || se.Page["url"] != "u" {
		t.Fatalf("got %T %v", err, err)
	}

	f.answer = map[string]interface{}{"ok": false, "needs_approval": map[string]interface{}{"approval_id": "ap1", "kind": "delete"}}
	err = page.Click(ctx, "text=Delete account")
	var ae *ApprovalRequiredError
	if !errors.As(err, &ae) || ae.ApprovalID != "ap1" || ae.Code != "needs_approval" {
		t.Fatalf("got %T %v", err, err)
	}
	if !errors.As(err, &se) {
		t.Fatal("an approval is also a BrowserStepError")
	}
	// Once approved, the same step goes again with approval_id.
	if _, err := c.Browser.Step(ctx, "s1", "click", map[string]interface{}{"selector": "text=Delete account", "approval_id": ae.ApprovalID}); err != nil {
		t.Fatal(err)
	}
	last := f.steps[len(f.steps)-1]
	if last["approval_id"] != "ap1" || last["selector"] != "text=Delete account" {
		t.Fatalf("re-send %v", last)
	}
}
