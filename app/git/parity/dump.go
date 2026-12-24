// Prints what the original git package reports for each repository, as JSON lines.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"glitched-nova/internal/daemon/runtime/git"
	"glitched-nova/internal/protocol"
)

func main() {
	ctx := context.Background()
	r := git.NewRunner()
	put := func(repo, what string, v any, err error) {
		if err != nil {
			v = map[string]string{"error": err.Error()}
		}
		b, _ := json.Marshal(v)
		fmt.Printf("%s\t%s\t%s\n", filepath.Base(repo), what, b)
	}
	data := os.Args[1]
	for _, repo := range os.Args[2:] {
		id, err := r.CheckoutIdentity(ctx, repo)
		put(repo, "identity", id, err)
		st, err := r.Status(ctx, repo)
		put(repo, "status", st, err)
		br, err := r.Branches(ctx, repo)
		put(repo, "branches", br, err)
		lg, err := r.Log(ctx, repo, 10)
		put(repo, "log", lg, err)
		df, err := r.DiffUncommitted(ctx, repo, "")
		put(repo, "diff", df, err)
		df, err = r.DiffWorkingTree(ctx, repo, "HEAD~1", "")
		put(repo, "diff-base", df, err)
		sm := git.NewSnapshotManager(r, data)
		snap, err := sm.Capture(ctx, git.CaptureParams{SnapshotID: filepath.Base(repo), ThreadID: "go", TurnIndex: 3, WorktreePath: repo})
		snap.Checkpoint.CreatedAt = protocol.Checkpoint{}.CreatedAt
		snap.Checkpoint.StorePath = ""
		put(repo, "snapshot", snap.Checkpoint, err)
		put(repo, "snapshot-extra", []any{snap.CleanFastPath, snap.SkippedUntracked}, err)
		if err == nil {
			store := filepath.Join(data, "snapshots", "go", filepath.Base(repo), "objects")
			td, err := sm.DiffTrees(ctx, repo, []string{store}, snap.Checkpoint.BaseSHA, snap.Checkpoint.TreeSHA, "")
			put(repo, "trees", td.Diff, err)
			put(repo, "manifest", td.Manifest, err)
			put(repo, "digest", td.Digest, err)
		}
		wts, err := git.NewWorktreeManager(r, data, "").List(ctx, repo)
		put(repo, "worktrees", wts, err)
	}
	for _, u := range []string{"https://a:b@github.com/o/r.git", "https://tok@h/x?q#f", "ssh://git:pw@h:22/x", "http://h", "git@h:o/r", "HTTPS://U%41:p%zz@h/", "https://git:x@h/%2f"} {
		put("urls", "redact", git.RedactURL(u), nil)
		put("urls", "secrets", append([]string{}, git.URLSecrets(u)...), nil)
		put("urls", "public", git.PublicArtifactURL(u), nil)
		s, ok := git.NormalizeGitHubShorthand(u)
		put("urls", "short", []any{s, ok, git.NormalizeCloneURL(u)}, nil)
	}
	put("env", "helper", git.GitHubCredentialHelper, nil)
}
