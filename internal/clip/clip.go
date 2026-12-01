// Package clip reads the clipboard, so TailLAN can spot an invite a
// friend just copied instead of asking them to paste it. It uses the
// tools each OS already has, since TailLAN is built without cgo, and
// fails soft: with no tool, or nothing useful on the clipboard, there
// is simply no invite, and pasting still works.
package clip

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"time"

	"github.com/LaneBirmingham/taillan/internal/invite"
)

// maxText bounds what is read from the clipboard tool. Invite codes
// are a few hundred characters; the message around one is short.
const maxText = 64 << 10

// Read returns the clipboard's text. Tests replace it.
var Read = read

// Invite returns the invite code on the clipboard, if there is a valid
// one. Nothing else on the clipboard is returned or kept.
func Invite(ctx context.Context) (string, bool) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	text, err := Read(ctx)
	if err != nil {
		return "", false
	}
	code, ok := invite.Find(text)
	if !ok {
		return "", false
	}
	if _, err := invite.Decode(code); err != nil {
		return "", false
	}
	return code, true
}

// commands are the ways to print the clipboard, in the order to try.
func commands() [][]string {
	switch runtime.GOOS {
	case "windows":
		return [][]string{{"powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "Get-Clipboard -Raw"}}
	case "darwin":
		return [][]string{{"pbpaste"}}
	}
	var out [][]string
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		out = append(out, []string{"wl-paste", "--no-newline", "--type", "text"})
	}
	if os.Getenv("DISPLAY") != "" {
		out = append(out,
			[]string{"xclip", "-selection", "clipboard", "-out"},
			[]string{"xsel", "--clipboard", "--output"})
	}
	return out
}

func read(ctx context.Context) (string, error) {
	err := errors.New("no way to read the clipboard here")
	for _, c := range commands() {
		bin, lerr := exec.LookPath(c[0])
		if lerr != nil {
			continue
		}
		var out []byte
		if out, err = exec.CommandContext(ctx, bin, c[1:]...).Output(); err == nil {
			if len(out) > maxText {
				out = out[:maxText]
			}
			return string(bytes.TrimSpace(out)), nil
		}
	}
	return "", err
}
