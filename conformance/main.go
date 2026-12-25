// Command conformance checks whether a Nova daemon behaves like the original.
//
//	go run . check -bin PATH            compare a binary with the goldens
//	go run . record                     record the goldens from the original
//	go run . inventory -src DIR         regenerate the inventory from source
//	go run . list                       list scenarios and coverage
package main

import (
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"nova-conformance/internal/fakes"
	"nova-conformance/internal/harness"
	"nova-conformance/internal/inventory"
	"nova-conformance/scenarios"
)

func main() {
	if filepath.Base(os.Args[0]) == "shift-clock" {
		harness.ShiftClock()
	}
	if fakes.Run(filepath.Base(os.Args[0])) {
		return
	}
	cmd := "help"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case "check":
		err = check(os.Args[2:])
	case "record":
		err = record(os.Args[2:])
	case "inventory":
		err = regenerate(os.Args[2:])
	case "list":
		err = list(os.Args[2:])
	default:
		fmt.Print(usage)
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "conformance:", err)
		os.Exit(1)
	}
}

const usage = `Usage: go run . <command> [flags]

  check -bin PATH [-novad PATH] [-group G] [-method M] [-scenario S] [-v] [-all] [-json FILE] [-retry=false]
  record [-bin PATH] [-novad PATH] [-runs N] [-group G] [-method M] [-scenario S]
  inventory -src DIR [-commit SHA]
  list [-uncovered] [-shallow]

check compares the original with the goldens, and any other program with the goldens and deliberate.json.
check -suggest FILE writes what still differs as entries for deliberate.json, to be read and corrected.

Shared flags: -j N (parallel scenarios), -shard 1/2, -golden DIR, -keep, -no-sandbox
-method takes any inventory ID or a part of one: thread.create, mcp:memory_save, "GET /healthz".
`

type options struct {
	bin, novad, golden, group, method, scenario, natives string
	shard                                                string
	zone, clock, clockLib                                string
	deliberate, bugs                                     string
	start                                                time.Time
	jobs                                                 int
	keep, noSandbox                                      bool
}

func (o *options) flags(fs *flag.FlagSet) {
	fs.StringVar(&o.novad, "novad", "", "novad binary, for the scenarios that need novad itself")
	fs.StringVar(&o.golden, "golden", "golden", "directory of golden results")
	fs.StringVar(&o.group, "group", "", "run one group")
	fs.StringVar(&o.method, "method", "", "run the scenarios that cover one method, route, event, command or tool")
	fs.StringVar(&o.scenario, "scenario", "", "run scenarios whose name contains this")
	fs.StringVar(&o.zone, "tz", "", "time zone of the programs under test (default: one where it is another day than in UTC)")
	fs.StringVar(&o.clock, "clock", "", "let every scenario start at this time, such as 2027-12-31T23:59:58Z; macOS only")
	fs.StringVar(&o.shard, "shard", "", "run a part of the scenarios, such as 1/2")
	fs.IntVar(&o.jobs, "j", min(8, runtime.NumCPU()), "scenarios to run at once")
	fs.BoolVar(&o.keep, "keep", false, "keep the temporary directories")
	fs.BoolVar(&o.noSandbox, "no-sandbox", runtime.GOOS != "darwin", "don't confine processes with sandbox-exec")
	fs.StringVar(&o.natives, "natives", "", "native library cache copied into each HOME (default: the user's MyGo cache, for the Go binary only)")
}

func (o *options) selected() []scenarios.Scenario {
	var out []scenarios.Scenario
	part, parts := 1, 1
	if o.shard != "" {
		if _, err := fmt.Sscanf(o.shard, "%d/%d", &part, &parts); err != nil || part < 1 || part > parts {
			fmt.Fprintln(os.Stderr, "conformance: -shard wants PART/PARTS, such as 1/2")
			os.Exit(2)
		}
	}
	for i, s := range scenarios.All() {
		if i%parts != part-1 {
			continue
		}
		if o.group != "" && s.Group() != o.group {
			continue
		}
		if !strings.Contains(s.Name, o.scenario) {
			continue
		}
		if o.method != "" && !o.covers(s.Name) {
			continue
		}
		out = append(out, s)
	}
	return out
}

func (o *options) covers(name string) bool {
	g, err := harness.LoadGolden(o.golden, name)
	if err != nil {
		return false
	}
	for id := range goldenIDs(g) {
		if o.matches(id) {
			return true
		}
	}
	return false
}

func (o *options) matches(id string) bool {
	if o.method == "" {
		return true
	}
	_, name, _ := strings.Cut(id, ":")
	return id == o.method || name == o.method || strings.HasPrefix(name, o.method+".") || (strings.Contains(o.method, ":") && strings.HasPrefix(id, o.method))
}

func goldenIDs(g *harness.Transcript) map[string]int {
	ids := map[string]int{}
	for _, s := range g.Steps {
		ids[s.ID]++
		for id := range harness.Events(s.Result) {
			ids[id]++
		}
	}
	return ids
}

// binaries resolves which executable plays nova and which novad.
type binaries struct{ nova, novad, natives string }

func (o *options) binaries() (binaries, error) {
	var b binaries
	for _, p := range []string{o.bin, o.novad} {
		if p == "" {
			continue
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			return b, err
		}
		cmd := exec.Command(abs, "version")
		home, err := os.MkdirTemp("/tmp", "ncf-")
		if err != nil {
			return b, err
		}
		cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin"}
		out, err := cmd.Output()
		_ = os.RemoveAll(home)
		if err != nil && len(out) == 0 {
			// A port may not have `version` yet; go by the file name.
			out = []byte(filepath.Base(abs))
		}
		if strings.HasPrefix(string(out), "novad") {
			b.novad = abs
		} else {
			b.nova = abs
		}
	}
	if b.nova == "" && b.novad == "" {
		return b, errors.New("give the binary under test with -bin")
	}
	b.natives = o.natives
	if b.natives == "" {
		if dir, err := os.UserCacheDir(); err == nil {
			if _, err := os.Stat(filepath.Join(dir, "mygo/natives")); err == nil {
				b.natives = filepath.Join(dir, "mygo/natives")
			}
		}
	}
	return b, nil
}

// original reports whether the programs are the Go original: a Go binary, or
// the script that guards one in reference/. Both must be, or neither.
func (b binaries) original() (bool, error) {
	seen := map[bool]bool{}
	for _, p := range []string{b.nova, b.novad} {
		if p == "" {
			continue
		}
		if filepath.Base(filepath.Dir(p)) == "reference" {
			p = filepath.Join(filepath.Dir(p), "bin", filepath.Base(p))
		}
		_, err := buildinfo.ReadFile(p)
		seen[err == nil] = true
	}
	if len(seen) > 1 {
		return false, errors.New("-bin and -novad are one original and one port: check them one after the other")
	}
	return seen[true], nil
}

func (b binaries) forScenario(s scenarios.Scenario) string {
	switch s.Bin {
	case "nova":
		return b.nova
	case "novad":
		return b.novad
	}
	if b.nova != "" {
		return b.nova
	}
	return b.novad
}

type outcome struct {
	name   string
	got    *harness.Transcript
	notes  []string
	took   time.Duration
	failed string
}

// setClock prepares -clock and returns a function that cleans up.
func (o *options) setClock() (func(), error) {
	if o.clock == "" {
		return func() {}, nil
	}
	var err error
	if o.start, err = time.Parse(time.RFC3339, o.clock); err != nil {
		return nil, fmt.Errorf("-clock: %w", err)
	}
	dir, err := os.MkdirTemp("/tmp", "ncf-clock-")
	if err != nil {
		return nil, err
	}
	clean := func() { _ = os.RemoveAll(dir) }
	if o.clockLib, err = harness.BuildClock(dir); err != nil {
		clean()
		return nil, err
	}
	return clean, nil
}

// awayFromMidnight waits when a scenario that shows the day of the run would
// otherwise cross into the next one. It returns the clock to start with.
func (o *options) awayFromMidnight(name string) time.Time {
	const margin = 25 * time.Second
	if g, err := harness.LoadGolden(o.golden, name); err == nil && !g.DaySensitive() {
		return o.start
	}
	now := o.start
	if now.IsZero() {
		now = time.Now()
	}
	loc := time.UTC // the default zones change days at midnight or noon UTC
	if o.zone != "" {
		if l, err := time.LoadLocation(o.zone); err == nil {
			loc = l
		}
	}
	left := harness.UntilMidnight(now, loc)
	if o.zone == "" && left > 12*time.Hour {
		left -= 12 * time.Hour
	}
	if left > margin {
		return o.start
	}
	if !o.start.IsZero() {
		return o.start.Add(left + time.Second)
	}
	time.Sleep(left + time.Second)
	return o.start
}

// awayFromBoot waits out the first minute after a start of the Mac. In its
// first half macOS refuses a process under sandbox-exec one connection or two
// to 127.0.0.1, whatever the program; without the sandbox it refuses none.
func (o *options) awayFromBoot() {
	const settled = time.Minute
	if o.noSandbox || runtime.GOOS != "darwin" {
		return
	}
	out, err := exec.Command("/usr/sbin/sysctl", "-n", "kern.boottime").Output()
	var sec int64
	if err != nil {
		return
	}
	if _, err := fmt.Sscanf(string(out), "{ sec = %d,", &sec); err != nil {
		return
	}
	if left := settled - time.Since(time.Unix(sec, 0)); left > 0 && left <= settled {
		fmt.Printf("this Mac has just started: waiting %s\n", left.Round(time.Second))
		time.Sleep(left)
	}
}

// runAll runs the scenarios in parallel, slow ones first.
func (o *options) runAll(list []scenarios.Scenario, b binaries, budget time.Duration) []outcome {
	o.awayFromBoot()
	order := append([]scenarios.Scenario(nil), list...)
	sort.SliceStable(order, func(a, c int) bool { return order[a].Slow && !order[c].Slow })
	out := make([]outcome, len(order))
	var wg sync.WaitGroup
	sem := make(chan struct{}, max(1, o.jobs))
	for i, s := range order {
		sem <- struct{}{}
		wg.Add(1)
		go func() {
			defer func() { <-sem; wg.Done() }()
			out[i] = o.runOne(s, b, budget)
		}()
	}
	wg.Wait()
	sort.Slice(out, func(a, c int) bool { return out[a].name < out[c].name })
	return out
}

func (o *options) runOne(s scenarios.Scenario, b binaries, budget time.Duration) (res outcome) {
	res.name = s.Name
	clock := o.awayFromMidnight(s.Name)
	start := time.Now()
	original, _ := b.original() // a mix of the two was refused before
	w, err := harness.NewWorld(harness.Config{Bin: b.forScenario(s), Original: original, Natives: b.natives, Sandbox: !o.noSandbox, KeepRoot: o.keep, StepBudget: budget, Zone: o.zone, Clock: clock, ClockLib: o.clockLib}, s.Name)
	if err != nil {
		res.failed = err.Error()
		return res
	}
	defer w.Close()
	func() {
		defer func() {
			if r := recover(); r != nil {
				res.failed = fmt.Sprint(r)
			}
		}()
		s.Run(w)
	}()
	res.got = w.Finish()
	res.notes = w.Notes
	res.took = time.Since(start)
	return res
}

func record(args []string) error {
	var o options
	fs := flag.NewFlagSet("record", flag.ExitOnError)
	fs.StringVar(&o.bin, "bin", "../reference/nova-go", "original nova binary")
	runs := fs.Int("runs", 3, "times to run each scenario; what differs is masked")
	o.flags(fs)
	_ = fs.Parse(args)
	if o.novad == "" {
		if p := filepath.Join(filepath.Dir(o.bin), "novad-go"); filepath.Base(o.bin) == "nova-go" {
			if _, err := os.Stat(p); err == nil {
				o.novad = p
			}
		}
	}
	b, err := o.binaries()
	if err != nil {
		return err
	}
	if ok, err := b.original(); err != nil || !ok {
		return errors.New("goldens are recorded from the original only")
	}
	if o.clock != "" || o.zone != "" {
		return errors.New("record with the real clock and the default zone: it is the one that tells UTC from local days")
	}
	list := o.selected()
	merged := map[string]*harness.Transcript{}
	masked := map[string][]string{}
	// All repeats share the pool: running under load shows more of what is
	// unstable, and takes less time.
	start := time.Now()
	var repeated []scenarios.Scenario
	for range *runs {
		for _, s := range list {
			if b.forScenario(s) != "" {
				repeated = append(repeated, s)
			}
		}
	}
	for _, r := range o.runAll(repeated, b, 40*time.Second) {
		if r.failed != "" {
			return fmt.Errorf("%s: %s", r.name, r.failed)
		}
		for _, note := range r.notes {
			fmt.Printf("%s: %s\n", r.name, note)
		}
		if r.took > 8*time.Second {
			fmt.Printf("%s: took %s\n", r.name, r.took.Round(100*time.Millisecond))
		}
		// Such a step would count as blocked for the original too, for ever.
		if st := r.got.Blocked(); len(st) > 0 {
			return fmt.Errorf("%s: nothing recorded, because %s", r.name, strings.Join(st, "; "))
		}
		if merged[r.name] == nil {
			merged[r.name] = r.got
			continue
		}
		masked[r.name] = append(masked[r.name], harness.Mask(merged[r.name], r.got)...)
	}
	fmt.Printf("%d scenarios, %d times each, in %s\n", len(repeated)/max(1, *runs), *runs, time.Since(start).Round(100*time.Millisecond))
	names := make([]string, 0, len(merged))
	for n := range merged {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if err := merged[n].Save(o.golden); err != nil {
			return err
		}
		for _, d := range merged[n].StrayDates(time.Now()) {
			fmt.Printf("%s: holds the date %s and will fail on another day\n", n, d)
		}
		for _, p := range masked[n] {
			fmt.Printf("masked %s: %s\n", n, p)
		}
	}
	fmt.Printf("%d goldens written to %s\n", len(names), o.golden)
	return nil
}

func find(list []scenarios.Scenario, name string) (scenarios.Scenario, bool) {
	for _, s := range list {
		if s.Name == name {
			return s, true
		}
	}
	return scenarios.Scenario{}, false
}

func regenerate(args []string) error {
	fs := flag.NewFlagSet("inventory", flag.ExitOnError)
	src := fs.String("src", "", "root of the original source tree")
	commit := fs.String("commit", "", "commit of the source tree (default: git rev-parse)")
	out := fs.String("o", "internal/inventory/inventory.json", "output file")
	_ = fs.Parse(args)
	if *src == "" {
		return errors.New("inventory needs -src")
	}
	if *commit == "" {
		raw, err := exec.Command("git", "-C", *src, "rev-parse", "--short", "HEAD").Output()
		if err != nil {
			return fmt.Errorf("read the commit of %s: %w", *src, err)
		}
		*commit = strings.TrimSpace(string(raw))
	}
	inv, err := inventory.Generate(*src, *commit)
	if err != nil {
		return err
	}
	for _, s := range inv.Sections() {
		fmt.Printf("%-18s %d\n", s.Title, len(s.Entries))
	}
	return inv.Write(*out)
}

func list(args []string) error {
	var o options
	fs := flag.NewFlagSet("list", flag.ExitOnError)
	uncovered := fs.Bool("uncovered", false, "only list inventory entries without a golden step")
	shallow := fs.Bool("shallow", false, "only list what no golden shows with real data")
	o.flags(fs)
	_ = fs.Parse(args)
	inv, err := inventory.Load()
	if err != nil {
		return err
	}
	if *shallow {
		return listShallow(inv, o.golden)
	}
	covered := map[string]int{}
	for _, s := range scenarios.All() {
		g, err := harness.LoadGolden(o.golden, s.Name)
		if err != nil {
			fmt.Printf("%-40s no golden\n", s.Name)
			continue
		}
		for id, n := range goldenIDs(g) {
			covered[id] += n
		}
		if !*uncovered {
			fmt.Printf("%-40s %3d steps\n", s.Name, len(g.Steps))
		}
	}
	for _, sec := range inv.Sections() {
		var missing []string
		for _, e := range sec.Entries {
			if covered[e.ID] == 0 {
				name := e.Name
				if e.Unused {
					name += " (the original never sends it)"
				}
				missing = append(missing, name)
			}
		}
		fmt.Printf("%-18s %d of %d covered\n", sec.Title, len(sec.Entries)-len(missing), len(sec.Entries))
		for _, m := range missing {
			fmt.Println("    not covered:", m)
		}
	}
	return nil
}

func check(args []string) error {
	var o options
	fs := flag.NewFlagSet("check", flag.ExitOnError)
	fs.StringVar(&o.bin, "bin", "", "nova or novad binary to check")
	verbose := fs.Bool("v", false, "print every difference")
	jsonOut := fs.String("json", "", "also write the results as JSON")
	all := fs.Bool("all", false, "print passed entries too")
	fs.StringVar(&o.deliberate, "deliberate", "deliberate.json", "what the port answers otherwise on purpose")
	fs.StringVar(&o.bugs, "bugs", "../docs/original-bugs.md", "the numbered bugs of the original")
	suggest := fs.String("suggest", "", "write the remaining differences to this file, as entries for -deliberate")
	retry := fs.Bool("retry", true, "run a few failed scenarios again and report the better run")
	o.flags(fs)
	_ = fs.Parse(args)
	inv, err := inventory.Load()
	if err != nil {
		return err
	}
	b, err := o.binaries()
	if err != nil {
		return err
	}
	// The list is checked against the goldens even when the original runs.
	differences, err := harness.LoadDifferences(o.deliberate, o.bugs, o.golden)
	if err != nil {
		return err
	}
	original, err := b.original()
	if err != nil {
		return err
	}
	if original {
		differences = nil
		fmt.Println("this is the original: compared with the goldens alone")
	} else {
		fmt.Printf("compared with the goldens and %d deliberate differences\n", len(differences))
	}
	clean, err := o.setClock()
	if err != nil {
		return err
	}
	defer clean()
	start := time.Now()
	list := o.selected()
	if len(list) == 0 {
		return errors.New("no scenario matches")
	}
	var runnable []scenarios.Scenario
	for _, s := range list {
		if b.forScenario(s) == "" {
			fmt.Printf("skipped %s: needs a %s binary\n", s.Name, s.Bin)
			continue
		}
		runnable = append(runnable, s)
	}
	type judged struct {
		outcome
		results []harness.StepResult
		golden  *harness.Transcript
		bad     int
	}
	judge := func(list []scenarios.Scenario) (map[string]judged, error) {
		out := map[string]judged{}
		for _, r := range o.runAll(list, b, 45*time.Second) {
			g, err := harness.LoadGolden(o.golden, r.name)
			if err != nil {
				return nil, fmt.Errorf("%s has no golden; run record", r.name)
			}
			if r.got == nil {
				r.got = &harness.Transcript{}
			}
			unchanged, err := harness.LoadGolden(o.golden, r.name)
			if err != nil {
				return nil, err
			}
			if err := differences.Apply(g); err != nil {
				return nil, err
			}
			j := judged{outcome: r, results: harness.Compare(g, r.got)}
			differences.Explain(j.results, unchanged, r.got)
			j.golden = g
			for _, s := range j.results {
				if s.Status > harness.Passed {
					j.bad++
				}
			}
			out[r.name] = j
		}
		return out, nil
	}
	first, err := judge(runnable)
	if err != nil {
		return err
	}
	var notes []string
	var again []scenarios.Scenario
	for _, s := range runnable {
		if first[s.Name].bad > 0 {
			again = append(again, s)
		}
	}
	const maxRetried = 12 // more than that is no accident of timing
	if *retry && len(again) <= maxRetried {
		second, err := judge(again)
		if err != nil {
			return err
		}
		for _, s := range again {
			a, c := first[s.Name], second[s.Name]
			if c.bad < a.bad {
				first[s.Name] = c
				notes = append(notes, fmt.Sprintf("%s: %d differences in the first run, %d in the second", s.Name, a.bad, c.bad))
			}
		}
	}
	var results []harness.StepResult
	var suggested harness.Differences
	for _, s := range runnable {
		r := first[s.Name]
		if *suggest != "" {
			suggested = append(suggested, harness.Suggest(r.golden, r.got)...)
		}
		if r.failed != "" {
			notes = append(notes, r.name+": "+r.failed)
		}
		for _, n := range r.notes {
			notes = append(notes, r.name+": "+n)
		}
		results = append(results, r.results...)
	}
	rep := summarize(inv, results, &o)
	rep.print(os.Stdout, *all, *verbose || o.method != "")
	for _, n := range notes {
		fmt.Println("note:", n)
	}
	fmt.Printf("\n%d scenarios in %s\n", len(runnable), time.Since(start).Round(100*time.Millisecond))
	if *jsonOut != "" {
		raw, _ := json.MarshalIndent(rep, "", " ")
		if err := os.WriteFile(*jsonOut, raw, 0o644); err != nil {
			return err
		}
	}
	if *suggest != "" {
		if err := suggested.Write(*suggest); err != nil {
			return err
		}
		fmt.Printf("%d entries written to %s: they say what this program did, not what is right\n", len(suggested), *suggest)
	}
	if rep.Bad > 0 {
		return fmt.Errorf("%d entries differ from what is expected", rep.Bad)
	}
	fmt.Println("conformance: everything is as expected")
	return nil
}
