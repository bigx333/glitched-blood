package fakes

import (
	"fmt"
	"os"
	"strings"
)

// MCPAnswer is what the fake MCP server replies to a request. It is shared by
// the stdio command and the HTTP server in the scenarios.
func MCPAnswer(m map[string]any, env string) map[string]any {
	id, ok := m["id"]
	if !ok || id == nil {
		return nil
	}
	reply := func(v any) obj { return obj{"jsonrpc": "2.0", "id": id, "result": v} }
	switch str(m["method"]) {
	case "initialize":
		return reply(obj{"protocolVersion": "2025-03-26", "capabilities": obj{"tools": obj{}}, "serverInfo": obj{"name": "fake", "version": "1"}, "instructions": "Be kind."})
	case "tools/list":
		return reply(obj{"tools": list{
			obj{"name": "echo", "description": "Echo the text", "inputSchema": obj{"type": "object", "properties": obj{"text": obj{"type": "string"}}}, "annotations": obj{"readOnlyHint": true}},
			obj{"name": "fail", "description": "Always fails", "inputSchema": obj{"type": "object"}},
		}})
	case "tools/call":
		switch str(dig(m, "params", "name")) {
		case "echo":
			return reply(obj{"content": list{obj{"type": "text", "text": fmt.Sprint(dig(m, "params", "arguments", "text"), env)}}})
		case "fail":
			return reply(obj{"content": list{obj{"type": "text", "text": "no"}}, "isError": true})
		}
	}
	return obj{"jsonrpc": "2.0", "id": id, "error": obj{"code": -32601, "message": "unknown"}}
}

func mcpServer() {
	if has(os.Args, "--broken") {
		fmt.Fprintln(os.Stderr, "mcp-fake: refusing to start")
		os.Exit(4)
	}
	watchParent()
	readLines(func(m obj) {
		if a := MCPAnswer(m, strings.TrimSpace(" "+os.Getenv("FAKE_SUFFIX"))); a != nil {
			write(a)
			if m["method"] == "tools/call" && has(os.Args, "--once") {
				os.Exit(0)
			}
		}
	})
}
