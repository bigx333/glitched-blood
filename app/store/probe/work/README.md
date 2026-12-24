# Comparing part B of the store with the original

`calls.txt` lists calls to the project, issue, automation, preference, MCP, skill, usage, notification and search functions. `compare.py` runs them through the original's store package and the port, then compares results, errors and the rows left in the database, with ids and current times replaced.

```sh
# A scratch copy of the original; never build in the original itself.
mkdir -p "$TMP/go" && git -C <original> archive HEAD | tar -xf - -C "$TMP/go"
mkdir -p "$TMP/go/cmd/storecmp" && cp main.go.txt "$TMP/go/cmd/storecmp/main.go"
(cd "$TMP/go" && go build -o "$TMP/go-work" ./cmd/storecmp)
blood build nova.store.probe.work.main -o "$TMP/blood-work"
python3 -I compare.py "$TMP/go-work" "$TMP/blood-work" calls.txt
```

Only the wording of JSON decode errors should differ.
