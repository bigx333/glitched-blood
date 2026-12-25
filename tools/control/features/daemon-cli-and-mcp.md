# Daemon, CLI and MCP

The daemon tells its state, pairs other devices with a code that works once, and offers its tools to agents.

## Sub-features

- `daemon-status` tells whether it runs, on which port and with which data.
- `daemon-pair` makes a code, takes it once and refuses it afterwards.
- `cli-hub-list` lists the hubs.
- `mcp-stdio` lists tools, finds more by searching, and runs them.

## How to get to it (user POV)

- `nova status`, `nova pair`, `nova hub list`, and `nova mcp` as an MCP server.

## Driving it with control-nova

Preconditions: `control-nova launch --headless`, or any run.

- **Status.** `control-nova cli status --json` says `running` and `ready`.
- **Pair.** `control-nova cli pair --json`, then `POST {"code": …}` to `<localAddress>/api/pair/redeem`: 200 with a token, then 409.
- **Tools.** `control-nova mcp list` has 12 tools; `control-nova mcp issue_list` runs one that is found by searching.
- **Proof.** `journeys.py cli_pairing_and_mcp`

## Gotchas

- The original's own description names 7 tools at once. Its program answers 12, and so does ours.
- The token a pairing gives is real for that run. Don't paste it anywhere.
