# Golden scenarios

`claude.json` (and one file per driver) holds scenarios: a fake CLI as a shell script, the caller's steps, and under `golden` what the Go package did with them: the arguments and stdin the CLI got, and the results and events the caller got. IDs, times, durations and the temporary directory are masked. `golden_tests.blood` plays them and compares.

`pure.json` holds a few thousand made-up inputs for the functions without side effects, each with the Go package's answer. `pure_tests.blood` compares.

- `scenarios.py` writes the scenarios, `pure.py` the inputs.
- `record.sh COPY` records them with the Go package in `COPY`, a scratch copy of the original's `go.mod`, `go.sum` and `internal/`. Never point it at the original. No real CLI can be started: the fakes are named by their full path, and `PATH` holds system tools only.
- `record_test.go.txt` is what it adds to the copy.

The port does some things differently on purpose (`docs/original-bugs.md`). The inputs leave those out, and tests of their own cover them: a subagent's lines in a Claude Code session, and an MCP call of Codex whose error is an object. What a turn used is compared less strictly: any cost will do, and a figure may be zero where the original kept the turn before's (bug 320).
