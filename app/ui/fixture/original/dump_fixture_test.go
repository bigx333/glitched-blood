//go:build !android && !ios

package main

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"glitched-nova/internal/protocol"
	"glitched-nova/internal/ui/state"
)

func TestDumpFixture(t *testing.T) {
	out := os.Getenv("DUMP_OUT")
	if out == "" {
		t.Skip()
	}
	st := state.NewAppState(galleryBackend{})
	seedGalleryState(st)
	b := galleryBackend{}
	get := func(v any) any {
		if err := b.Call(context.Background(), "", nil, v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	doc := map[string]any{
		"projects": st.Projects, "folders": st.Folders, "tags": st.Tags, "threads": st.Threads, "captains": st.Captains,
		"issueStates": st.IssueStates, "issueLabels": st.IssueLabels, "issues": st.Issues, "pulls": st.Pulls,
		"automations": st.Automations, "automationRuns": st.AutomationRuns, "driveVolumes": st.DriveVolumes,
		"memoryTopics": st.MemoryTopics, "skills": st.Skills, "mcpServers": st.MCPServers, "usage": st.Usage,
		"messages": st.ActiveMessages, "turnItems": st.ActiveTurnItems, "commandOutputs": st.CommandOutputs, "requests": st.ActiveRequests,
		"answers": map[string]any{
			"driveTree": get(&protocol.DriveTreeResult{}), "driveVersions": get(&protocol.DriveVersionsResult{}), "fileContent": get(&protocol.FileContent{}),
			"issueComments": get(&protocol.IssueCommentsResult{}), "pullRequest": get(&protocol.PullRequest{}), "prChecks": get(&protocol.PRChecksResult{}),
			"prComments": get(&protocol.PRCommentsResult{}), "automationRuns": get(&protocol.AutomationRunsResult{}), "gitDiff": get(&protocol.GitDiffResult{}),
			"gitTurns": get(&protocol.GitTurnsResult{}), "fsList": get(&protocol.FSListResult{}), "providers": get(&protocol.ProviderListResult{}),
			"toolOutput": get(&protocol.ThreadReadToolOutputResult{}),
		},
	}
	data, err := json.MarshalIndent(doc, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}
