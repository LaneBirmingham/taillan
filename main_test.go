package main

import (
	"flag"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/LaneBirmingham/taillan/internal/control"
	"github.com/LaneBirmingham/taillan/internal/profile"
	"github.com/LaneBirmingham/taillan/internal/session"
)

func newTestFlags() (*flag.FlagSet, *string, *bool, *string) {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	target := fs.String("target", "127.0.0.1", "")
	keep := fs.Bool("keep", false, "")
	display := fs.String("display-name", "", "")
	return fs, target, keep, display
}

func TestParseArgs(t *testing.T) {
	cases := []struct {
		args    []string
		pos     []string
		target  string
		keep    bool
		display string
	}{
		{[]string{"valheim", "--keep"}, []string{"valheim"}, "127.0.0.1", true, ""},
		{[]string{"--keep", "valheim"}, []string{"valheim"}, "127.0.0.1", true, ""},
		{[]string{"--target", "mc", "minecraft"}, []string{"minecraft"}, "mc", false, ""},
		{[]string{"7777/udp", "--target=10.0.0.2", "27015/tcp"}, []string{"7777/udp", "27015/tcp"}, "10.0.0.2", false, ""},
		{[]string{"--keep", "--", "--not-a-flag"}, []string{"--not-a-flag"}, "127.0.0.1", true, ""},
	}
	for _, c := range cases {
		fs, target, keep, display := newTestFlags()
		pos, err := parseArgs(fs, c.args, false)
		if err != nil {
			t.Errorf("%q: %v", c.args, err)
			continue
		}
		if strings.Join(pos, "|") != strings.Join(c.pos, "|") || *target != c.target || *keep != c.keep || *display != c.display {
			t.Errorf("%q: pos %q target %q keep %v display %q", c.args, pos, *target, *keep, *display)
		}
	}
}

func TestFlagsFromEnv(t *testing.T) {
	t.Setenv("TAILLAN_TARGET", "valheim-server")
	t.Setenv("TAILLAN_KEEP", "yes")
	t.Setenv("TAILLAN_DISPLAY_NAME", "Lane's server")
	fs, target, keep, display := newTestFlags()
	if _, err := parseArgs(fs, []string{"valheim"}, true); err != nil {
		t.Fatal(err)
	}
	if *target != "valheim-server" || !*keep || *display != "Lane's server" {
		t.Errorf("from env: target %q keep %v display %q", *target, *keep, *display)
	}

	// The command line wins over the environment.
	fs, target, keep, _ = newTestFlags()
	if _, err := parseArgs(fs, []string{"--target", "10.0.0.5", "--keep=false"}, true); err != nil {
		t.Fatal(err)
	}
	if *target != "10.0.0.5" || *keep {
		t.Errorf("flags didn't override env: target %q keep %v", *target, *keep)
	}

	// Without env, the environment is ignored.
	fs, target, _, _ = newTestFlags()
	parseArgs(fs, nil, false)
	if *target != "127.0.0.1" {
		t.Errorf("env read when it shouldn't be: %q", *target)
	}

	t.Setenv("TAILLAN_KEEP", "maybe")
	fs, _, _, _ = newTestFlags()
	if _, err := parseArgs(fs, nil, true); err == nil || !strings.Contains(err.Error(), "TAILLAN_KEEP") {
		t.Errorf("bad env value: err = %v", err)
	}

	// Kubernetes sets TAILLAN_PORT=tcp://... for a service named
	// taillan; that isn't a setting.
	t.Setenv("TAILLAN_KEEP", "")
	t.Setenv("TAILLAN_TARGET", "tcp://10.96.0.12:47800")
	fs, target, _, _ = newTestFlags()
	if _, err := parseArgs(fs, nil, true); err != nil || *target != "127.0.0.1" {
		t.Errorf("service link not ignored: target %q, err %v", *target, err)
	}
}

func TestEarlier(t *testing.T) {
	now := time.Now()
	a := control.Instance{PID: 9, Started: now}
	b := control.Instance{PID: 3, Started: now.Add(time.Second)}
	c := control.Instance{PID: 4, Started: now.Add(time.Second)}
	if !earlier(a, b) || earlier(b, a) || !earlier(b, c) || earlier(c, b) {
		t.Error("earlier orders by start time, then PID")
	}
}

func TestEnvArg(t *testing.T) {
	t.Setenv("TAILLAN_GAME", " valheim ")
	if g := envArg(nil, "TAILLAN_GAME"); g != "valheim" {
		t.Errorf("from env: %q", g)
	}
	if g := envArg([]string{"7777/udp", "27015/tcp"}, "TAILLAN_GAME"); g != "7777/udp 27015/tcp" {
		t.Errorf("from args: %q", g)
	}
}

func TestParseTargets(t *testing.T) {
	got, err := parseTargets("25566", 1)
	if err != nil || got[0] != 25566 || len(got) != 1 {
		t.Errorf("one port: %v, %v", got, err)
	}
	got, err = parseTargets(" ,8889", 2)
	if err != nil || got[1] != 8889 || len(got) != 1 {
		t.Errorf("second group only: %v, %v", got, err)
	}
	for _, bad := range []string{"0", "70000", "abc", "1,2,3"} {
		if _, err := parseTargets(bad, 2); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestMatchFriend(t *testing.T) {
	friends := []session.FriendStatus{
		{ID: "nodekey:aaaa1111", Name: "Sam"},
		{ID: "nodekey:bbbb2222", Name: "Alex"},
		{ID: "nodekey:bbbb3333", Name: "Alex"},
	}
	if f, err := matchFriend(friends, "sam"); err != nil || f.Name != "Sam" {
		t.Errorf("by name: %v, %v", f, err)
	}
	if f, err := matchFriend(friends, "bbbb3"); err != nil || f.ID != "nodekey:bbbb3333" {
		t.Errorf("by id prefix: %v, %v", f, err)
	}
	if f, err := matchFriend(friends, "nodekey:aaaa1111"); err != nil || f.Name != "Sam" {
		t.Errorf("by full id: %v, %v", f, err)
	}
	if _, err := matchFriend(friends, "alex"); err == nil || !strings.Contains(err.Error(), "use the id") {
		t.Errorf("two friends called Alex: %v", err)
	}
	if _, err := matchFriend(friends, "bbb"); err == nil {
		t.Error("a 3-character id prefix matched")
	}
	if _, err := matchFriend(friends, "Jo"); err == nil || !strings.Contains(err.Error(), "Sam") {
		t.Errorf("unknown friend: %v", err)
	}
	if _, err := matchFriend(nil, "Jo"); err == nil {
		t.Error("matched in an empty room")
	}
}

func TestTerminalSteps(t *testing.T) {
	got := terminalSteps([]string{"Run the server.", "Click Start sharing and send the invite code to your friends."})
	if len(got) != 1 || got[0] != "Run the server." {
		t.Errorf("got %q", got)
	}
	if got := terminalSteps([]string{"Run the server."}); len(got) != 1 {
		t.Errorf("dropped a real step: %q", got)
	}
}

func TestFmtDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{
		12 * time.Second:               "12s",
		12*time.Minute + 3*time.Second: "12m",
		2*time.Hour + 13*time.Minute:   "2h13m",
	} {
		if got := fmtDuration(d); got != want {
			t.Errorf("fmtDuration(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestInviteText(t *testing.T) {
	host := &session.HostStatus{Game: &profile.Profile{Name: "Valheim"}, Invite: "TL1-abc"}
	// The running TailLAN's own message is what gets printed...
	if m := inviteText(&control.State{Host: host, InviteMessage: "its own words"}); m != "its own words" {
		t.Errorf("message = %q", m)
	}
	// ...and an older one, which sends none, still gets a full message.
	m := inviteText(&control.State{Host: host, Download: "https://example.com/dl"})
	for _, want := range []string{"Valheim", "https://example.com/dl", "\nTL1-abc\n", "private"} {
		if !strings.Contains(m, want) {
			t.Errorf("message lacks %q:\n%s", want, m)
		}
	}
}

func TestServiceUnit(t *testing.T) {
	u := serviceUnit("/home/lane/.local/bin/taillan", "/home/lane/.config/taillan", "")
	for _, want := range []string{
		"ExecStart=/home/lane/.local/bin/taillan host %i --keep\n",
		"EnvironmentFile=-/home/lane/.config/taillan/%i.env\n",
		"Restart=on-failure\n",
		"WantedBy=default.target\n",
	} {
		if !strings.Contains(u, want) {
			t.Errorf("unit lacks %q:\n%s", want, u)
		}
	}
	if strings.Contains(u, "TAILLAN_HOME") {
		t.Errorf("unit sets TAILLAN_HOME though none was given:\n%s", u)
	}
	// Awkward paths stay one word, and don't turn into specifiers or
	// variables.
	u = serviceUnit("/opt/my games/100%/tail$lan", "/srv/tail lan", "/srv/tail lan")
	for _, want := range []string{
		`ExecStart="/opt/my games/100%%/tail$$lan" host %i --keep` + "\n",
		"EnvironmentFile=-/srv/tail lan/%i.env\n",
		`Environment="TAILLAN_HOME=/srv/tail lan"` + "\n",
	} {
		if !strings.Contains(u, want) {
			t.Errorf("unit lacks %q:\n%s", want, u)
		}
	}
}

func TestServiceEnv(t *testing.T) {
	env, err := serviceEnv(map[string]string{
		"target":       "192.168.1.20",
		"display-name": `Lane's "big" server`,
		"port":         "7777,8888",
		"print-invite": "false",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"TAILLAN_TARGET=192.168.1.20\n",
		`TAILLAN_DISPLAY_NAME="Lane's \"big\" server"` + "\n",
		"TAILLAN_PORT=7777,8888\n",
		"TAILLAN_PRINT_INVITE=false\n",
	} {
		if !strings.Contains(env, want) {
			t.Errorf("env file lacks %q:\n%s", want, env)
		}
	}
	if _, err := serviceEnv(map[string]string{"display-name": "two\nlines"}); err == nil {
		t.Error("a value with a line break was accepted")
	}
}

func TestServiceGame(t *testing.T) {
	t.Setenv("TAILLAN_HOME", t.TempDir())
	store, err := openStore()
	if err != nil {
		t.Fatal(err)
	}
	if p, err := serviceGame(store, "valheim"); err != nil || p.ID != "valheim" {
		t.Errorf("valheim: %v, %v", p, err)
	}
	if p, err := serviceGame(store, "Factorio"); err != nil || p.ID != "factorio" {
		t.Errorf("by name: %v, %v", p, err)
	}
	// A service is named after a saved game's id.
	for _, bad := range []string{"7777/udp", "minecraft", "no-such-game"} {
		if p, err := serviceGame(store, bad); err == nil {
			t.Errorf("%q: got %s, want an error", bad, p.ID)
		}
	}
}
