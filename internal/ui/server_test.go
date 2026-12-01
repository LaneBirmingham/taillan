package ui

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/LaneBirmingham/taillan/internal/clip"
	"github.com/LaneBirmingham/taillan/internal/config"
	"github.com/LaneBirmingham/taillan/internal/invite"
	"github.com/LaneBirmingham/taillan/internal/profile"
	"github.com/LaneBirmingham/taillan/internal/session"
)

func newTestApp(t *testing.T) (*App, *httptest.Server) {
	t.Helper()
	t.Setenv("TAILLAN_HOME", t.TempDir())
	store, err := profile.NewStore(config.GamesDir())
	if err != nil {
		t.Fatal(err)
	}
	settings, _ := config.Load()
	a := NewApp(store, session.NewLogBuffer(nil), settings)
	srv := httptest.NewServer(nil)
	a.URL = srv.URL
	srv.Config.Handler = a.Handler()
	t.Cleanup(srv.Close)
	return a, srv
}

func TestAuthAndGuards(t *testing.T) {
	a, srv := newTestApp(t)
	cookie := &http.Cookie{Name: "taillan", Value: a.Token}
	do := func(method, path, origin, host string, withCookie bool) int {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader("{}"))
		if withCookie {
			req.AddCookie(cookie)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if host != "" {
			req.Host = host
		}
		resp, err := http.DefaultTransport.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	self := strings.TrimPrefix(srv.URL, "http://")
	cases := []struct {
		name                 string
		method, path, origin string
		host                 string
		cookie               bool
		want                 int
	}{
		{"state with cookie", "GET", "/api/state", "", "", true, 200},
		{"state without cookie", "GET", "/api/state", "", "", false, 403},
		{"page without cookie", "GET", "/", "", "", false, 403},
		{"bad launch token", "GET", "/?t=wrong", "", "", false, 403},
		{"good launch token", "GET", "/?t=" + a.Token, "", "", false, 302},
		{"cross-site POST", "POST", "/api/host/stop", "http://evil.example", "", true, 403},
		{"same-origin POST", "POST", "/api/host/stop", "http://" + self, "", true, 200},
		{"DNS rebinding", "GET", "/api/state", "", "evil.example:80", true, 403},
		{"ping needs token", "GET", "/api/ping", "", "", false, 403},
		{"ping with token", "GET", "/api/ping?t=" + a.Token, "", "", false, 200},
		{"static asset", "GET", "/app.js", "", "", true, 200},
	}
	for _, c := range cases {
		if got := do(c.method, c.path, c.origin, c.host, c.cookie); got != c.want {
			t.Errorf("%s: status %d, want %d", c.name, got, c.want)
		}
	}
}

func TestResolveGame(t *testing.T) {
	a, _ := newTestApp(t)
	p, err := a.ResolveGame("valheim", "", "", "64738")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Ports) != 2 || p.Ports[1].Port != 64738 || p.Ports[1].Label != "Extra" {
		t.Errorf("extra ports not added: %+v", p.Ports)
	}
	if a.Store.Get("valheim").Ports[0].Port != 2456 || len(a.Store.Get("valheim").Ports) != 1 {
		t.Error("ResolveGame modified the stored profile")
	}
	p, err = a.ResolveGame("custom", "Space Haven", "7777/udp", "")
	if err != nil || p.ID != "space-haven" || p.Ports[0].Proto != "udp" {
		t.Errorf("custom: %+v, %v", p, err)
	}
	if _, err := a.ResolveGame("custom", "x", "nope", ""); err == nil {
		t.Error("bad ports accepted")
	}
	if _, err := a.ResolveGame("not-a-game", "", "", ""); err == nil {
		t.Error("unknown game accepted")
	}
}

// TestOneSessionAtATime checks that while a session is starting (which
// takes seconds), no second one can start alongside it, and that
// stopping during startup stops the session once it's up instead of
// leaving it running unseen.
func TestOneSessionAtATime(t *testing.T) {
	a, srv := newTestApp(t)
	code, err := invite.New("tc-test", "Sam", a.Store.Get("valheim")).Encode()
	if err != nil {
		t.Fatal(err)
	}
	if err := a.claimStart(); err != nil {
		t.Fatal(err)
	}
	if a.Idle(-time.Second) {
		t.Error("app idle while a session is starting")
	}
	body, _ := json.Marshal(map[string]string{"code": code})
	req, _ := http.NewRequest("POST", srv.URL+"/api/join", strings.NewReader(string(body)))
	req.AddCookie(&http.Cookie{Name: "taillan", Value: a.Token})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	msg, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(msg), "already starting") {
		t.Errorf("second session while starting: %d %s", resp.StatusCode, msg)
	}
	if err := a.claimStart(); err == nil {
		t.Error("claimed the session slot twice")
	}

	// Stop while starting: the session that finishes starting is
	// not kept.
	a.Shutdown()
	if a.finishStart(func() { t.Error("stopped session was recorded") }) {
		t.Error("finishStart kept a session stopped during startup")
	}
	if err := a.claimStart(); err != nil {
		t.Errorf("slot not released: %v", err)
	}
	if !a.finishStart(nil) {
		t.Error("finishStart dropped a session nobody stopped")
	}
}

// TestHeadless checks that a terminal session's API ("taillan host"
// and "taillan join") serves no pages, keeps the same guards, and only
// listens on loopback.
func TestHeadless(t *testing.T) {
	a, srv := newTestApp(t)
	a.Headless = true
	get := func(path string, withCookie bool) int {
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		if withCookie {
			req.AddCookie(&http.Cookie{Name: "taillan", Value: a.Token})
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	for path, want := range map[string]int{"/": 404, "/app.js": 404, "/?t=" + a.Token: 404} {
		if got := get(path, true); got != want {
			t.Errorf("GET %s: %d, want %d", path, got, want)
		}
	}
	if got := get("/api/state", true); got != 200 {
		t.Errorf("API with cookie: %d", got)
	}
	if got := get("/api/state", false); got != 403 {
		t.Errorf("API without cookie: %d", got)
	}

	for _, addr := range []string{"0.0.0.0:0", "192.0.2.1:0", "[::]:0", "localhost:0"} {
		if ln, err := a.ListenAddr(addr); err == nil {
			ln.Close()
			t.Errorf("listened on %s", addr)
		}
	}
	ln, err := a.ListenAddr("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln.Close()
	if !strings.HasPrefix(a.URL, "http://127.0.0.1:") {
		t.Errorf("URL = %q", a.URL)
	}
}

// apiCall calls the app's API as its own window would, and decodes the
// JSON answer into out.
func apiCall(t *testing.T, a *App, srv *httptest.Server, method, path string, body, out any) int {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = strings.NewReader(string(b))
	}
	req, _ := http.NewRequest(method, srv.URL+path, rd)
	req.AddCookie(&http.Cookie{Name: "taillan", Value: a.Token})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
	}
	return resp.StatusCode
}

// TestClipboardInvite checks that the window is only ever told about a
// valid invite on the clipboard, never anything else that was copied,
// and that it takes the session cookie to ask.
func TestClipboardInvite(t *testing.T) {
	a, srv := newTestApp(t)
	code, err := invite.New("tc-test", "Sam", a.Store.Get("valheim")).Encode()
	if err != nil {
		t.Fatal(err)
	}
	old := clip.Read
	defer func() { clip.Read = old }()
	copied := ""
	clip.Read = func(context.Context) (string, error) { return copied, nil }

	resp, err := http.Get(srv.URL + "/api/clipboard")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("clipboard without the cookie: %d", resp.StatusCode)
	}
	for text, want := range map[string]string{
		"a password someone copied":           "",
		"Come play!\n" + code + "\n(private)": code,
		"TL1-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA": "",
	} {
		copied = text
		var got map[string]string
		if status := apiCall(t, a, srv, "GET", "/api/clipboard", nil, &got); status != 200 {
			t.Fatalf("clipboard: status %d", status)
		}
		if got["code"] != want || len(got) > 1 {
			t.Errorf("clipboard %q: answered %v, want code %q only", text, got, want)
		}
	}
	// A terminal session has no window to offer an invite in.
	copied, a.Headless = code, true
	var got map[string]string
	apiCall(t, a, srv, "GET", "/api/clipboard", nil, &got)
	if len(got) != 0 {
		t.Errorf("headless clipboard answered %v", got)
	}
}

// TestRememberKeptInvites checks that only invites that keep working
// are remembered for "Play again", and that they can be forgotten.
func TestRememberKeptInvites(t *testing.T) {
	a, srv := newTestApp(t)
	p := a.Store.Get("valheim")
	once := invite.New("tc-once", "Sam", p)
	a.remember(once, p)
	var list []RecentGame
	apiCall(t, a, srv, "GET", "/api/recent", nil, &list)
	if len(list) != 0 {
		t.Fatalf("a one-session invite was remembered: %+v", list)
	}
	kept := invite.New("tc-kept", "Sam", p)
	kept.Keep = true
	a.remember(kept, p)
	apiCall(t, a, srv, "GET", "/api/recent", nil, &list)
	if len(list) != 1 || list[0].Addr != "tc-kept" || list[0].HostName != "Sam" || list[0].GameName != "Valheim" {
		t.Fatalf("recent = %+v", list)
	}
	// The remembered code is the invite itself.
	if inv, err := invite.Decode(list[0].Code); err != nil || inv.Addr != "tc-kept" || !inv.Keep {
		t.Errorf("remembered code decodes to %+v, %v", inv, err)
	}
	if status := apiCall(t, a, srv, "POST", "/api/recent/forget", map[string]string{"addr": "tc-kept"}, nil); status != 200 {
		t.Errorf("forget: status %d", status)
	}
	apiCall(t, a, srv, "GET", "/api/recent", nil, &list)
	if len(list) != 0 {
		t.Errorf("after forgetting: %+v", list)
	}
}

// TestInviteMessageInState checks the message for friends is only in
// the state while a game is shared.
func TestInviteMessageInState(t *testing.T) {
	a, srv := newTestApp(t)
	var st State
	apiCall(t, a, srv, "GET", "/api/state", nil, &st)
	if st.InviteMessage != "" {
		t.Errorf("idle state has an invite message: %q", st.InviteMessage)
	}
}
