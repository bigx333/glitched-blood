package fakes

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// gh keeps pull requests in <root>/gh.json. Without that file it answers as a
// logged-out CLI does.
func gh() {
	args := os.Args[1:]
	logStart("gh")
	raw, err := os.ReadFile(filepath.Join(root(), "gh.json"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "To get started with GitHub CLI, please run:  gh auth login")
		os.Exit(4)
	}
	var state obj
	_ = json.Unmarshal(raw, &state)
	save := func() {
		out, _ := json.MarshalIndent(state, "", " ")
		_ = os.WriteFile(filepath.Join(root(), "gh.json"), out, 0o644)
	}
	print := func(v any) {
		out, _ := json.Marshal(v)
		fmt.Println(string(out))
	}
	fail := func(msg string) {
		fmt.Fprintln(os.Stderr, msg)
		os.Exit(1)
	}
	pulls, _ := state["pulls"].([]any)
	find := func(n string) obj {
		for _, p := range pulls {
			if m, ok := p.(obj); ok && fmt.Sprint(m["number"]) == n {
				return m
			}
		}
		fail("GraphQL: Could not resolve to a PullRequest with the number of " + n + ". (repository.pullRequest)")
		return nil
	}
	arg := func(i int) string {
		if i < len(args) {
			return args[i]
		}
		return ""
	}
	only := func(p obj, fields string) obj {
		out := obj{}
		for _, f := range strings.Split(fields, ",") {
			if v, ok := p[f]; ok {
				out[f] = v
			}
		}
		return out
	}
	switch arg(0) + " " + arg(1) {
	case "auth status":
		fmt.Println("github.com\n  ✓ Logged in to github.com account octotester")
	case "auth token":
		fmt.Println("gho_fake")
	case "pr list":
		out := list{}
		want := after(args, "--state")
		for _, p := range pulls {
			m := p.(obj)
			st := strings.ToLower(str(m["state"]))
			if want != "all" && want != "" && st != want {
				continue
			}
			if has(args, "--draft") && m["isDraft"] != true {
				continue
			}
			if a := after(args, "--author"); a != "" && str(dig(m, "author", "login")) != a {
				continue
			}
			out = append(out, only(m, after(args, "--json")))
		}
		print(out)
	case "pr view":
		print(only(find(arg(2)), after(args, "--json")))
	case "pr diff":
		find(arg(2))
		fmt.Print(str(state["diff"]))
	case "pr checks":
		print(find(arg(2))["checkList"])
	case "pr create":
		n := len(pulls) + 1
		head := after(args, "--head")
		if head == "" {
			b, _ := os.ReadFile(".git/HEAD")
			head = strings.TrimSpace(strings.TrimPrefix(string(b), "ref: refs/heads/"))
		}
		base := after(args, "--base")
		if base == "" {
			base = "main"
		}
		repo := str(state["repo"])
		url := fmt.Sprintf("https://github.com/%s/pull/%d", repo, n)
		pulls = append(pulls, obj{"number": n, "title": after(args, "--title"), "body": after(args, "--body"), "state": "OPEN", "isDraft": has(args, "--draft"),
			"url": url, "author": obj{"login": "octotester"}, "headRefName": head, "baseRefName": base, "headRefOid": "1111111111111111111111111111111111111111",
			"mergeable": "MERGEABLE", "reviewDecision": "", "labels": list{}, "reviewRequests": list{}, "additions": 1, "deletions": 0, "changedFiles": 1,
			"statusCheckRollup": list{}, "reviews": list{}, "comments": list{}, "checkList": list{}, "createdAt": "2020-02-01T00:00:00Z", "updatedAt": "2020-02-01T00:00:00Z"})
		state["pulls"] = pulls
		save()
		fmt.Println(url)
	case "pr comment":
		p := find(arg(2))
		cs, _ := p["comments"].([]any)
		p["comments"] = append(cs, obj{"id": fmt.Sprintf("IC_%d", len(cs)+1), "author": obj{"login": "octotester"}, "body": after(args, "--body"), "createdAt": "2020-02-02T00:00:00Z"})
		save()
		fmt.Println(str(p["url"]) + "#issuecomment-1")
	case "pr review":
		p := find(arg(2))
		if has(args, "--approve") {
			p["reviewDecision"] = "APPROVED"
		} else if has(args, "--request-changes") {
			p["reviewDecision"] = "CHANGES_REQUESTED"
		}
		save()
	case "pr merge":
		p := find(arg(2))
		if p["mergeable"] != "MERGEABLE" {
			fail("X Pull request is not mergeable: the merge commit cannot be cleanly created.")
		}
		p["state"] = "MERGED"
		save()
	case "pr close", "pr reopen":
		find(arg(2))["state"] = map[string]string{"close": "CLOSED", "reopen": "OPEN"}[arg(1)]
		save()
	case "pr ready":
		find(arg(2))["isDraft"] = has(args, "--undo")
		save()
	case "pr edit":
		find(arg(2))["body"] = after(args, "--body")
		save()
	case "repo list":
		print(state["repos"])
	case "repo view":
		repos, _ := state["repos"].([]any)
		for _, r := range repos {
			if str(dig(r, "nameWithOwner")) == arg(2) {
				print(r)
				return
			}
		}
		fail("GraphQL: Could not resolve to a Repository with the name '" + arg(2) + "'. (repository)")
	case "search repos":
		print(state["search"])
	default:
		if arg(0) != "api" {
			fail("fake gh: unsupported command " + strings.Join(args, " "))
		}
		switch {
		case has(args, "graphql"):
			if v, ok := state["graphql"]; ok {
				followHead(v, state)
				print(v)
				return
			}
			fail("gh: Could not resolve to a PullRequest")
		case has(args, "user"):
			if has(args, "--jq") {
				fmt.Println("octotester")
				return
			}
			print(obj{"login": "octotester", "id": 1, "name": "Octo Tester", "email": "octo@example.com"})
		case strings.Contains(strings.Join(args, " "), "/pulls/") && strings.Contains(strings.Join(args, " "), "/comments"):
			// Comments on files. The diff ends at line 100.
			var n string
			for _, a := range args {
				if strings.HasPrefix(a, "repos/") {
					n = strings.Split(strings.SplitN(a, "/pulls/", 2)[1], "/")[0]
				}
			}
			p := find(n)
			cs, _ := p["fileComments"].([]any)
			if !has(args, "POST") {
				if cs == nil {
					cs = []any{}
				}
				print(cs)
				return
			}
			body, _ := io.ReadAll(os.Stdin)
			logLine("gh", obj{"in": string(body)})
			var in obj
			_ = json.Unmarshal(body, &in)
			if line, ok := in["line"].(float64); ok && line > 100 {
				fail("gh: Validation Failed (HTTP 422)")
			}
			c := obj{"id": 9000 + len(cs) + 1, "user": obj{"login": "octotester"}, "body": in["body"], "path": in["path"], "line": in["line"], "side": in["side"],
				"created_at": "2020-02-03T00:00:00Z", "updated_at": "2020-02-03T00:00:00Z"}
			p["fileComments"] = append(cs, c)
			save()
			print(c)
		case strings.HasPrefix(arg(1), "user/repos"):
			print(state["apiRepos"])
		case has(args, "--input"):
			body, _ := io.ReadAll(os.Stdin)
			logLine("gh", obj{"in": string(body)})
			print(obj{"id": 1})
		default:
			fail("gh: Not Found (HTTP 404)")
		}
	}
}

// followHead fills in the pushed commit where the state says "$pushed". The
// checks in "failing" belong to the commit "failingHead" only.
func followHead(v any, state obj) {
	pr, _ := dig(v, "data", "repository", "pullRequest").(obj)
	if pr["headRefOid"] != "$pushed" {
		return
	}
	out, err := exec.Command(filepath.Join(root(), "bin/git"), "--git-dir", filepath.Join(root(), "remotes", str(state["repo"])+".git"), "rev-parse", str(pr["headRefName"])).Output()
	if err != nil {
		return
	}
	head := strings.TrimSpace(string(out))
	pr["headRefOid"] = head
	if head == state["failingHead"] {
		pr["commits"] = obj{"nodes": list{obj{"commit": obj{"statusCheckRollup": obj{"contexts": obj{"pageInfo": obj{"hasNextPage": false}, "nodes": state["failing"]}}}}}}
	}
}

func tailscale() {
	raw, err := os.ReadFile(filepath.Join(root(), "tailscale.json"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "failed to connect to local tailscaled; is Tailscale running?")
		os.Exit(1)
	}
	fmt.Print(string(raw))
}
