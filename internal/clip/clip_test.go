package clip

import (
	"context"
	"errors"
	"testing"

	"github.com/LaneBirmingham/taillan/internal/invite"
	"github.com/LaneBirmingham/taillan/internal/profile"
)

func TestInvite(t *testing.T) {
	p := &profile.Profile{ID: "factorio", Name: "Factorio", Source: "builtin", Ports: []profile.Port{{Port: 34197, Proto: "udp"}}}
	code, err := invite.New("tcomFwWCCcjS5nKNqAod034nWoJZW0LZqDhhC8U_dKdnDRYQ8uNGFpGQEu", "Lane", p).Encode()
	if err != nil {
		t.Fatal(err)
	}
	old := Read
	defer func() { Read = old }()
	cases := []struct {
		name string
		text string
		err  error
		want string
	}{
		{"the whole invite message", invite.Message("Factorio", code, ""), nil, code},
		{"just the code", code, nil, code},
		{"something else", "my bank password", nil, ""},
		{"a damaged code", "TL1-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", nil, ""},
		{"empty", "", nil, ""},
		{"no clipboard tool", "", errors.New("no clipboard"), ""},
	}
	for _, c := range cases {
		Read = func(context.Context) (string, error) { return c.text, c.err }
		got, ok := Invite(context.Background())
		if got != c.want || ok != (c.want != "") {
			t.Errorf("%s: Invite() = %q, %v; want %q", c.name, got, ok, c.want)
		}
	}
}
