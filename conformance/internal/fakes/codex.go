package fakes

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

func codex() {
	args := os.Args[1:]
	if has(args, "--version") {
		fmt.Println("codex-cli 0.160.0")
		return
	}
	if has(args, "login") && has(args, "status") {
		fmt.Println("Logged in using ChatGPT (tester@example.com)")
		return
	}
	if !has(args, "app-server") {
		fmt.Fprintln(os.Stderr, "fake codex: unsupported arguments")
		os.Exit(2)
	}
	watchParent()
	logStart("codex")
	c := &codexCLI{answers: map[string]chan any{}, stop: make(chan struct{}, 8)}
	readLines(c.handle)
}

type codexCLI struct {
	mu      sync.Mutex
	thread  string
	turn    int
	active  string
	total   int
	asked   int
	answers map[string]chan any
	stop    chan struct{}
}

func codexNote(method string, params obj) {
	write(obj{"jsonrpc": "2.0", "method": method, "params": params})
}

func codexUsage(used float64) obj {
	return obj{"limitId": "codex", "planType": "plus",
		"primary":   obj{"usedPercent": used, "windowDurationMins": 300, "resetsAt": 4070926800},
		"secondary": obj{"usedPercent": 30, "windowDurationMins": 10080, "resetsAt": 4071254400}}
}

func (c *codexCLI) handle(m obj) {
	method := str(m["method"])
	why := ""
	if method == "thread/resume" {
		why = said("codex-cannot-resume")
		if failsResume("codex") {
			why = "failed to load thread history for thread "
		}
	}
	// A process that can't resume gets no message, and is of interest too.
	logLine("codex", obj{"in": m, "prompt": method == "turn/start" || method == "thread/compact/start" || why != ""})
	id := m["id"]
	reply := func(v any) { write(obj{"jsonrpc": "2.0", "id": id, "result": v}) }
	switch method {
	case "":
		c.mu.Lock()
		ch := c.answers[fmt.Sprint(id)]
		c.mu.Unlock()
		if ch != nil {
			ch <- m["result"]
		}
	case "initialize":
		reply(obj{"userAgent": "codex/0.160.0"})
	case "model/list":
		if str(dig(m, "params", "cursor")) == "" {
			reply(obj{"data": list{
				obj{"id": "gpt-6-codex", "model": "gpt-6-codex", "displayName": "GPT-6 Codex", "isDefault": true, "contextWindow": 400000,
					"inputModalities": list{"text", "image"}, "supportedReasoningEfforts": list{obj{"reasoningEffort": "low"}, obj{"reasoningEffort": "high"}},
					"serviceTiers": list{obj{"id": "fast"}}},
			}, "nextCursor": "page2"})
			return
		}
		reply(obj{"data": list{
			obj{"id": "gpt-6-mini", "model": "gpt-6-mini", "displayName": "GPT-6 Mini", "inputModalities": list{"text"}, "supportedReasoningEfforts": list{}, "serviceTiers": list{}},
			obj{"id": "gpt-hidden", "model": "gpt-hidden", "displayName": "Hidden", "hidden": true},
		}})
	case "account/rateLimits/read":
		reply(obj{"rateLimits": codexUsage(20)})
	case "thread/start", "thread/resume":
		if t := str(dig(m, "params", "threadId")); t != "" {
			if why != "" {
				write(obj{"jsonrpc": "2.0", "id": id, "error": obj{"code": -32600, "message": why + t}})
				return
			}
			c.thread = t
		} else {
			c.thread = newID("codex-thread-")
		}
		reply(obj{"thread": obj{"id": c.thread}, "model": "gpt-6-codex", "cwd": dig(m, "params", "cwd")})
	case "thread/sample":
		reply(obj{"text": "Run the tests"})
	case "turn/start":
		c.mu.Lock()
		c.turn++
		c.active = fmt.Sprintf("codex-turn-%d", c.turn)
		turn := c.active
		c.mu.Unlock()
		reply(obj{"turn": obj{"id": turn, "status": "inProgress"}})
		go c.run(turn, c.turn, promptText(dig(m, "params", "input")))
	case "thread/compact/start":
		// The answer is empty; the work is a turn with one item.
		c.mu.Lock()
		c.turn++
		c.active = fmt.Sprintf("codex-turn-%d", c.turn)
		turn := c.active
		c.mu.Unlock()
		reply(obj{})
		go func() {
			item := obj{"threadId": c.thread, "turnId": turn, "item": obj{"type": "contextCompaction", "id": "compact-" + turn}}
			codexNote("turn/started", obj{"threadId": c.thread, "turn": obj{"id": turn}})
			codexNote("item/started", item)
			think()
			codexNote("thread/tokenUsage/updated", obj{"threadId": c.thread, "turnId": turn, "tokenUsage": obj{
				"total": obj{"inputTokens": 1300, "outputTokens": 200, "totalTokens": 1500}, "last": obj{"inputTokens": 200, "outputTokens": 100, "totalTokens": 300}, "modelContextWindow": 400000}})
			codexNote("item/completed", item)
			c.finish(turn, "completed", "")
		}()
	case "turn/steer":
		reply(obj{"turnId": c.active})
		time.Sleep(150 * time.Millisecond) // the daemon files the steer first
		codexNote("item/agentMessage/delta", obj{"itemId": "steer", "delta": " Steered: " + firstLine(promptText(dig(m, "params", "input"))) + "."})
		c.stop <- struct{}{}
	case "turn/interrupt":
		reply(obj{})
		c.mu.Lock()
		turn := c.active
		c.mu.Unlock()
		if turn != "" {
			c.finish(turn, "interrupted", "")
			select {
			case c.stop <- struct{}{}:
			default:
			}
		}
	default:
		if id != nil {
			reply(obj{})
		}
	}
}

func (c *codexCLI) finish(turn, status, errMsg string) {
	c.mu.Lock()
	if turn == "" || c.active != turn {
		c.mu.Unlock()
		return
	}
	c.active = ""
	c.mu.Unlock()
	t := obj{"id": turn, "status": status}
	if errMsg != "" {
		t["error"] = obj{"message": errMsg}
	}
	codexNote("turn/completed", obj{"threadId": c.thread, "turn": t})
}

func (c *codexCLI) request(method string, params obj) any {
	c.mu.Lock()
	c.asked++
	id := fmt.Sprintf("ask-%d", c.asked)
	ch := make(chan any, 1)
	c.answers[id] = ch
	c.mu.Unlock()
	write(obj{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	select {
	case a := <-ch:
		think()
		return a
	case <-c.stop:
		return nil
	}
}

func (c *codexCLI) run(turn string, n int, prompt string) {
	drain(c.stop)
	wake()
	item := fmt.Sprintf("item-%d", n)
	live := func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.active == turn
	}
	say := func(s string) {
		if !live() {
			return
		}
		codexNote("item/agentMessage/delta", obj{"threadId": c.thread, "turnId": turn, "itemId": item, "delta": s})
	}
	codexNote("turn/started", obj{"threadId": c.thread, "turn": obj{"id": turn}})
	if limit := said("codex-limit"); limit != "" {
		c.finish(turn, "failed", limit)
		return
	}
	if strings.Contains(prompt, "[think]") {
		codexNote("item/reasoning/summaryTextDelta", obj{"itemId": item + "-r", "delta": "Weighing options."})
	}
	switch {
	case strings.Contains(prompt, "[tool]"):
		cmd := obj{"id": item + "-cmd", "type": "commandExecution", "command": list{"echo", "hello"}, "status": "inProgress"}
		codexNote("item/started", obj{"item": cmd})
		codexNote("item/commandExecution/outputDelta", obj{"itemId": item + "-cmd", "delta": "hello\n"})
		codexNote("item/completed", obj{"item": obj{"id": item + "-cmd", "type": "commandExecution", "command": list{"echo", "hello"}, "status": "completed", "aggregatedOutput": "hello\n", "exitCode": 0, "durationMs": 5}})
		p := editNotes("codex")
		ch := list{obj{"path": p, "kind": "update"}}
		codexNote("item/started", obj{"item": obj{"id": item + "-edit", "type": "fileChange", "changes": ch}})
		codexNote("item/completed", obj{"item": obj{"id": item + "-edit", "type": "fileChange", "changes": ch, "status": "completed"}})
		codexNote("item/completed", obj{"item": obj{"id": item + "-mcp", "type": "mcpToolCall", "server": "docs", "tool": "lookup", "status": "completed"}})
		codexNote("item/completed", obj{"item": obj{"id": item + "-bad", "type": "commandExecution", "command": "false", "status": "failed", "exitCode": 1}})
		say("Edited notes.txt.")
	case strings.Contains(prompt, "[new-items]"):
		// As newer releases write them: objects where there were texts.
		ch := list{obj{"path": editNotes("codex"), "kind": obj{"type": "update", "move_path": nil}, "diff": "@@ -0,0 +1 @@\n+edited by codex\n"}}
		codexNote("item/started", obj{"threadId": c.thread, "turnId": turn, "item": obj{"id": item + "-edit", "type": "fileChange", "changes": ch, "status": "inProgress"}})
		codexNote("item/completed", obj{"threadId": c.thread, "turnId": turn, "item": obj{"id": item + "-edit", "type": "fileChange", "changes": ch, "status": "completed"}})
		call := obj{"id": item + "-mcp", "type": "mcpToolCall", "server": "docs", "tool": "lookup", "arguments": obj{"q": 5}, "status": "inProgress"}
		codexNote("item/started", obj{"threadId": c.thread, "turnId": turn, "item": call})
		codexNote("item/completed", obj{"threadId": c.thread, "turnId": turn, "item": obj{"id": item + "-mcp", "type": "mcpToolCall", "server": "docs", "tool": "lookup", "arguments": obj{"q": 5}, "status": "failed", "error": obj{"message": "q must be a text"}}})
		say("Edited and looked up.")
	case strings.Contains(prompt, "[subagent]"):
		// Its own subagents are further threads on the same connection.
		say("Asking a helper. ")
		codexNote("turn/started", obj{"threadId": "codex-child", "turn": obj{"id": "child-turn"}})
		codexNote("item/agentMessage/delta", obj{"threadId": "codex-child", "turnId": "child-turn", "itemId": "child-item", "delta": "The helper speaks. "})
		codexNote("turn/completed", obj{"threadId": "codex-child", "turn": obj{"id": "child-turn", "status": "completed"}})
		time.Sleep(400 * time.Millisecond)
		say("The helper is done, and so am I.")
	case strings.Contains(prompt, "[takeback]"):
		write(obj{"jsonrpc": "2.0", "id": "withdrawn", "method": "item/commandExecution/requestApproval", "params": obj{"threadId": c.thread, "turnId": turn, "itemId": item + "-cmd", "command": "rm -rf build", "reason": "Delete the build directory"}})
		for !passed("asked") {
			time.Sleep(10 * time.Millisecond)
		}
		codexNote("serverRequest/resolved", obj{"threadId": c.thread, "requestId": "withdrawn"})
		for !passed("seen") {
			time.Sleep(10 * time.Millisecond)
		}
		say("Went on without an answer.")
	case strings.Contains(prompt, "[ask]"):
		a := c.request("item/commandExecution/requestApproval", obj{"itemId": item + "-cmd", "command": "rm -rf build", "reason": "Delete the build directory"})
		say(fmt.Sprintf("Decision: %v.", dig(a, "decision")))
	case strings.Contains(prompt, "[clarify]"):
		a := c.request("item/tool/requestUserInput", obj{"itemId": item, "questions": list{obj{"id": "color", "question": "Which color?", "options": list{obj{"label": "Red"}, obj{"label": "Blue"}}}}})
		say(fmt.Sprintf("Answer: %v.", dig(a, "answers", "color", "answers")))
	case strings.Contains(prompt, "[hang]"):
		say("Working on it.")
		<-c.stop
	case strings.Contains(prompt, "[error]"):
		c.finish(turn, "failed", "The fake provider failed.")
		return
	case strings.Contains(prompt, "[crash]"):
		say("About to crash")
		time.Sleep(50 * time.Millisecond)
		fmt.Fprintln(os.Stderr, "codex: fake crash")
		os.Exit(3)
	default:
		say("Echo: ")
		say(firstLine(prompt))
	}
	if !live() {
		return
	}
	c.mu.Lock()
	c.total += 1000
	total := c.total
	c.mu.Unlock()
	last := obj{"inputTokens": 900, "cachedInputTokens": 100, "outputTokens": 100, "reasoningOutputTokens": 10, "totalTokens": 1000}
	codexNote("thread/tokenUsage/updated", obj{"threadId": c.thread, "turnId": turn, "tokenUsage": obj{
		"total": obj{"inputTokens": total * 9 / 10, "cachedInputTokens": total / 10, "outputTokens": total / 10, "reasoningOutputTokens": total / 100, "totalTokens": total},
		"last":  last, "modelContextWindow": 400000}})
	codexNote("account/rateLimits/updated", obj{"rateLimits": codexUsage(21)})
	c.finish(turn, "completed", "")
}
