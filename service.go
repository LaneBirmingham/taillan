package main

// "taillan service": share a game at every boot, as a systemd user
// service, without writing unit files by hand. It needs no root.

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/LaneBirmingham/taillan/internal/config"
	"github.com/LaneBirmingham/taillan/internal/profile"
	"github.com/LaneBirmingham/taillan/internal/session"
)

const serviceUsage = `Share a game at every boot, as a background service (Linux with systemd; no root needed).

Usage:
  taillan service install <game> [flags]   start sharing now and at every boot
  taillan service remove <game>            stop, and don't start again
  taillan service list                     the games set up this way

"install" takes the flags of "taillan host" (--target, --port, --extra,
--display-name, --invite-file, --print-invite), and always keeps the same
invite code. Run it again to change them.

Examples:
  taillan service install valheim
  taillan service install minecraft-java --target 192.168.1.20 --display-name "Lane's server"

While it runs: taillan status, taillan invite, taillan lock, taillan kick <name>.
Other setups (Docker, Kubernetes, a system-wide unit): docs/server.md.
`

// serviceName is the systemd unit for a game: an instance of the
// taillan@.service template, as in examples/systemd.
func serviceName(id string) string { return "taillan@" + id + ".service" }

func runService(args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Print(serviceUsage)
		return nil
	}
	switch args[0] {
	case "install", "add":
		return serviceInstall(args[1:])
	case "remove", "uninstall", "rm":
		return serviceRemove(args[1:])
	case "list", "ls":
		return serviceList()
	}
	return fmt.Errorf("unknown service command %q; there's install, remove and list", args[0])
}

// systemdReady checks this machine can run user services, and says
// what to use if it can't.
func systemdReady() error {
	const other = "See docs/server.md for other ways to keep TailLAN running"
	if runtime.GOOS != "linux" {
		return errors.New(`"taillan service" works on Linux with systemd. ` + other)
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return errors.New("this system doesn't use systemd. " + other + " (tmux, Docker)")
	}
	if out, err := exec.Command("systemctl", "--user", "show-environment").CombinedOutput(); err != nil {
		return fmt.Errorf("couldn't reach your systemd user session (%s). Log in as this user directly, for example over SSH, rather than with su or sudo", firstLine(out, err))
	}
	return nil
}

func firstLine(out []byte, err error) string {
	if s := strings.TrimSpace(string(out)); s != "" {
		return strings.SplitN(s, "\n", 2)[0]
	}
	return err.Error()
}

// unitDir is where systemd reads a user's own units.
func unitDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "systemd", "user"), nil
}

// unitMark starts the unit files this command writes, which is how
// "remove" tells them from one copied there by hand.
const unitMark = `# Written by "taillan service install"`

// serviceUnit is the taillan@.service template: one instance per game
// id, each reading its settings from <config folder>/<id>.env. home is
// $TAILLAN_HOME, if the services should use one.
func serviceUnit(exe, confDir, home string) string {
	var b strings.Builder
	b.WriteString(unitMark + `. Shares one game per instance:
# taillan@valheim.service runs "taillan host valheim --keep".
[Unit]
Description=TailLAN: share %i with friends
Documentation=https://github.com/LaneBirmingham/taillan/blob/main/docs/server.md

[Service]
`)
	if home != "" {
		fmt.Fprintf(&b, "Environment=%s\n", unitQuote("TAILLAN_HOME="+home))
	}
	// Each game's flags, as TAILLAN_* variables.
	// A unit's paths are Linux paths, whatever system builds this text.
	fmt.Fprintf(&b, "EnvironmentFile=-%s\n", unitEscape(strings.TrimRight(confDir, "/")+"/%i.env", "%i"))
	// TailLAN retries until the network is up, so it needs no
	// network-online ordering.
	fmt.Fprintf(&b, "ExecStart=%s host %%i --keep\n", execQuote(exe))
	b.WriteString(`Restart=on-failure
RestartSec=10
NoNewPrivileges=yes

[Install]
WantedBy=default.target
`)
	return b.String()
}

// unitEscape makes s literal in a unit file, where % starts a
// specifier. keep is a specifier to leave alone.
func unitEscape(s, keep string) string {
	const mark = "\x00"
	if keep != "" {
		s = strings.ReplaceAll(s, keep, mark)
	}
	s = strings.ReplaceAll(s, "%", "%%")
	return strings.ReplaceAll(s, mark, keep)
}

var unitPlain = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// unitQuote writes s as one word of a unit file's Environment=
// setting.
func unitQuote(s string) string {
	s = unitEscape(s, "")
	if unitPlain.MatchString(s) {
		return s
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// execQuote writes s as one word of a unit file's command line, where
// $ starts a variable too.
func execQuote(s string) string {
	return unitQuote(strings.ReplaceAll(s, "$", "$$"))
}

var envPlain = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]*$`)

// serviceEnv renders a game's settings as the lines of a systemd
// EnvironmentFile, sorted, from flag names to values.
func serviceEnv(flags map[string]string) (string, error) {
	names := make([]string, 0, len(flags))
	for n := range flags {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString("# Settings for this game's service, written by \"taillan service install\".\n# Each is a flag of \"taillan host\": TAILLAN_TARGET is --target.\n")
	for _, n := range names {
		v := flags[n]
		if strings.ContainsAny(v, "\n\r") {
			return "", fmt.Errorf("--%s can't contain a line break", n)
		}
		if !envPlain.MatchString(v) {
			v = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(v) + `"`
		}
		fmt.Fprintf(&b, "%s=%s\n", envName(n), v)
	}
	return b.String(), nil
}

// serviceGame finds the saved game a service shares. Services are
// named after the game's id, so sharing by port numbers needs the
// ports saved as a game first.
func serviceGame(store *profile.Store, game string) (*profile.Profile, error) {
	if p := store.Get(game); p != nil {
		return p, nil
	}
	matches := store.Find(game)
	if len(matches) == 1 {
		return matches[0], nil
	}
	if _, err := profile.ParsePorts(game); err == nil {
		return nil, fmt.Errorf("a service shares a saved game. Save these ports as one first (taillan game new --ports %q), then: taillan service install <its id>", game)
	}
	if len(matches) > 1 {
		var ids []string
		for _, m := range matches {
			ids = append(ids, m.ID)
		}
		return nil, fmt.Errorf("%q matches several games: %s", game, strings.Join(ids, ", "))
	}
	return nil, fmt.Errorf(`no game %q; run "taillan games" to list them`, game)
}

func systemctl(args ...string) error {
	out, err := exec.Command("systemctl", append([]string{"--user"}, args...)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl --user %s: %s", strings.Join(args, " "), firstLine(out, err))
	}
	return nil
}

func serviceActive(id string) bool {
	return exec.Command("systemctl", "--user", "--quiet", "is-active", serviceName(id)).Run() == nil
}

func serviceInstall(args []string) error {
	fs := flag.NewFlagSet("service install", flag.ExitOnError)
	o := hostFlags(fs)
	linger := fs.Bool("linger", true, "keep sharing while you're logged out, and start at boot")
	fs.Usage = func() { fmt.Fprint(fs.Output(), serviceUsage) }
	pos, err := parseArgs(fs, args, false)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		fs.Usage()
		return errors.New(`which game? For example: taillan service install valheim`)
	}
	store, err := openStore()
	if err != nil {
		return err
	}
	p, err := serviceGame(store, pos[0])
	if err != nil {
		return err
	}
	// Catch mistakes now, not in the service's log.
	if _, err := parseTargets(*o.port, len(p.Ports)); err != nil {
		return err
	}
	if _, err := session.NormalizeTarget(*o.target); err != nil {
		return err
	}
	if strings.TrimSpace(*o.extra) != "" {
		if _, err := profile.ParsePorts(*o.extra); err != nil {
			return fmt.Errorf("--extra: %v", err)
		}
	}
	flags := map[string]string{}
	var flagErr error
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "linger":
		case "keep":
			if !*o.keep {
				flagErr = errors.New("a service always keeps its invite code, so friends only need it once; --keep=false isn't possible here")
			}
		case "name":
			flagErr = errors.New("--name is for sharing by port numbers; a service shares a saved game")
		default:
			flags[f.Name] = f.Value.String()
		}
	})
	if flagErr != nil {
		return flagErr
	}
	if err := systemdReady(); err != nil {
		return err
	}
	ctx := context.Background()
	// One kept invite can't be shared from two places.
	if !serviceActive(p.ID) {
		for _, r := range listRunning(ctx) {
			if r.gameID() == p.ID && (r.State.Host != nil || r.Kind == "host") {
				return fmt.Errorf("%s is already being shared here (PID %d). Stop that first: taillan stop %s", p.Name, r.PID, p.ID)
			}
		}
	}

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	dir, err := unitDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	home := os.Getenv("TAILLAN_HOME")
	if home != "" {
		if home, err = filepath.Abs(home); err != nil {
			return err
		}
	}
	confDir, err := filepath.Abs(config.Dir())
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "taillan@.service"), []byte(serviceUnit(exe, confDir, home)), 0o644); err != nil {
		return err
	}
	// Settings: new flags replace the old ones; none leaves the file
	// alone, so settings written by hand stay.
	envPath := filepath.Join(confDir, p.ID+".env")
	if len(flags) > 0 {
		env, err := serviceEnv(flags)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(confDir, 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(envPath, []byte(env), 0o600); err != nil {
			return err
		}
	}
	if err := systemctl("daemon-reload"); err != nil {
		return err
	}
	if err := systemctl("enable", serviceName(p.ID)); err != nil {
		return err
	}
	// Restart, not just start: a service that's already running picks
	// up its new settings.
	if err := systemctl("restart", serviceName(p.ID)); err != nil {
		return err
	}
	fmt.Printf("%s is now shared by a service that starts at every boot.\n", p.Name)
	if len(flags) > 0 {
		fmt.Printf("  Settings: %s\n", envPath)
	} else if _, err := os.Stat(envPath); err == nil {
		fmt.Printf("  Settings (kept as they were): %s\n", envPath)
	}
	fmt.Printf("  Log:      journalctl --user -u %s -f\n", strings.TrimSuffix(serviceName(p.ID), ".service"))
	if *linger {
		enableLinger()
	}
	fmt.Println()
	printServiceInvite(ctx, p)
	return nil
}

// enableLinger keeps the user's services running while they're logged
// out, and starts them at boot; without it they stop at logout.
func enableLinger() {
	name := os.Getenv("USER")
	if u, err := user.Current(); err == nil {
		name = u.Username
	}
	if out, err := exec.Command("loginctl", "show-user", name, "--property=Linger", "--value").Output(); err == nil && strings.TrimSpace(string(out)) == "yes" {
		return
	}
	if err := exec.Command("loginctl", "enable-linger", name).Run(); err != nil {
		fmt.Printf("\nOne more step: so it keeps running when you log out, and starts at boot, run:\n  sudo loginctl enable-linger %s\n", name)
		return
	}
	fmt.Println("  It keeps running when you log out, and starts at boot.")
}

// printServiceInvite waits for the service to start sharing, then
// prints the invite to send.
func printServiceInvite(ctx context.Context, p *profile.Profile) {
	unit := strings.TrimSuffix(serviceName(p.ID), ".service")
	fmt.Println("Waiting for it to start sharing...")
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		for _, r := range listRunning(ctx) {
			if h := r.State.Host; h != nil && h.Game.ID == p.ID {
				fmt.Printf("\nSend this invite code to your friends (it's the key to your game; share it privately):\n\n  %s\n\n", h.Invite)
				fmt.Println("It's the same code every time, so friends only need it once.")
				fmt.Println("For a message to send them, with where to get TailLAN: taillan invite --message")
				fmt.Printf("To stop for good: taillan service remove %s\n", p.ID)
				return
			}
		}
		if exec.Command("systemctl", "--user", "--quiet", "is-failed", unit).Run() == nil {
			fmt.Printf("It stopped with an error. See why: journalctl --user -u %s -n 20\n", unit)
			return
		}
		time.Sleep(time.Second)
	}
	fmt.Printf("It isn't sharing yet; it may be waiting for the network. Check with \"taillan status\", or see its log: journalctl --user -u %s -n 20\n", unit)
}

func serviceRemove(args []string) error {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		return errors.New("usage: taillan service remove <game>")
	}
	store, err := openStore()
	if err != nil {
		return err
	}
	// A game whose file is gone can still have a service.
	id, name := profile.Slug(args[0]), args[0]
	if p, err := serviceGame(store, args[0]); err == nil {
		id, name = p.ID, p.Name
	}
	if err := systemdReady(); err != nil {
		return err
	}
	if !serviceInstalled(id) && !serviceActive(id) {
		return fmt.Errorf(`%s isn't set up as a service. "taillan service list" shows the ones that are`, name)
	}
	if err := systemctl("disable", "--now", serviceName(id)); err != nil {
		return err
	}
	fmt.Printf("Stopped sharing %s; it won't start again at boot.\n", name)
	if envPath := filepath.Join(config.Dir(), id+".env"); os.Remove(envPath) == nil {
		fmt.Println("Removed its settings:", envPath)
	}
	// With no game left, take the unit this command wrote away too
	// (one copied there by hand stays).
	if dir, err := unitDir(); err == nil && len(serviceIDs()) == 0 {
		unit := filepath.Join(dir, "taillan@.service")
		if data, err := os.ReadFile(unit); err == nil && strings.HasPrefix(string(data), unitMark) && os.Remove(unit) == nil {
			systemctl("daemon-reload")
		}
	}
	if hk, _ := config.LoadHostKey("game-" + id); hk != nil {
		fmt.Printf("Its invite code is still saved, and works again whenever you share %s with --keep. To retire it: taillan retire %s\n", name, id)
	}
	return nil
}

// serviceIDs lists the games enabled as services: the instances of
// the template that the user's default target wants.
func serviceIDs() []string {
	dir, err := unitDir()
	if err != nil {
		return nil
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "default.target.wants"))
	var ids []string
	for _, e := range entries {
		n := e.Name()
		if strings.HasPrefix(n, "taillan@") && strings.HasSuffix(n, ".service") {
			ids = append(ids, strings.TrimSuffix(strings.TrimPrefix(n, "taillan@"), ".service"))
		}
	}
	return ids
}

func serviceInstalled(id string) bool {
	for _, got := range serviceIDs() {
		if got == id {
			return true
		}
	}
	return false
}

func serviceList() error {
	if err := systemdReady(); err != nil {
		return err
	}
	ids := serviceIDs()
	if len(ids) == 0 {
		fmt.Println(`No games are set up as services. Set one up with "taillan service install <game>".`)
		return nil
	}
	for _, id := range ids {
		state := "stopped"
		if serviceActive(id) {
			state = "running"
		}
		fmt.Printf("%-24s %s\n", id, state)
	}
	fmt.Println("\n\"taillan status\" shows who's connected.")
	return nil
}
