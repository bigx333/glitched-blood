// Package fakes plays the command line tools a Nova daemon starts: claude,
// codex, agy, gh, tailscale, ssh and caffeinate, plus an MCP server. Behaviour is chosen by tags
// in the prompt, so a fake needs no configuration:
//
//	[tool]     run a command and edit notes.txt in the working directory
//	[think]    stream reasoning before the answer
//	[usage]    report a changed quota (claude; codex does so in every turn)
//	[ask]      ask for permission to run a command
//	[clarify]  ask a multiple choice question
//	[plan]     report a plan (agy only)
//	[hang]     answer partly, then wait to be interrupted
//	[until-steer]  answer partly, then finish when a steer arrives (claude only)
//	[gate:x]   answer partly, then finish when <root>/gates/x exists (claude only)
//	[slow]     answer in ten chunks, 40 ms apart
//	[error]    end the turn with an error
//	[server]   start a program that runs on after the turn (claude only)
//	[free]     end a turn that used no tokens (claude only)
//	[crash]    exit with code 3 in the middle of the turn
package fakes

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type obj = map[string]any
type list = []any

// Run plays the named tool and returns false when it is not a fake.
func Run(name string) bool {
	switch name {
	case "claude":
		claude()
	case "codex":
		codex()
	case "agy":
		agy()
	case "gh":
		gh()
	case "tailscale":
		tailscale()
	case "mcp-fake":
		mcpServer()
	case "ssh":
		ssh()
	case "caffeinate":
		time.Sleep(time.Hour)
	default:
		return false
	}
	return true
}

// ssh serves git@github.com from <root>/remotes, so that remotes can keep
// their real addresses, and refuses every other host.
func ssh() {
	cmd := os.Args[len(os.Args)-1]
	verb, repo, ok := strings.Cut(cmd, " ")
	if !ok || !has(os.Args, "git@github.com") || (verb != "git-upload-pack" && verb != "git-receive-pack") {
		fmt.Fprintln(os.Stderr, "ssh: connect to host fake port 22: Connection refused")
		os.Exit(255)
	}
	if _, err := os.Stat(filepath.Join(root(), "slow-ssh")); err == nil {
		time.Sleep(1500 * time.Millisecond)
	}
	c := exec.Command(filepath.Join(root(), "bin/git"), strings.TrimPrefix(verb, "git-"), filepath.Join(root(), "remotes", filepath.Clean("/"+strings.Trim(repo, "'/"))))
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := c.Run(); err != nil {
		os.Exit(128)
	}
}

var (
	logMu   sync.Mutex
	logFile *os.File
	outMu   sync.Mutex
)

func root() string { return filepath.Dir(os.Getenv("HOME")) }

// said reads <root>/<name>, with which a scenario tells a fake how to go wrong.
func said(name string) string {
	raw, _ := os.ReadFile(filepath.Join(root(), name))
	return strings.TrimSpace(string(raw))
}

// failsResume says whether this attempt to go on with a conversation fails. A
// scenario makes <root>/<tool>-fails-resume-1 and so on, one for each failure.
func failsResume(tool string) bool {
	for n := 1; n < 10; n++ {
		if os.Remove(filepath.Join(root(), fmt.Sprintf("%s-fails-resume-%d", tool, n))) == nil {
			return true
		}
	}
	return false
}

// newID names a new conversation. They are all called alike, unless the
// scenario has made <root>/new-ids: then each has the next number.
func newID(prefix string) string {
	if _, err := os.Stat(filepath.Join(root(), "new-ids")); err != nil {
		return prefix + "1"
	}
	for n := 1; ; n++ {
		id := fmt.Sprintf("%s%d", prefix, n)
		f, err := os.OpenFile(filepath.Join(root(), "fakelog", id+".id"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			_ = f.Close()
			return id
		}
		if !os.IsExist(err) {
			return prefix + "1"
		}
	}
}

func logLine(tool string, v obj) {
	logMu.Lock()
	defer logMu.Unlock()
	if logFile == nil {
		logFile, _ = os.OpenFile(filepath.Join(root(), "fakelog", tool+".jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	}
	v["pid"] = os.Getpid()
	raw, _ := json.Marshal(v)
	if logFile != nil {
		_, _ = logFile.Write(append(raw, '\n'))
	}
}

func logStart(tool string) {
	env := obj{}
	for _, e := range os.Environ() {
		k, v, _ := strings.Cut(e, "=")
		for _, p := range []string{"CLAUDE", "CODEX", "NOVA_", "ANTHROPIC", "OPENAI", "BASH_ENV", "GEMINI"} {
			if strings.HasPrefix(k, p) && k != "NOVA_SKIP_SHELL_PATH" && k != "NOVA_DISABLE_KEYCHAIN" && k != "NOVA_DISABLE_TAILSCALE_LISTEN" {
				env[k] = v
			}
		}
	}
	cwd, _ := os.Getwd()
	logLine(tool, obj{"start": obj{"argv": os.Args[1:], "env": env, "cwd": cwd}})
}

func write(v any) {
	raw, _ := json.Marshal(v)
	outMu.Lock()
	defer outMu.Unlock()
	_, _ = os.Stdout.Write(append(raw, '\n'))
}

// watchParent ends the process when the daemon that started it is gone.
func watchParent() {
	go func() {
		for {
			time.Sleep(500 * time.Millisecond)
			if os.Getppid() == 1 {
				os.Exit(0)
			}
		}
	}()
}

func readLines(fn func(obj)) {
	in := bufio.NewReaderSize(os.Stdin, 1<<20)
	for {
		line, err := in.ReadBytes('\n')
		var m obj
		if json.Unmarshal(line, &m) == nil {
			fn(m)
		}
		if err != nil {
			return
		}
	}
}

var gateRE = regexp.MustCompile(`\[gate:(\w+)\]`)

// passed reports whether the scenario opened a gate.
func passed(name string) bool {
	_, err := os.Stat(filepath.Join(root(), "gates", name))
	return err == nil
}

// drain drops a stop meant for an earlier turn.
func drain(ch chan struct{}) {
	for {
		select {
		case <-ch:
		default:
			return
		}
	}
}

// wake is the time a CLI needs before it reacts to a prompt. Drivers announce
// the turn right after writing the prompt; an instant reaction could overtake
// that.
func wake() { time.Sleep(40 * time.Millisecond) }

// think pauses after an answer. A turn that ends at once makes the original
// send the answer a second time, as a message.
func think() { time.Sleep(200 * time.Millisecond) }

func has(args []string, s string) bool {
	for _, a := range args {
		if a == s {
			return true
		}
	}
	return false
}

func after(args []string, s string) string {
	for i, a := range args {
		if a == s && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func dig(v any, path ...string) any {
	for _, p := range path {
		m, ok := v.(obj)
		if !ok {
			return nil
		}
		v = m[p]
	}
	return v
}

func str(v any) string { s, _ := v.(string); return s }

// promptText joins the text of a prompt's content blocks. Tags are only read
// from the last block, which holds what the user typed.
func promptText(content any) string {
	if s, ok := content.(string); ok {
		return s
	}
	blocks, _ := content.([]any)
	last := ""
	for _, b := range blocks {
		if t := str(dig(b, "text")); t != "" && !strings.HasPrefix(t, "[Attachment") && !strings.HasPrefix(t, "[System Instructions]") {
			last = t
		}
	}
	return last
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	if len(s) > 120 {
		s = s[:120]
	}
	return s
}

// editNotes appends a line to notes.txt, which gives a turn a real diff.
func editNotes(tool string) string {
	cwd, _ := os.Getwd()
	p := filepath.Join(cwd, "notes.txt")
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err == nil {
		_, _ = f.WriteString("edited by " + tool + "\n")
		_ = f.Close()
	}
	return p
}

func sortedKeys(m obj) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
