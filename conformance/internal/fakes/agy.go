package fakes

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

func agy() {
	args := os.Args[1:]
	if has(args, "--version") {
		fmt.Println("1.9.0")
		return
	}
	if !has(args, "acp") {
		fmt.Fprintln(os.Stderr, "fake agy: unsupported arguments")
		os.Exit(2)
	}
	watchParent()
	logStart("agy")
	c := &agyCLI{answers: map[string]chan any{}, stop: make(chan struct{}, 8), model: "gemini-4-pro", mode: "default", effort: "medium"}
	readLines(c.handle)
}

type agyCLI struct {
	mu                  sync.Mutex
	session             string
	model, mode, effort string
	turn, asked         int
	busy                bool
	answers             map[string]chan any
	stop                chan struct{}
}

func (c *agyCLI) options() list {
	return list{
		obj{"id": "model", "name": "Model", "category": "model", "type": "select", "currentValue": c.model,
			"options": list{obj{"value": "gemini-4-pro", "name": "Gemini 4 Pro"}, obj{"value": "gemini-4-flash", "name": "Gemini 4 Flash"}}},
		obj{"id": "mode", "name": "Mode", "category": "mode", "type": "select", "currentValue": c.mode,
			"options": list{obj{"value": "default", "name": "Default"}, obj{"value": "acceptEdits", "name": "Accept edits"}, obj{"value": "plan", "name": "Plan"}}},
		obj{"id": "effort", "name": "Effort", "category": "thought_level", "type": "select", "currentValue": c.effort,
			"options": list{obj{"value": "low", "name": "Low"}, obj{"value": "medium", "name": "Medium"}, obj{"value": "high", "name": "High"}}},
	}
}

func (c *agyCLI) update(u obj) {
	write(obj{"jsonrpc": "2.0", "method": "session/update", "params": obj{"sessionId": c.session, "update": u}})
}

func (c *agyCLI) handle(m obj) {
	method := str(m["method"])
	fails := method == "session/load" && failsResume("agy")
	logLine("agy", obj{"in": m, "prompt": method == "session/prompt" || fails})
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
		reply(obj{"protocolVersion": 1, "agentInfo": obj{"name": "agy", "version": "1.9.0"}, "agentCapabilities": obj{
			"loadSession": true, "promptCapabilities": obj{"image": true, "embeddedContext": true}, "mcpCapabilities": obj{"http": true}}})
	case "session/new":
		c.session = "agy-session-1"
		if _, err := os.Stat(root() + "/agy-forgets"); err == nil {
			c.session = "agy-session-2"
		} else if _, err := os.Stat(root() + "/new-ids"); err == nil {
			// The next number, which counts only once it has a user's message:
			// some sessions are opened to see what there is, or to predict.
			for n := 1; ; n++ {
				c.session = fmt.Sprintf("agy-session-%d", n)
				if _, err := os.Stat(root() + "/fakelog/" + c.session + ".id"); err != nil {
					break
				}
			}
		}
		reply(obj{"sessionId": c.session, "configOptions": c.options(), "availableCommands": list{obj{"name": "compact", "description": "Compact the session"}}})
	case "session/load":
		if fails {
			write(obj{"jsonrpc": "2.0", "id": id, "error": obj{"code": -32000, "message": "Failed to load session " + str(dig(m, "params", "sessionId")) + ": language server did not start"}})
			return
		}
		if _, err := os.Stat(root() + "/agy-forgets"); err == nil {
			write(obj{"jsonrpc": "2.0", "id": id, "error": obj{"code": -32000, "message": "Failed to load session " + str(dig(m, "params", "sessionId")) + ": conversation not found"}})
			return
		}
		c.session = str(dig(m, "params", "sessionId"))
		c.update(obj{"sessionUpdate": "agent_message_chunk", "content": obj{"type": "text", "text": "old history"}})
		reply(obj{"configOptions": c.options()})
	case "session/set_config_option":
		v := str(dig(m, "params", "value"))
		switch str(dig(m, "params", "configId")) {
		case "model":
			c.model = v
		case "mode":
			c.mode = v
		case "effort":
			c.effort = v
		}
		reply(obj{"configOptions": c.options()})
	case "session/cancel":
		c.mu.Lock()
		busy := c.busy
		c.mu.Unlock()
		if busy {
			c.stop <- struct{}{}
		}
	case "session/prompt":
		c.mu.Lock()
		c.turn++
		c.busy = true
		n := c.turn
		c.mu.Unlock()
		side := strings.HasPrefix(promptText(dig(m, "params", "prompt")), "Predict the next message")
		if _, err := os.Stat(root() + "/new-ids"); err == nil && !side {
			_ = os.WriteFile(root()+"/fakelog/"+c.session+".id", nil, 0o644)
		}
		go func() {
			reason, rpcErr := c.run(n, promptText(dig(m, "params", "prompt")))
			c.mu.Lock()
			c.busy = false
			c.mu.Unlock()
			if rpcErr != "" {
				write(obj{"jsonrpc": "2.0", "id": id, "error": obj{"code": -32603, "message": rpcErr}})
				return
			}
			reply(obj{"stopReason": reason, "usage": obj{"inputTokens": 700, "outputTokens": 60, "totalTokens": 760}})
		}()
	default:
		if id != nil {
			write(obj{"jsonrpc": "2.0", "id": id, "error": obj{"code": -32601, "message": "method not found"}})
		}
	}
}

func (c *agyCLI) run(n int, prompt string) (string, string) {
	drain(c.stop)
	wake()
	say := func(s string) {
		c.update(obj{"sessionUpdate": "agent_message_chunk", "content": obj{"type": "text", "text": s}})
	}
	if strings.HasPrefix(prompt, "Predict the next message") {
		// This side job quotes the conversation, tags included.
		say("Run the tests")
		return "end_turn", ""
	}
	if strings.Contains(prompt, "[think]") {
		c.update(obj{"sessionUpdate": "agent_thought_chunk", "content": obj{"type": "text", "text": "Pondering."}})
	}
	if strings.Contains(prompt, "[plan]") {
		c.update(obj{"sessionUpdate": "plan", "entries": list{obj{"content": "Read the code", "status": "completed"}, obj{"content": "Change it", "status": "in_progress"}, obj{"content": "Test it", "status": "pending"}}})
	}
	switch {
	case strings.Contains(prompt, "[tool]"):
		call := fmt.Sprintf("call-%d", n)
		c.update(obj{"sessionUpdate": "tool_call", "toolCallId": call, "title": "echo hello", "kind": "execute", "status": "in_progress", "rawInput": obj{"command": "echo hello"}})
		c.update(obj{"sessionUpdate": "tool_call_update", "toolCallId": call, "status": "completed", "content": list{obj{"type": "content", "content": obj{"type": "text", "text": "hello\n"}}}})
		p := editNotes("agy")
		c.update(obj{"sessionUpdate": "tool_call", "toolCallId": call + "-edit", "title": "Edit notes.txt", "kind": "edit", "status": "completed", "locations": list{obj{"path": p}}})
		say("Edited notes.txt.")
	case strings.Contains(prompt, "[ask]"):
		c.mu.Lock()
		c.asked++
		id := fmt.Sprintf("perm-%d", c.asked)
		ch := make(chan any, 1)
		c.answers[id] = ch
		c.mu.Unlock()
		write(obj{"jsonrpc": "2.0", "id": id, "method": "session/request_permission", "params": obj{"sessionId": c.session,
			"toolCall": obj{"toolCallId": "call-ask", "title": "rm -rf build", "kind": "execute", "rawInput": obj{"command": "rm -rf build"}},
			"options":  list{obj{"optionId": "yes", "name": "Allow", "kind": "allow_once"}, obj{"optionId": "yes-always", "name": "Always", "kind": "allow_always"}, obj{"optionId": "no", "name": "Reject", "kind": "reject_once"}}}})
		select {
		case a := <-ch:
			think()
			say(fmt.Sprintf("Outcome: %v %v.", dig(a, "outcome", "outcome"), dig(a, "outcome", "optionId")))
		case <-c.stop:
			return "cancelled", ""
		}
	case strings.Contains(prompt, "[hang]"):
		say("Working on it.")
		<-c.stop
		return "cancelled", ""
	case strings.Contains(prompt, "[error]"):
		return "", "The fake provider failed."
	case strings.Contains(prompt, "[crash]"):
		say("About to crash")
		time.Sleep(50 * time.Millisecond)
		fmt.Fprintln(os.Stderr, "agy: fake crash")
		os.Exit(3)
	default:
		say("Echo: ")
		say(firstLine(prompt))
	}
	c.update(obj{"sessionUpdate": "usage_update", "used": 760, "size": 1000000, "cost": obj{"amount": 0.002, "currency": "USD"}})
	return "end_turn", ""
}
