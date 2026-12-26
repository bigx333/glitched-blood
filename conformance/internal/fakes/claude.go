package fakes

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const claudeModel = "claude-sonnet-5-6"

var claudeModels = list{
	obj{"value": "default", "resolvedModel": claudeModel, "displayName": "Default (recommended)", "description": "Sonnet 5.6 · $3/$15 per Mtok", "supportsEffort": true, "supportedEffortLevels": list{"low", "medium", "high"}},
	obj{"value": "sonnet", "resolvedModel": claudeModel, "displayName": "Sonnet", "description": "Sonnet 5.6 · Best for everyday tasks · $3/$15 per Mtok", "supportsEffort": true, "supportedEffortLevels": list{"low", "medium", "high"}},
	obj{"value": "opus", "resolvedModel": "claude-opus-5-6", "displayName": "Opus", "description": "Opus 5.6 · Most capable · $5/$25 per Mtok", "supportsEffort": true, "supportsFastMode": true},
	obj{"value": "haiku", "resolvedModel": "claude-haiku-5-5", "displayName": "Haiku", "description": "Haiku 5.5 · Fastest · $1/$5 per Mtok"},
}

func claude() {
	args := os.Args[1:]
	if has(args, "--version") {
		fmt.Println("2.1.400 (Claude Code)")
		return
	}
	if len(args) > 1 && has(args, "auth") && has(args, "status") {
		if _, err := os.Stat(root() + "/claude-logged-out"); err == nil {
			fmt.Println(`{"loggedIn": false}`)
			os.Exit(1)
		}
		fmt.Println(`{"loggedIn": true, "authMethod": "claude.ai", "email": "tester@example.com", "subscriptionType": "max"}`)
		return
	}
	watchParent()
	logStart("claude")
	c := &claudeCLI{session: after(args, "--resume"), model: after(args, "--model"), answers: map[string]chan obj{}, stop: make(chan struct{}, 8)}
	if c.session == "" {
		c.session = "claude-session-1"
		c.fresh = true
	} else if said("claude-forgets") != "" {
		c.forgot = true
	} else {
		c.resumes = true
	}
	if c.model == "" || c.model == "default" || c.model == "sonnet" {
		c.model = claudeModel
	}
	readLines(c.handle)
}

type claudeCLI struct {
	session, model string
	started        bool
	compacted      bool
	fresh          bool // begins a conversation, which the first message names
	resumes        bool // hasn't had a message since it was to resume
	forgot         bool // has no conversation of the name it was to resume
	results        int  // so far, for the totals
	turn           int

	mu      sync.Mutex
	busy    bool
	queued  []obj
	answers map[string]chan obj
	asked   int
	stop    chan struct{}
}

func (c *claudeCLI) handle(m obj) {
	kind := str(m["type"])
	logLine("claude", obj{"in": m, "prompt": kind == "user"})
	switch kind {
	case "control_request":
		id := m["request_id"]
		reply := func(body any) {
			write(obj{"type": "control_response", "response": obj{"subtype": "success", "request_id": id, "response": body}})
		}
		switch str(dig(m, "request", "subtype")) {
		case "initialize":
			reply(obj{"models": claudeModels, "commands": list{}})
		case "get_usage":
			reply(obj{"subscription_type": "max", "rate_limits_available": true, "rate_limits": obj{
				"five_hour": obj{"utilization": 12.5, "resets_at": "2099-01-01T05:00:00Z"},
				"seven_day": obj{"utilization": 40, "resets_at": "2099-01-05T00:00:00Z"},
			}})
		case "get_context_usage":
			if c.compacted {
				reply(obj{"isAutoCompactEnabled": true, "autoCompactThreshold": 160000, "totalTokens": 300, "categories": list{
					obj{"id": "messages", "name": "Messages", "tokens": 300, "kind": "used"},
					obj{"id": "free", "name": "Free space", "tokens": 199700, "kind": "free"},
				}, "apiUsage": obj{"input_tokens": 300}})
				return
			}
			reply(obj{"isAutoCompactEnabled": true, "autoCompactThreshold": 160000, "totalTokens": 1500, "categories": list{
				obj{"id": "system_prompt", "name": "System prompt", "tokens": 900, "kind": "used"},
				obj{"id": "messages", "name": "Messages", "tokens": 600, "kind": "used"},
				obj{"id": "free", "name": "Free space", "tokens": 198500, "kind": "free"},
			}, "apiUsage": obj{"input_tokens": 1500}})
		case "interrupt":
			c.mu.Lock()
			busy, queued := c.busy, c.queued
			if dig(m, "request", "cancel_queued") == true {
				c.queued = nil
			} else {
				queued = nil
			}
			c.mu.Unlock()
			for _, q := range queued {
				write(obj{"type": "command_lifecycle", "command_uuid": q["uuid"], "state": "cancelled"})
			}
			reply(obj{})
			if busy {
				c.stop <- struct{}{}
			}
		default:
			reply(obj{})
		}
	case "control_response":
		c.mu.Lock()
		ch := c.answers[str(dig(m, "response", "request_id"))]
		c.mu.Unlock()
		if ch != nil {
			body, _ := dig(m, "response", "response").(obj)
			ch <- body
		}
	case "user":
		c.mu.Lock()
		if c.busy {
			c.queued = append(c.queued, m)
			c.mu.Unlock()
			if m["uuid"] != nil {
				write(obj{"type": "command_lifecycle", "command_uuid": m["uuid"], "state": "queued"})
			}
			return
		}
		c.busy = true
		c.mu.Unlock()
		go c.run(m)
	}
}

func (c *claudeCLI) run(m obj) {
	for {
		c.oneTurn(m)
		c.mu.Lock()
		if len(c.queued) == 0 {
			c.busy = false
			c.mu.Unlock()
			return
		}
		m = c.queued[0]
		c.queued = c.queued[1:]
		c.mu.Unlock()
	}
}

func (c *claudeCLI) emit(ev obj) {
	write(obj{"type": "stream_event", "session_id": c.session, "event": ev})
}

func (c *claudeCLI) text(index int, s string) {
	c.emit(obj{"type": "content_block_delta", "index": index, "delta": obj{"type": "text_delta", "text": s}})
}

func (c *claudeCLI) tool(id, name string, input obj, output string, isErr bool) {
	write(obj{"type": "assistant", "session_id": c.session, "message": obj{"id": fmt.Sprintf("msg_claude_%d", c.turn), "role": "assistant", "content": list{obj{"type": "tool_use", "id": id, "name": name, "input": input}}}})
	write(obj{"type": "user", "session_id": c.session, "message": obj{"role": "user", "content": list{obj{"type": "tool_result", "tool_use_id": id, "content": output, "is_error": isErr}}}})
}

func (c *claudeCLI) ask(tool string, input obj) obj {
	c.mu.Lock()
	c.asked++
	id := fmt.Sprintf("claude_ask_%d", c.asked)
	ch := make(chan obj, 1)
	c.answers[id] = ch
	c.mu.Unlock()
	write(obj{"type": "control_request", "request_id": id, "request": obj{"subtype": "can_use_tool", "tool_name": tool, "tool_use_id": "toolu_" + id, "input": input}})
	select {
	case a := <-ch:
		think()
		return a
	case <-c.stop:
		c.stop <- struct{}{}
		return obj{"behavior": "interrupted"}
	}
}

// totals are the cost and the list by model of a result. With
// <root>/claude-counts they run on since the process began, as with the real
// one; else each turn is counted anew.
func (c *claudeCLI) totals() (float64, obj) {
	n := 1
	if c.counts() {
		n = c.results
	}
	return 0.0125 * float64(n), obj{c.model: obj{"inputTokens": 1200 * n, "outputTokens": 80 * n, "cacheReadInputTokens": 200 * n, "cacheCreationInputTokens": 100 * n}}
}

func (c *claudeCLI) counts() bool {
	_, err := os.Stat(root() + "/claude-counts")
	return err == nil
}

func (c *claudeCLI) result(subtype string, isErr bool, text string) {
	c.results++
	cost, models := c.totals()
	write(obj{"type": "result", "subtype": subtype, "is_error": isErr, "session_id": c.session, "result": text, "total_cost_usd": cost, "modelUsage": models,
		"usage": obj{"input_tokens": 1200, "output_tokens": 80, "cache_read_input_tokens": 200, "cache_creation_input_tokens": 100}})
}

// unused ends a turn that used nothing itself: a command of the CLI's own.
func (c *claudeCLI) unused() {
	m := obj{"type": "result", "subtype": "success", "is_error": false, "num_turns": 0, "session_id": c.session, "result": "", "total_cost_usd": 0.0125,
		"usage": obj{"input_tokens": 0, "output_tokens": 0, "cache_read_input_tokens": 0, "cache_creation_input_tokens": 0}}
	if c.counts() {
		m["total_cost_usd"], m["modelUsage"] = c.totals()
	}
	write(m)
}

// compact does what Claude Code 2.1.285 was seen to do with /compact in a
// stream: it says how it went, and then draws a line in the conversation.
func (c *claudeCLI) compact(prompt string) {
	status := func(more obj) {
		more["type"], more["subtype"], more["session_id"] = "system", "status", c.session
		write(more)
	}
	status(obj{"status": "compacting"})
	if strings.Contains(prompt, "[hang]") {
		<-c.stop
		status(obj{"status": nil, "compact_result": "failed", "compact_error": "API Error: Request was aborted."})
		c.result("interrupted", false, "")
		return
	}
	if strings.Contains(prompt, "[error]") {
		status(obj{"status": nil, "compact_result": "failed", "compact_error": "Not enough messages to compact."})
		c.unused()
		return
	}
	status(obj{"status": nil, "compact_result": "success"})
	write(obj{"type": "system", "subtype": "compact_boundary", "session_id": c.session, "compact_metadata": obj{"trigger": "manual", "pre_tokens": 1500, "post_tokens": 300}})
	write(obj{"type": "user", "session_id": c.session, "isSynthetic": true, "message": obj{"role": "user", "content": "This session is being continued from a previous conversation."}})
	write(obj{"type": "user", "session_id": c.session, "isReplay": true, "message": obj{"role": "user", "content": "<local-command-stdout>Compacted </local-command-stdout>"}})
	c.compacted = true
	// Summing up costs what a turn does, but isn't in the result's own usage.
	c.results++
	c.unused()
}

func (c *claudeCLI) oneTurn(m obj) {
	drain(c.stop)
	wake()
	prompt := promptText(dig(m, "message", "content"))
	uid := m["uuid"]
	if c.forgot {
		// An empty result, and the end. The text is in 2.1.358.
		write(obj{"type": "result", "subtype": "error_during_execution", "is_error": true, "num_turns": 0, "session_id": c.session, "total_cost_usd": 0,
			"usage": obj{"input_tokens": 0, "output_tokens": 0}, "errors": list{"No conversation found with session ID: " + c.session}})
		os.Exit(1)
	}
	if c.resumes && failsResume("claude") {
		if why := said("claude-dies"); why != "" {
			fmt.Fprintln(os.Stderr, why)
			os.Exit(1)
		}
		write(obj{"type": "result", "subtype": "error_during_execution", "is_error": true, "num_turns": 0, "session_id": c.session, "total_cost_usd": 0,
			"usage": obj{"input_tokens": 0, "output_tokens": 0}, "errors": list{"Failed to resume session"}})
		os.Exit(1)
	}
	c.resumes = false
	if !c.started {
		c.started = true
		if c.fresh {
			c.session = newID("claude-session-") // not at the start: some only ask for the usage
		}
		cwd, _ := os.Getwd()
		write(obj{"type": "system", "subtype": "init", "session_id": c.session, "model": c.model, "cwd": cwd, "tools": list{"Bash", "Write"}})
	}
	if uid != nil {
		write(obj{"type": "command_lifecycle", "command_uuid": uid, "state": "started"})
	}
	c.turn++
	if strings.HasPrefix(prompt, "/compact") {
		c.compact(prompt)
		return
	}
	c.compacted = false
	if strings.Contains(prompt, "[free]") {
		c.text(1, "That was free.")
		c.unused()
		return
	}
	c.emit(obj{"type": "message_start", "message": obj{"id": fmt.Sprintf("msg_claude_%d", c.turn), "usage": obj{"input_tokens": 1200, "output_tokens": 1}}})
	if strings.Contains(prompt, "[usage]") {
		write(obj{"type": "rate_limit_event", "session_id": c.session, "rate_limit_info": obj{"status": "allowed", "rateLimitType": "five_hour", "utilization": 0.5, "resetsAt": 4070926800}})
	}
	if strings.Contains(prompt, "[think]") {
		c.emit(obj{"type": "content_block_delta", "index": 0, "delta": obj{"type": "thinking_delta", "thinking": "Considering the request. "}})
		c.emit(obj{"type": "content_block_delta", "index": 0, "delta": obj{"type": "thinking_delta", "thinking": "Done thinking."}})
	}
	if limit := said("claude-limit"); limit != "" {
		write(obj{"type": "rate_limit_event", "session_id": c.session, "rate_limit_info": obj{"status": "rejected", "rateLimitType": "five_hour", "utilization": 1, "resetsAt": 4070926800}})
		c.result("error_during_execution", true, limit)
		return
	}
	if _, err := os.Stat(root() + "/claude-fails"); err == nil {
		c.result("error_during_execution", true, "The fake provider fails every turn.")
		return
	}
	end := func(text string) {
		if uid != nil {
			write(obj{"type": "command_lifecycle", "command_uuid": uid, "state": "completed"})
		}
		c.result("success", false, text)
	}
	switch {
	case strings.Contains(prompt, "read-only PR review"):
		// The first review finds what <root>/review.json says, later ones nothing.
		report, err := os.ReadFile(root() + "/review.json")
		if err != nil {
			report = []byte(`{"verdict":"clean","summary":"Nothing left.","findings":[]}`)
		}
		_ = os.Remove(root() + "/review.json")
		c.text(1, strings.TrimSpace(string(report)))
	case strings.Contains(prompt, "[tool]"):
		c.text(1, "Running a command. ")
		c.tool(fmt.Sprintf("toolu_cmd_%d", c.turn), "Bash", obj{"command": "echo hello", "description": "Say hello"}, "hello\n", false)
		p := editNotes("claude")
		c.tool(fmt.Sprintf("toolu_edit_%d", c.turn), "Write", obj{"file_path": p, "content": "edited by claude\n"}, "File written", false)
		c.tool(fmt.Sprintf("toolu_fail_%d", c.turn), "Bash", obj{"command": "false"}, "exit status 1", true)
		c.text(2, "Edited notes.txt.")
	case strings.Contains(prompt, "[server]"):
		// It lets a program run on, as a dev server would.
		c.tool(fmt.Sprintf("toolu_server_%d", c.turn), "Bash", obj{"command": "sleep 60 &"}, "", false)
		time.Sleep(300 * time.Millisecond)
		server := exec.Command("/bin/sleep", "60")
		if err := server.Start(); err != nil {
			panic(err)
		}
		c.text(1, "It serves.")
	case strings.Contains(prompt, "[ask]"):
		a := c.ask("Bash", obj{"command": "rm -rf build", "description": "Delete the build directory"})
		c.text(1, "Permission: "+str(a["behavior"])+".")
	case strings.Contains(prompt, "[takeback]"):
		// It asks, and then no longer waits for the answer.
		input := obj{"command": "rm -rf build", "description": "Delete the build directory"}
		write(obj{"type": "control_request", "request_id": "claude_withdrawn", "request": obj{"subtype": "can_use_tool", "tool_name": "Bash", "tool_use_id": "toolu_withdrawn", "input": input}})
		for !passed("asked") {
			time.Sleep(10 * time.Millisecond)
		}
		write(obj{"type": "control_cancel_request", "request_id": "claude_withdrawn"})
		for !passed("seen") {
			time.Sleep(10 * time.Millisecond)
		}
		c.text(1, "Went on without an answer.")
	case strings.Contains(prompt, "[errors]"):
		write(obj{"type": "result", "subtype": "error_during_execution", "is_error": true, "session_id": c.session, "errors": list{"No conversation found", "Second reason"}, "total_cost_usd": 0, "usage": obj{"input_tokens": 0, "output_tokens": 0}})
		return
	case strings.Contains(prompt, "[clarify]"):
		a := c.ask("AskUserQuestion", obj{"questions": list{obj{"question": "Which color?", "header": "Color", "multiSelect": false,
			"options": list{obj{"label": "Red", "description": "Warm"}, obj{"label": "Blue", "description": "Cool"}}}}})
		c.text(1, fmt.Sprintf("Answer: %v.", dig(a, "updatedInput", "answers")))
	case strings.Contains(prompt, "[hang]"):
		c.text(1, "Working on it")
		<-c.stop
		c.result("interrupted", false, "")
		return
	case strings.Contains(prompt, "[until-steer]"):
		c.text(1, "Waiting for a steer.")
		for waiting := true; waiting; {
			select {
			case <-c.stop:
				c.result("interrupted", false, "")
				return
			case <-time.After(10 * time.Millisecond):
				c.mu.Lock()
				waiting = len(c.queued) == 0
				c.mu.Unlock()
			}
		}
	case gateRE.MatchString(prompt):
		name := gateRE.FindStringSubmatch(prompt)[1]
		c.text(1, "At gate "+name+".")
		for !passed(name) {
			select {
			case <-c.stop:
				c.result("interrupted", false, "")
				return
			case <-time.After(5 * time.Millisecond):
			}
		}
		c.text(1, " Passed.")
	case strings.Contains(prompt, "[slow]"):
		for i := range 10 {
			select {
			case <-c.stop:
				c.result("interrupted", false, "")
				return
			case <-time.After(40 * time.Millisecond):
			}
			c.text(1, fmt.Sprintf("chunk %d ", i))
		}
	case strings.Contains(prompt, "[error]"):
		c.result("error_during_execution", true, "The fake provider failed.")
		return
	case strings.Contains(prompt, "[crash]"):
		c.text(1, "About to crash")
		time.Sleep(50 * time.Millisecond)
		fmt.Fprintln(os.Stderr, "claude: fake crash")
		os.Exit(3)
	default:
		c.text(1, "Echo: ")
		c.text(1, firstLine(prompt))
	}
	select {
	case <-c.stop:
		c.result("interrupted", false, "")
		return
	default:
	}
	end("")
	if strings.Contains(prompt, "[suggest]") {
		write(obj{"type": "prompt_suggestion", "session_id": c.session, "suggestion": "Now run the tests"})
	}
}
