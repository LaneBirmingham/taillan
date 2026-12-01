package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{
		"  Lane's   server ":    "Lane's server",
		"":                      "",
		"   ":                   "",
		strings.Repeat("é", 50): strings.Repeat("é", 40),
	} {
		if got := CleanName(in); got != want {
			t.Errorf("CleanName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDefaultNameSkipsContainerIDs(t *testing.T) {
	if !containerID.MatchString("3f4e8a9b2c1d") || containerID.MatchString("lanes-pc") {
		t.Error("container id pattern")
	}
	if n := defaultName(); n == "" || systemUsers[strings.ToLower(n)] {
		t.Errorf("defaultName() = %q", n)
	}
}

func TestRecent(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TAILLAN_HOME", dir)
	if got := LoadRecent(); len(got) != 0 {
		t.Fatalf("fresh folder has %d recent games", len(got))
	}
	for i := range MaxRecent + 3 {
		if err := AddRecent(Recent{Code: "TL1-x", Addr: "tc" + strconv.Itoa(i), GameName: "Game"}); err != nil {
			t.Fatal(err)
		}
	}
	// Joining a remembered game again moves it to the front, once.
	if err := AddRecent(Recent{Code: "TL1-new", Addr: "tc5", HostName: "Sam", GameName: "Game"}); err != nil {
		t.Fatal(err)
	}
	got := LoadRecent()
	if len(got) != MaxRecent || got[0].Addr != "tc5" || got[0].Code != "TL1-new" {
		t.Fatalf("recent = %d entries, first %+v", len(got), got[0])
	}
	for _, r := range got[1:] {
		if r.Addr == "tc5" {
			t.Error("the same host is listed twice")
		}
	}
	// The codes are secrets: only this user may read the file.
	if runtime.GOOS != "windows" {
		st, err := os.Stat(filepath.Join(dir, "recent.json"))
		if err != nil || st.Mode().Perm() != 0o600 {
			t.Errorf("recent.json mode %v, err %v", st.Mode().Perm(), err)
		}
	}
	if err := ForgetRecent("tc5"); err != nil {
		t.Fatal(err)
	}
	if got := LoadRecent(); len(got) != MaxRecent-1 || got[0].Addr == "tc5" {
		t.Errorf("after forgetting: %d entries, first %+v", len(got), got[0])
	}
}
