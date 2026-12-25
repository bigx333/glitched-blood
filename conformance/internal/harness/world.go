// Package harness runs scenarios against a nova or novad binary and turns what
// the binary did into a transcript that can be compared between binaries.
package harness

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Fakes are the executables every world puts first on PATH. Each is a link to
// this program, which plays the part named by argv[0].
var Fakes = []string{"claude", "codex", "agy", "gh", "tailscale", "ssh", "caffeinate", "mcp-fake", "shift-clock"}

// Config selects the binary under test.
type Config struct {
	Bin        string    // nova or novad binary
	Original   bool      // the binary is the Go original
	Natives    string    // directory of native libraries the Go binary needs under HOME, or ""
	Sandbox    bool      // confine processes with sandbox-exec
	KeepRoot   bool      // leave the temporary directory behind
	Zone       string    // time zone of the world; empty picks one where it is another day than in UTC
	Clock      time.Time // what the time is when the world starts; zero is the real time
	ClockLib   string    // library that shifts a process's clock, see BuildClock
	StepBudget time.Duration
}

// World is one scenario's private machine: a home directory, a PATH of fakes,
// and the daemons and commands started in it.
type World struct {
	cfg     Config
	Name    string
	Root    string // canonical path
	rawRoot string // path as created, before symlinks are resolved
	Home    string
	env     map[string]string

	mu       sync.Mutex
	steps    []*Step
	counts   map[string]int
	norm     *normalizer
	clock    *clock
	daemons  []*Daemon
	cleanups []func()
	deadline time.Time
	profile  string
	Notes    []string
}

// Step is one recorded observation.
type Step struct {
	Key     string `json:"key"`
	ID      string `json:"id"` // inventory ID the step exercises
	Request any    `json:"request,omitempty"`
	Result  any    `json:"result"`

	loose   []string // JSON paths compared by presence only
	blocked string   // why the step could not run
	at      time.Time
}

// NewWorld creates the temporary machine for one scenario.
func NewWorld(cfg Config, name string) (*World, error) {
	raw, err := os.MkdirTemp("/tmp", "ncf-")
	if err != nil {
		return nil, err
	}
	root, err := filepath.EvalSymlinks(raw)
	if err != nil {
		return nil, err
	}
	c := &clock{}
	if !cfg.Clock.IsZero() {
		c.shift = time.Until(cfg.Clock).Round(time.Second)
	}
	c.start = c.now()
	if cfg.Zone == "" {
		cfg.Zone = apartZone(c.start)
	}
	if c.loc, err = time.LoadLocation(cfg.Zone); err != nil {
		return nil, err
	}
	w := &World{cfg: cfg, clock: c, Name: name, Root: root, rawRoot: raw, Home: filepath.Join(root, "home"), counts: map[string]int{}, norm: newNormalizer(root, raw, c)}
	w.deadline = time.Now().Add(cfg.StepBudget)
	// The daemon writes its own path into MCP configurations.
	w.norm.hide(cfg.Bin, "BIN")
	if bin, err := filepath.EvalSymlinks(cfg.Bin); err == nil {
		w.norm.hide(bin, "BIN")
	}
	if dir, err := os.Getwd(); err == nil {
		w.norm.hide(dir, "HARNESS")
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			w.norm.hide(real, "HARNESS")
		}
	}
	for _, d := range []string{"home", "bin", "tmp", "fakelog", "work"} {
		if err := os.Mkdir(filepath.Join(root, d), 0o755); err != nil {
			return nil, err
		}
	}
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	for _, f := range Fakes {
		if err := os.Symlink(self, filepath.Join(root, "bin", f)); err != nil {
			return nil, err
		}
	}
	git, err := exec.LookPath("git")
	if err != nil {
		return nil, err
	}
	if err := os.Symlink(git, filepath.Join(root, "bin", "git")); err != nil {
		return nil, err
	}
	if cfg.Natives != "" {
		dst := filepath.Join(w.Home, "Library/Caches/mygo")
		if err := os.MkdirAll(dst, 0o755); err != nil {
			return nil, err
		}
		if out, err := exec.Command("cp", "-cR", cfg.Natives, filepath.Join(dst, "natives")).CombinedOutput(); err != nil {
			return nil, fmt.Errorf("copy native libraries: %v: %s", err, out)
		}
	}
	w.env = map[string]string{
		"HOME": w.Home, "PATH": filepath.Join(root, "bin") + ":/usr/bin:/bin:/usr/sbin:/sbin",
		"TMPDIR": filepath.Join(root, "tmp"), "SHELL": "/bin/sh", "USER": "nova", "LOGNAME": "nova", "LANG": "en_US.UTF-8", "TZ": cfg.Zone,
		"NOVA_SKIP_SHELL_PATH": "1", "NOVA_DISABLE_KEYCHAIN": "1",
		"DOCKER_HOST": "unix://" + filepath.Join(root, "no-docker.sock"), "BOAT_API_URL": "http://127.0.0.1:1/api/v1",
		"GIT_AUTHOR_DATE": "", "GIT_CONFIG_NOSYSTEM": "1", "GIT_TERMINAL_PROMPT": "0",
	}
	delete(w.env, "GIT_AUTHOR_DATE")
	if err := w.WriteFile("home/.gitconfig", "[user]\n\tname = Nova Tester\n\temail = tester@example.com\n[init]\n\tdefaultBranch = main\n[commit]\n\tgpgsign = false\n[protocol \"file\"]\n\tallow = always\n[url \""+root+"/remotes/\"]\n\tinsteadOf = https://github.com/\n"); err != nil {
		return nil, err
	}
	if cfg.Sandbox {
		w.profile = filepath.Join(root, "sandbox.sb")
		if err := os.WriteFile(w.profile, []byte(sandboxProfile(root)), 0o644); err != nil {
			return nil, err
		}
	}
	return w, nil
}

// sandboxProfile lets a process reach loopback and its own root only: no
// network, no writes elsewhere, and no reads of the user's real agent state.
func sandboxProfile(root string) string {
	var b strings.Builder
	b.WriteString("(version 1)\n(allow default)\n(deny network-outbound)\n(allow network-outbound (remote ip \"localhost:*\"))\n")
	fmt.Fprintf(&b, "(allow network-outbound (subpath %q))\n", root)
	// Nothing listens on the user's network or appears on their screen.
	b.WriteString("(deny network-bind (local ip \"*:*\"))\n(allow network-bind (local ip \"localhost:*\"))\n")
	b.WriteString("(deny mach-lookup (global-name \"com.apple.windowserver.active\") (global-name \"com.apple.WindowServer\"))\n")
	b.WriteString("(deny file-write*)\n(allow file-write* (subpath \"/dev\"))\n")
	fmt.Fprintf(&b, "(allow file-write* (subpath %q))\n", root)
	if home, err := os.UserHomeDir(); err == nil {
		for _, d := range []string{".claude", ".claude.json", ".codex", ".glitched-nova", ".glitched-nova-dev", ".gemini", ".config/gh", ".ssh", "Library/Keychains"} {
			fmt.Fprintf(&b, "(deny file-read* (subpath %q))\n", filepath.Join(home, d))
		}
	}
	b.WriteString("(deny process-exec (literal \"/usr/bin/security\"))\n")
	return b.String()
}

// opensToNetwork says why a command may not run: a daemon that listens on
// anything but loopback announces itself to every device on the user's network.
// Only the case that the daemon must refuse by itself is allowed: an open
// address with no token, on a data directory that never paired with anyone.
func opensToNetwork(args []string, env map[string]string) string {
	value := func(name string) string {
		for i, a := range args {
			a = "-" + strings.TrimLeft(a, "-")
			if a == "-"+name && i+1 < len(args) {
				return args[i+1]
			}
			if v, ok := strings.CutPrefix(a, "-"+name+"="); ok {
				return v
			}
		}
		return ""
	}
	listen := strings.TrimSpace(value("listen"))
	if listen == "" {
		return ""
	}
	host, _, err := net.SplitHostPort(listen)
	if err != nil {
		host = listen
	}
	if ip := net.ParseIP(strings.Trim(host, "[]")); host == "localhost" || ip != nil && ip.IsLoopback() {
		return ""
	}
	if value("remote-token-file") != "" || value("remote-token-env") != "" || env["NOVA_REMOTE_TOKEN"] != "" {
		return "it would listen on " + listen + " with a token, and announce itself on the network"
	}
	dir := value("data-dir")
	if dir == "" {
		dir = env["NOVA_DATA_DIR"]
	}
	if _, err := os.Stat(filepath.Join(dir, "nova.sqlite")); dir == "" || err == nil {
		return "it would listen on " + listen + " with a data directory that may hold tokens"
	}
	return ""
}

// ShiftClock is the link shift-clock: it becomes the program named by its
// arguments, with a moved clock.
func ShiftClock() {
	bin, err := exec.LookPath(os.Args[1])
	if err == nil {
		_ = os.Setenv("DYLD_INSERT_LIBRARIES", os.Getenv("NCF_CLOCK_LIB"))
		err = syscall.Exec(bin, os.Args[1:], os.Environ())
	}
	fmt.Fprintln(os.Stderr, "shift-clock:", err)
	os.Exit(127)
}

//go:embed clock.c.txt
var clockSource []byte

// BuildClock compiles the library that shifts clocks into dir.
func BuildClock(dir string) (string, error) {
	src, lib := filepath.Join(dir, "clock.c"), filepath.Join(dir, "clock.dylib")
	if err := os.WriteFile(src, clockSource, 0o644); err != nil {
		return "", err
	}
	if out, err := exec.Command("/usr/bin/clang", "-dynamiclib", "-O1", "-o", lib, src).CombinedOutput(); err != nil {
		return "", fmt.Errorf("compile clock.c: %v: %s", err, out)
	}
	return lib, nil
}

// Zone is the time zone of the processes under test.
func (w *World) Zone() *time.Location { return w.clock.loc }

// Now is the time as the processes under test see it.
func (w *World) Now() time.Time { return w.clock.now() }

// Setenv changes the environment of processes started afterwards.
func (w *World) Setenv(k, v string) { w.env[k] = v }

// Unsetenv removes a variable from processes started afterwards.
func (w *World) Unsetenv(k string) { delete(w.env, k) }

// Path returns a canonical path below the root.
func (w *World) Path(rel string) string {
	// A fixture path may be built from a value that never arrived.
	return filepath.Join(w.Root, strings.ReplaceAll(rel, "\x00", "_"))
}

// WriteFile writes a file below the root, creating directories.
func (w *World) WriteFile(rel, content string) error {
	p := w.Path(rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(content), 0o644)
}

// MustWrite is WriteFile for fixtures, which can't fail in a fresh root.
func (w *World) MustWrite(rel, content string) string {
	if err := w.WriteFile(rel, content); err != nil {
		panic(err)
	}
	return w.Path(rel)
}

// Literal keeps a value the scenario chose itself out of normalisation.
func (w *World) Literal(vals ...string) {
	for _, v := range vals {
		w.norm.literal[v] = true
	}
}

// Hide replaces a value that differs between runs by name.
func (w *World) Hide(value, name string) {
	if value != "" {
		w.norm.hide(value, name)
	}
}

func (w *World) command(env map[string]string, name string, args ...string) *exec.Cmd {
	merged := map[string]string{}
	for k, v := range w.env {
		merged[k] = v
	}
	for k, v := range env {
		merged[k] = v
	}
	// A daemon on the default port would open a second listener there.
	merged["NOVA_DISABLE_TAILSCALE_LISTEN"] = "1"
	if why := opensToNetwork(args, merged); why != "" {
		panic("refused to start " + filepath.Base(name) + ": " + why)
	}
	if w.clock.shift != 0 {
		// sandbox-exec drops DYLD_ variables, so a link to this program sets
		// them after it.
		merged["NCF_CLOCK_LIB"] = w.cfg.ClockLib
		merged["NCF_CLOCK_SHIFT"] = fmt.Sprint(int64(w.clock.shift / time.Second))
		args = append([]string{name}, args...)
		name = w.Path("bin/shift-clock")
	}
	if w.profile != "" {
		args = append([]string{"-f", w.profile, name}, args...)
		name = "/usr/bin/sandbox-exec"
	}
	cmd := exec.Command(name, args...)
	cmd.Dir = w.Path("work")
	for k, v := range merged {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd
}

// Git runs git as fixture setup, with fixed dates so hashes repeat.
func (w *World) Git(dir string, args ...string) string {
	cmd := exec.Command(w.Path("bin/git"), args...)
	cmd.Dir = dir
	for k, v := range w.env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	cmd.Env = append(cmd.Env, "GIT_AUTHOR_DATE=2020-01-02T03:04:05Z", "GIT_COMMITTER_DATE=2020-01-02T03:04:05Z")
	out, err := cmd.CombinedOutput()
	if err != nil {
		panic(fmt.Sprintf("git %s: %v: %s", strings.Join(args, " "), err, out))
	}
	res := strings.TrimSpace(string(out))
	if len(args) > 0 && args[0] == "rev-parse" {
		w.Literal(res)
	}
	return res
}

// Repo creates a repository below work/ with two commits and returns its path.
func (w *World) Repo(name string) string {
	dir := w.Path("work/" + name)
	_ = os.MkdirAll(dir, 0o755)
	w.Git(dir, "init", "-q", "-b", "main")
	w.MustWrite("work/"+name+"/README.md", "# "+name+"\n\nA fixture repository.\n")
	w.MustWrite("work/"+name+"/src/main.go", "package main\n\nfunc main() {\n\tprintln(\"hello\")\n}\n")
	w.Git(dir, "add", "-A")
	w.Git(dir, "commit", "-q", "-m", "Initial commit")
	w.MustWrite("work/"+name+"/src/util.go", "package main\n\nfunc add(a, b int) int { return a + b }\n")
	w.Git(dir, "add", "-A")
	w.Git(dir, "commit", "-q", "-m", "Add util")
	for _, r := range []string{"HEAD", "HEAD~1", "HEAD^{tree}", "HEAD~1^{tree}"} {
		w.Git(dir, "rev-parse", r)
	}
	return dir
}

// Remote publishes a repository as github.com/<full> on local disk and makes
// it the origin of dir. Git reaches it through the fake ssh.
func (w *World) Remote(dir, full string) string {
	bare := w.Path("remotes/" + full + ".git")
	_ = os.MkdirAll(filepath.Dir(bare), 0o755)
	w.Git(w.Root, "clone", "-q", "--bare", dir, bare)
	w.Git(dir, "remote", "add", "origin", "git@github.com:"+full+".git")
	w.Git(dir, "fetch", "-q", "origin")
	w.Git(dir, "branch", "-q", "--set-upstream-to=origin/main", "main")
	return bare
}

// Serve starts a loopback HTTP server that lives as long as the world.
func (w *World) Serve(name string, h http.Handler) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	srv := &http.Server{Handler: h}
	go func() { _ = srv.Serve(ln) }()
	w.cleanups = append(w.cleanups, func() { _ = srv.Close() })
	w.norm.hidePort(ln.Addr().(*net.TCPAddr).Port, name)
	return "http://" + ln.Addr().String()
}

// Record adds an observation made by the scenario itself.
func (w *World) Record(id, label string, result any) *Step {
	return w.add(id, label, nil, roundTrip(result))
}

func (w *World) add(id, label string, req, result any) *Step {
	w.mu.Lock()
	defer w.mu.Unlock()
	base := id
	if _, rest, ok := strings.Cut(id, ":"); ok {
		base = rest
	}
	w.counts[base]++
	key := fmt.Sprintf("%s#%d", base, w.counts[base])
	if label != "" {
		key += " " + label
	}
	s := &Step{Key: key, ID: id, Request: req, Result: result, at: w.clock.now()}
	w.steps = append(w.steps, s)
	return s
}

func roundTrip(v any) any {
	raw, err := json.Marshal(v)
	if err != nil {
		return map[string]any{"harnessError": err.Error()}
	}
	return decode(raw)
}

func decode(raw []byte) any {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return map[string]any{"$text": string(raw)}
	}
	return v
}

// remaining bounds one wait by the scenario's time budget.
func (w *World) remaining(max time.Duration) time.Duration {
	if left := time.Until(w.deadline); left < max {
		if left < 10*time.Millisecond {
			return 10 * time.Millisecond
		}
		return left
	}
	return max
}

// CLIOpts tunes one command run.
type CLIOpts struct {
	Stdin string
	Env   map[string]string
	Label string
	// Loose lists result paths compared by presence only.
	Loose []string
}

// CLI runs the binary under test and records exit code and output.
func (w *World) CLI(id string, o CLIOpts, args ...string) *Res {
	code, stdout, stderr := w.run(o, args...)
	res := map[string]any{"exit": json.Number(fmt.Sprint(code)), "stdout": stdout, "stderr": stderr}
	st := w.add("cli:"+id, o.Label, map[string]any{"args": roundTrip(args)}, res)
	st.loose = o.Loose
	if v := parseJSONText(stdout); v != nil {
		return &Res{w: w, step: st, val: v}
	}
	return &Res{w: w, step: st, val: res}
}

// Run runs the binary under test without recording it as a command's answer.
func (w *World) Run(args ...string) (code int, stdout, stderr string) {
	return w.run(CLIOpts{}, args...)
}

func (w *World) run(o CLIOpts, args ...string) (int, string, string) {
	cmd := w.command(o.Env, w.cfg.Bin, args...)
	cmd.Stdin = strings.NewReader(o.Stdin)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Start(); err != nil {
		return -1, "", err.Error()
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(w.remaining(20 * time.Second)):
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-done
		return -2, out.String(), "timed out\n" + errb.String()
	}
	return cmd.ProcessState.ExitCode(), out.String(), errb.String()
}

// Close stops everything and removes the root.
func (w *World) Close() {
	for _, d := range w.daemons {
		d.kill()
	}
	for i := len(w.cleanups) - 1; i >= 0; i-- {
		w.cleanups[i]()
	}
	if w.cfg.KeepRoot {
		fmt.Fprintf(os.Stderr, "%s: kept %s\n", w.Name, w.Root)
		return
	}
	for range 5 {
		if err := os.RemoveAll(w.rawRoot); err == nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Daemon is one running daemon with its own data directory.
type Daemon struct {
	w       *World
	Name    string
	DataDir string
	args    []string
	env     map[string]string

	cmd   *exec.Cmd
	out   *syncBuffer
	exit  chan struct{}
	URL   string
	Port  int
	full  string
	agent string
	conns map[string]*Conn
	err   error
	// Eager makes Launch return as soon as the daemon has named its port,
	// before it says that it is ready.
	Eager bool
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// Daemon starts a daemon on a free port. Extra args go to `daemon`.
func (w *World) Daemon(name string, args ...string) *Daemon {
	return w.DaemonEnv(name, nil, args...)
}

// DaemonEnv is Daemon with extra environment variables.
func (w *World) DaemonEnv(name string, env map[string]string, args ...string) *Daemon {
	d := &Daemon{w: w, Name: name, DataDir: w.Path(name), args: args, env: env, conns: map[string]*Conn{}}
	w.daemons = append(w.daemons, d)
	d.Launch()
	return d
}

// Launch starts the daemon process and waits until it is ready.
func (d *Daemon) Launch() {
	args := append([]string{"daemon", "--data-dir", d.DataDir, "--port", "0"}, d.args...)
	d.cmd = d.w.command(d.env, d.w.cfg.Bin, args...)
	d.out = &syncBuffer{}
	d.cmd.Stdout, d.cmd.Stderr = d.out, d.out
	d.exit = make(chan struct{})
	d.err = nil
	if err := d.cmd.Start(); err != nil {
		d.err = err
		close(d.exit)
		return
	}
	go func(cmd *exec.Cmd, exit chan struct{}) { _ = cmd.Wait(); close(exit) }(d.cmd, d.exit)
	pause := 10 * time.Millisecond
	if d.Eager {
		pause = 200 * time.Microsecond
	}
	limit := time.Now().Add(d.w.remaining(15 * time.Second))
	for time.Now().Before(limit) {
		select {
		case <-d.exit:
			d.err = fmt.Errorf("daemon exited during startup: %s", strings.TrimSpace(d.out.String()))
			return
		case <-time.After(pause):
		}
		raw, err := os.ReadFile(filepath.Join(d.DataDir, "daemon.json"))
		if err != nil {
			continue
		}
		var info struct {
			Port    int
			HTTPURL string
			HostID  string
			PID     int
			BuildID string
			Version string

			StartedAt time.Time
		}
		if json.Unmarshal(raw, &info) != nil || info.Port == 0 || !processAlive(info.PID) {
			continue
		}
		if !d.Eager {
			resp, err := http.Get(info.HTTPURL + "/healthz")
			if err != nil {
				continue
			}
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				continue
			}
		}
		if off := info.StartedAt.Sub(d.w.Now()); d.w.clock.shift != 0 && (off > time.Minute || off < -time.Minute) {
			// Scripts in front of the binary lose the library, for example.
			d.err = fmt.Errorf("the clock was not shifted: the daemon says it started at %s", info.StartedAt)
			return
		}
		// The program given may be a script in front of the one that runs.
		if d.Eager {
			// It was looked up at the first start.
		} else if out, err := exec.Command("/bin/ps", "-o", "comm=", "-p", fmt.Sprint(info.PID)).Output(); err == nil {
			d.w.Hide(strings.TrimSpace(string(out)), "BIN")
		}
		d.URL, d.Port = info.HTTPURL, info.Port
		full, _ := os.ReadFile(filepath.Join(d.DataDir, "ipc-token"))
		agent, _ := os.ReadFile(filepath.Join(d.DataDir, "ipc-token-agent"))
		d.full, d.agent = strings.TrimSpace(string(full)), strings.TrimSpace(string(agent))
		n := d.w.norm
		n.hidePort(info.Port, "PORT:"+d.Name)
		n.hide(d.full, "TOKEN:"+d.Name)
		n.hide(d.agent, "AGENT-TOKEN:"+d.Name)
		n.hide(info.HostID, "HOST:"+d.Name)
		n.hide(info.BuildID, "BUILD")
		return
	}
	d.err = errors.New("daemon was not ready within 15s: " + strings.TrimSpace(d.out.String()))
}

func processAlive(pid int) bool { return pid > 0 && syscall.Kill(pid, 0) == nil }

// Output returns what the daemon printed.
func (d *Daemon) Output() string { return d.out.String() }

// Token returns the full or agent token.
func (d *Daemon) Token(agent bool) string {
	if agent {
		return d.agent
	}
	return d.full
}

func (d *Daemon) closeConns() {
	for k, c := range d.conns {
		c.Close()
		delete(d.conns, k)
	}
}

// Stop ends the daemon with SIGTERM and reports whether it exited by itself.
func (d *Daemon) Stop() bool {
	d.closeConns()
	if d.cmd == nil || d.cmd.Process == nil {
		return false
	}
	_ = d.cmd.Process.Signal(syscall.SIGTERM)
	return d.WaitExit(12 * time.Second)
}

// WaitExit waits for the process to end.
func (d *Daemon) WaitExit(max time.Duration) bool {
	select {
	case <-d.exit:
		return true
	case <-time.After(d.w.remaining(max)):
		return false
	}
}

// Freeze stops the process where it is, as a busy machine might, until Thaw.
func (d *Daemon) Freeze() { _ = d.cmd.Process.Signal(syscall.SIGSTOP) }

// Thaw lets a frozen process go on.
func (d *Daemon) Thaw() { _ = d.cmd.Process.Signal(syscall.SIGCONT) }

// Terminate asks the process to end, without waiting for it.
func (d *Daemon) Terminate() { _ = d.cmd.Process.Signal(syscall.SIGTERM) }

// Ending says how the process ended: "exit 0", "signal: killed", or "running".
func (d *Daemon) Ending() string {
	select {
	case <-d.exit:
		return strings.Replace(d.cmd.ProcessState.String(), "exit status", "exit", 1)
	default:
		return "running"
	}
}

// Bystander starts a program that has nothing to do with Nova, below this
// world's root. Its ending tells whether somebody stopped it.
func (w *World) Bystander() (pid int, ending func() string) {
	cmd := w.command(nil, "/bin/sleep", "60")
	if err := cmd.Start(); err != nil {
		panic(err)
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	w.cleanups = append(w.cleanups, func() { _ = cmd.Process.Kill(); <-done })
	return cmd.Process.Pid, func() string {
		select {
		case <-done:
			return cmd.ProcessState.String()
		case <-time.After(300 * time.Millisecond):
			return "running"
		}
	}
}

// Kill ends the daemon with SIGKILL, as a crash would.
func (d *Daemon) Kill() {
	d.closeConns()
	if d.cmd != nil && d.cmd.Process != nil {
		_ = d.cmd.Process.Signal(syscall.SIGKILL)
		<-d.exit
	}
}

func (d *Daemon) kill() {
	d.closeConns()
	if d.cmd == nil || d.cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-d.cmd.Process.Pid, syscall.SIGKILL)
	select {
	case <-d.exit:
	case <-time.After(2 * time.Second):
	}
}

// Restart stops the daemon and starts it on the same data directory.
func (d *Daemon) Restart() {
	d.Stop()
	d.Launch()
}

// Conn returns the shared full-scope or agent-scope connection.
func (d *Daemon) conn(kind, token string) *Conn {
	if c := d.conns[kind]; c != nil {
		return c
	}
	c := d.Dial(token)
	d.conns[kind] = c
	return c
}

// Full returns the shared connection with the full-scope token.
func (d *Daemon) Full() *Conn { return d.conn("full", d.full) }

// Agent returns the shared connection with the agent token.
func (d *Daemon) Agent() *Conn { return d.conn("agent", d.agent) }

// AgentOf connects with the agents' token and the proof, made with key, that
// the agent works in a thread. `nova mcp` sends the same. The original doesn't
// know the header.
func (d *Daemon) AgentOf(thread, key string) *Conn {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte("nova agent thread:" + thread))
	h := http.Header{"Authorization": {"Bearer " + d.agent}, "X-Nova-Agent-Thread": {thread + ":" + hex.EncodeToString(mac.Sum(nil))}}
	c, _ := d.DialWith("/ws", h, nil)
	return c
}

// Call is Full().Call.
func (d *Daemon) Call(method string, params any) *Res { return d.Full().Call(method, params) }

// Peek is Full().Peek.
func (d *Daemon) Peek(method string, params any) *Res { return d.Full().Peek(method, params) }

// WaitThread polls until the thread reaches one of the states.
func (d *Daemon) WaitThread(id string, states ...string) bool {
	return d.Poll(8*time.Second, func() bool {
		r := d.Peek("thread.get", M{"id": id})
		if r.Unknown() {
			return true
		}
		got := r.Str("status")
		for _, s := range states {
			if got == s {
				return true
			}
		}
		return false
	})
}

// WaitQuiet waits until no thread works and nothing is left in the outbox, and
// that stays so for a moment: one turn's end can start another thread's turn.
// Threads in except may keep working.
func (d *Daemon) WaitQuiet(except ...string) bool {
	calm := 0
	return d.Poll(10*time.Second, func() bool {
		r := d.Peek("thread.list", M{"includeArchived": true, "includeSubagents": true, "hostId": "local"})
		if r.Unknown() {
			return true
		}
		for i := range r.Len("threads") {
			if id, _ := r.Get(fmt.Sprintf("threads.%d.id", i)).(string); slices.Contains(except, id) {
				continue
			}
			switch r.Get(fmt.Sprintf("threads.%d.status", i)) {
			case "idle", "error", "waiting":
			default:
				calm = 0
				return false
			}
		}
		if d.pendingEffects() > 0 {
			calm = 0
			return false
		}
		calm++
		return calm >= 6
	})
}

// Poll repeats fn until it reports true.
func (d *Daemon) Poll(max time.Duration, fn func() bool) bool {
	limit := time.Now().Add(d.w.remaining(max))
	for {
		if d.err != nil {
			return false
		}
		if fn() {
			return true
		}
		if time.Now().After(limit) {
			d.w.Notes = append(d.w.Notes, "a wait timed out")
			return false
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// M is a JSON object.
type M = map[string]any

// L is a JSON array.
type L = []any

func ctxFor(d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), d)
}

// Remove deletes a file below the root.
func (w *World) Remove(rel string) { _ = os.Remove(w.Path(rel)) }

// Output runs the binary without recording and returns its standard output.
func (w *World) Output(args ...string) string {
	_, out, _ := w.run(CLIOpts{}, args...)
	return out
}

// Modes lists the files below a directory with their modes.
func (w *World) Modes(rel string) M {
	out := M{}
	_ = filepath.WalkDir(w.Path(rel), func(p string, e os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if info, err := e.Info(); err == nil {
			r, _ := filepath.Rel(w.Path(rel), p)
			out[r] = info.Mode().String()
		}
		return nil
	})
	return out
}
