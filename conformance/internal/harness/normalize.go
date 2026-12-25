package harness

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	uuidRE   = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	shaRE    = regexp.MustCompile(`\b[0-9a-f]{40}\b`)
	hex64RE  = regexp.MustCompile(`\b[0-9a-f]{64}\b`)
	timeRE   = regexp.MustCompile(`\b(\d{4})-\d\d-\d\d[T ]\d\d:\d\d:\d\d(\.\d+)?(Z|[+-]\d\d:?\d\d)?`)
	pairRE   = regexp.MustCompile(`\bNOVA-[A-Z0-9]{4}-[A-Z0-9]{4}\b`)
	hash32RE = regexp.MustCompile(`gitdir:([0-9a-f]{32})\b`) // hash of a path below the root
	suffixRE = regexp.MustCompile(`[a-z0-9][-_]([0-9a-f]{16}|[0-9a-f]{8})\b`)
	runRE    = regexp.MustCompile(`\((Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec) \d{1,2} \d\d:\d\d\)`) // automation run titles
	pidRE    = regexp.MustCompile(`\bpid([= ])\d+`)
	tempRE   = regexp.MustCompile(`([a-z]-)\d{6,10}\b`)                                           // os.MkdirTemp
	fixRE    = regexp.MustCompile(`(\bnova-pr-(?:fix|review-sandbox|review)-)[0-9a-zA-Z-]{6,}\b`) // whose end each program makes up its own way
	hexRE    = regexp.MustCompile(`\b[0-9a-f]{7,16}\b`)
)

// Keys whose values say how long something took. They vanish when zero, so
// they are removed instead of masked.
var durationKeys = map[string]bool{"durationMs": true, "duration_ms": true, "latencyMs": true, "latency_ms": true, "elapsedMs": true, "elapsed_ms": true, "uptimeSeconds": true}

// Keys that always hold a process or random value.
var hiddenKeys = map[string]string{
	"pid": "<pid>", "ticket": "<ticket>",
	// Positions in journals that hold random ids and times of varying length.
	"journalOffset": "<offset>", "journal_offset": "<offset>", "journalLength": "<length>", "journal_length": "<length>", "nextOffset": "<offset>",
	// Counts every event so far, including those of background work.
	"highSeq": "<seq>",
	// Counts output chunks, whose size depends on timing.
	"lastSeq": "<seq>",
}

type normalizer struct {
	replace map[string]string
	literal map[string]bool
	names   map[string]string
	clock   *clock
	now     time.Time // when the value being normalised was seen

	schedule bool // the value is an automation's next run
	order    []string
	dirty    bool
	root     string
}

func newNormalizer(root, raw string, c *clock) *normalizer {
	n := &normalizer{replace: map[string]string{}, literal: map[string]bool{}, names: map[string]string{}, clock: c, now: c.start, root: filepath.Base(root)}
	n.hide(root, "ROOT")
	n.hide(raw, "ROOT:unresolved")
	if h, err := os.Hostname(); err == nil {
		n.hide(h, "HOSTNAME")
		n.hide(strings.TrimSuffix(h, ".local"), "HOSTNAME")
	}
	if u, err := user.Current(); err == nil {
		n.hide(u.HomeDir, "REALHOME")
		n.hide(u.Username, "USER")
	}
	return n
}

func (n *normalizer) hide(v, name string) {
	if v != "" {
		n.replace[v] = "<" + name + ">"
		if len(v) >= 32 {
			// Stored hashes must be hashes of the secret, not just differ.
			n.replace[sha256Hex(v)] = "<sha256 of " + name + ">"
		}
		n.dirty = true
	}
}

func sha256Hex(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }

func (n *normalizer) hidePort(p int, name string) { n.hide(strconv.Itoa(p), name) }

func (n *normalizer) sorted() []string {
	if n.dirty {
		n.order = n.order[:0]
		for k := range n.replace {
			n.order = append(n.order, k)
		}
		sort.Slice(n.order, func(a, b int) bool {
			if len(n.order[a]) != len(n.order[b]) {
				return len(n.order[a]) > len(n.order[b])
			}
			return n.order[a] < n.order[b]
		})
		n.dirty = false
	}
	return n.order
}

// learn names every random identifier in v after where it first appeared, so
// that later appearances show which step produced it.
func (n *normalizer) learn(v any, where string) {
	switch t := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(a, b int) bool {
			if (keys[a] == "id") != (keys[b] == "id") {
				return keys[a] == "id"
			}
			return keys[a] < keys[b]
		})
		for _, k := range keys {
			n.learn(t[k], where+"."+uuidRE.ReplaceAllString(k, "*"))
			n.learn(k, where+".key")
		}
	case []any:
		for i, e := range t {
			at := strconv.Itoa(i)
			if strings.HasSuffix(where, ".$set") {
				at = "*" // the position in a set says nothing
			}
			n.learn(e, where+"."+at)
		}
	case string:
		if j := parseJSONText(t); j != nil {
			n.learn(j, where)
			return
		}
		t = fixRE.ReplaceAllString(t, "${1}<random>")
		for _, m := range hash32RE.FindAllStringSubmatch(t, -1) {
			if n.names[m[1]] == "" {
				n.names[m[1]] = "<" + where + ">"
			}
		}
		for _, re := range []*regexp.Regexp{uuidRE, shaRE, pairRE} {
			for i, m := range re.FindAllString(t, -1) {
				if n.literal[m] || n.names[m] != "" || n.replace[m] != "" {
					continue
				}
				name := where
				if i > 0 {
					name += "+" + strconv.Itoa(i)
				}
				n.name(m, "<"+name+">")
			}
		}
		// Directory and branch names end in eight random hex digits.
		for i, m := range suffixRE.FindAllStringSubmatch(uuidRE.ReplaceAllString(strings.ReplaceAll(t, n.root, ""), ""), -1) {
			if n.literal[m[1]] || n.names[m[1]] != "" {
				continue
			}
			n.names[m[1]] = fmt.Sprintf("<%s~%d>", where, i)
		}
	}
}

func (n *normalizer) name(raw, name string) {
	n.names[raw] = name
	if pairRE.MatchString(raw) {
		n.names[sha256Hex(raw)] = "<sha256 of " + name[1:]
	}
	if uuidRE.MatchString(raw) {
		n.names[raw[:8]] = strings.TrimSuffix(name, ">") + ":8>"
		n.names[strings.ReplaceAll(raw, "-", "")] = strings.TrimSuffix(name, ">") + ":hex>"
	} else if shaRE.MatchString(raw) {
		for _, l := range []int{7, 8, 10, 12} {
			n.names[raw[:l]] = fmt.Sprintf("%s:%d>", strings.TrimSuffix(name, ">"), l)
		}
	}
}

// decodeErrors matches messages that end in the JSON library's own words,
// which no port has to repeat.
var decodeErrors = regexp.MustCompile(`(?s)^(.*?(?:invalid params|invalid json body|invalid arguments|invalid tools/call params|parse error): ).*$`)

func (n *normalizer) text(s string) string {
	if n.literal[s] {
		return s
	}
	s = decodeErrors.ReplaceAllString(s, "${1}<decoder message>")
	s = fixRE.ReplaceAllString(s, "${1}<random>")
	for _, k := range n.sorted() {
		if strings.Contains(s, k) {
			s = replaceToken(s, k, n.replace[k])
		}
	}
	sub := func(re *regexp.Regexp) {
		s = re.ReplaceAllStringFunc(s, func(m string) string {
			if n.literal[m] {
				return m
			}
			if v := n.names[m]; v != "" {
				return v
			}
			return m
		})
	}
	sub(uuidRE)
	sub(hex64RE)
	sub(shaRE)
	sub(pairRE)
	sub(regexp.MustCompile(`[0-9a-f]{32}`))
	sub(hexRE)
	s = suffixRE.ReplaceAllStringFunc(s, func(m string) string {
		if v := n.names[m[2:]]; v != "" && !n.literal[m[2:]] {
			return m[:2] + v
		}
		return m
	})
	s = runRE.ReplaceAllStringFunc(s, func(m string) string { return n.clock.runTitle(m, n.now) })
	s = pidRE.ReplaceAllString(s, "pid${1}<pid>")
	s = tempRE.ReplaceAllString(s, "${1}<random>")
	s = timeRE.ReplaceAllStringFunc(s, func(m string) string { return n.clock.timeText(m, n.now, n.schedule) })
	return dayRE.ReplaceAllStringFunc(s, func(m string) string { return n.clock.dayText(m, n.now) })
}

// replaceToken replaces k in s. Numbers (ports) only match as whole numbers.
func replaceToken(s, k, v string) string {
	if _, err := strconv.Atoi(k); err != nil {
		return strings.ReplaceAll(s, k, v)
	}
	var b strings.Builder
	for {
		i := strings.Index(s, k)
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		digit := func(j int) bool { return j >= 0 && j < len(s) && s[j] >= '0' && s[j] <= '9' }
		b.WriteString(s[:i])
		if digit(i-1) || digit(i+len(k)) {
			b.WriteString(k)
		} else {
			b.WriteString(v)
		}
		s = s[i+len(k):]
	}
}

func (n *normalizer) number(x json.Number, key string) any {
	if v := n.replace[string(x)]; v != "" {
		return v
	}
	f, err := x.Float64()
	if err != nil {
		return x
	}
	const window = 40 * 24 * 3600 * 1000 // 40 days in ms
	for _, u := range []struct {
		scale float64
		name  string
	}{{1, "ms"}, {1000, "seconds"}, {1e-3, "us"}, {1e-6, "ns"}} {
		ms := f * u.scale
		if math.Abs(ms-float64(n.now.UnixMilli())) < window {
			if name := n.clock.describe(time.UnixMicro(int64(ms*1000)), n.now, n.schedule); name != "time" {
				return "<" + u.name + ", " + name + ">"
			}
			return "<" + u.name + ">"
		}
		// Files carry the real time even when the clock is shifted.
		if n.clock.shift != 0 && math.Abs(ms-float64(time.Now().UnixMilli())) < 10*60*1000 {
			return "<" + u.name + ">"
		}
	}
	if f == math.Trunc(f) && math.Abs(f) < 1e15 {
		return json.Number(strconv.FormatInt(int64(f), 10))
	}
	return json.Number(strconv.FormatFloat(f, 'g', 12, 64))
}

func (n *normalizer) value(v any) any { return n.valueAt(v, "") }

func (n *normalizer) valueAt(v any, key string) any {
	n.schedule = key == "nextRunAt" || key == "next_run_at"
	switch t := v.(type) {
	case map[string]any:
		if set, ok := t["$set"].([]any); ok && len(t) == 1 {
			return n.set(set, key)
		}
		out := make(map[string]any, len(t))
		for k, e := range t {
			if durationKeys[k] {
				continue
			}
			if h, ok := hiddenKeys[k]; ok {
				if num, isNum := e.(json.Number); isNum && num == "0" {
					out[k] = num
				} else {
					out[k] = h
				}
				continue
			}
			out[n.text(k)] = n.valueAt(e, k)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = n.valueAt(e, key)
		}
		return out
	case json.Number:
		return n.number(t, key)
	case string:
		if j := parseJSONText(t); j != nil {
			tag := "$json"
			if strings.Contains(strings.TrimSpace(t), "\n") {
				tag = "$json indented"
			}
			return map[string]any{tag: n.valueAt(j, key)}
		}
		return n.text(t)
	}
	return v
}

// set normalises a list whose order carries no meaning: sorted, without
// duplicates.
func (n *normalizer) set(items []any, key string) any {
	seen := map[string]any{}
	for _, e := range items {
		v := n.valueAt(e, key)
		raw, _ := json.Marshal(v)
		seen[string(raw)] = v
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]any, len(keys))
	for i, k := range keys {
		out[i] = seen[k]
	}
	return out
}

// Set marks a list whose order carries no meaning.
func Set(items []any) any { return M{"$set": items} }

// canonicalEvents summarises subscribe streams. Hints come from many
// goroutines, so they are a set; deltas keep their order per thread with
// adjacent text joined.
func canonicalEvents(items []any) any {
	hints := []any{}
	groups := map[string][]any{}
	async := []any{}
	ordered, other := true, []any{}
	var last float64
	for _, it := range items {
		m, _ := it.(map[string]any)
		if bootNoise(it) || cancelEcho(dig(it, "delta")) {
			continue
		}
		switch m["type"] {
		case "hint":
			h, _ := m["hint"].(map[string]any)
			last, ordered = checkSeq(h, last, ordered)
			c := copyWithout(h, "seq", "timestamp")
			c["stamped"] = h["timestamp"] != nil
			hints = append(hints, c)
		case "delta":
			d, _ := m["delta"].(map[string]any)
			last, ordered = checkSeq(d, last, ordered)
			c := copyWithout(d, "seq", "timestamp")
			if asyncDeltas[deltaKind(it)] || dig(d, "automationRun", "run", "status") == "canceled" {
				async = append(async, c)
				continue
			}
			group, _ := d["threadId"].(string)
			if group == "" {
				group = "(no thread)"
			}
			groups[group] = mergeText(groups[group], c)
		default:
			other = append(other, it)
		}
	}
	out := M{"hints": Set(hints), "deltas": groups, "seqIncreases": ordered}
	if len(async) > 0 {
		out["async"] = Set(async)
	}
	if len(other) > 0 {
		out["other"] = other
	}
	return out
}

// asyncDeltas come from work that runs beside the turn, so their place among
// the other deltas varies.
// A canceled automation run is one of them: the cancel call and the end of the
// turn race.
var asyncDeltas = map[string]bool{"prompt_suggestion": true, "git_change": true, "notification": true}

// bootNoise reports events caused by the provider probes that run in the
// background after every start. The providers scenarios look at them.
func bootNoise(it any) bool {
	return dig(it, "hint", "table") == "providers" || deltaKind(it) == "provider_rate_limits"
}

// cancelEcho reports the first of the two updates a canceled automation run
// may send. Whether the run's end or the cancel call comes first is a race;
// the update that says who canceled always comes.
func cancelEcho(delta any) bool {
	run := dig(delta, "automationRun", "run")
	return dig(run, "status") == "canceled" && dig(run, "error") == nil
}

func checkSeq(m map[string]any, last float64, ok bool) (float64, bool) {
	n, _ := m["seq"].(json.Number)
	f, _ := n.Float64()
	if f == 0 {
		return last, ok
	}
	return f, ok && f > last
}

func copyWithout(m map[string]any, keys ...string) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	for _, k := range keys {
		delete(out, k)
	}
	return out
}

// mergeText joins a text or reasoning delta to the previous one of the same
// kind: how the daemon batches provider chunks depends on timing.
func mergeText(list []any, d map[string]any) []any {
	field := map[any]string{"text_delta": "text", "reasoning_delta": "reasoning"}[d["kind"]]
	if field == "" || len(list) == 0 {
		return append(list, d)
	}
	prev, _ := list[len(list)-1].(map[string]any)
	if prev["kind"] != d["kind"] {
		return append(list, d)
	}
	join := func(slot string) {
		a, ok1 := prev[slot].(map[string]any)
		b, ok2 := d[slot].(map[string]any)
		if !ok1 || !ok2 {
			return
		}
		m := copyWithout(a)
		s1, _ := a["delta"].(string)
		s2, _ := b["delta"].(string)
		m["delta"] = s1 + s2
		if b["done"] != nil {
			m["done"] = b["done"]
		}
		prev[slot] = m
	}
	join(field)
	join("payload")
	return list
}

func deltaKind(it any) string {
	s, _ := dig(it, "delta", "kind").(string)
	return s
}

// HasRateLimits reports whether a provider's limits arrived on a stream.
func HasRateLimits(items []any, provider string) bool {
	for _, it := range items {
		if deltaKind(it) == "provider_rate_limits" && dig(it, "delta", "rateLimits", "providerId") == provider {
			return true
		}
	}
	return false
}

// ProviderEvents summarises the events that canonicalEvents leaves out: which
// providers announced themselves and reported their limits.
func ProviderEvents(items []any) any {
	hints, deltas := []any{}, []any{}
	for _, it := range items {
		if !bootNoise(it) {
			continue
		}
		if h, ok := dig(it, "hint").(map[string]any); ok {
			hints = append(hints, copyWithout(h, "seq", "timestamp"))
		} else if d, ok := dig(it, "delta").(map[string]any); ok {
			deltas = append(deltas, M{"kind": d["kind"], "provider": dig(d, "rateLimits", "providerId")})
		}
	}
	return M{"hints": Set(hints), "async": Set(deltas)}
}
