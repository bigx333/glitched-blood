// Runs a script of calls against the original store. usage: drive DATA_DIR SCRIPT
// main.blood does the same against the port, and says what a script and the output look like.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"

	"glitched-nova/internal/daemon/store"
	"glitched-nova/internal/protocol"
)

type step struct {
	Op string          `json:"op"`
	As string          `json:"as"`
	P  json.RawMessage `json:"p"`
}

type args struct {
	ID      string                      `json:"id"`
	Other   string                      `json:"other"`
	Text    string                      `json:"text"`
	Text2   string                      `json:"text2"`
	Flag    bool                        `json:"flag"`
	N       int                         `json:"n"`
	IDs     []string                    `json:"ids"`
	At      *time.Time                  `json:"at"`
	Thread  protocol.Thread             `json:"thread"`
	State   store.SubagentState         `json:"state"`
	Usage   *protocol.TokenUsage        `json:"usage"`
	Context *protocol.ContextUsage      `json:"context"`
	Stat    *protocol.DiffStat          `json:"stat"`
	Todos   []protocol.TodoItem         `json:"todos"`
	Pull    *protocol.PullRequest       `json:"pull"`
	Diff    protocol.TurnDiff           `json:"diff"`
	Inputs  []protocol.ReplyActionInput `json:"inputs"`
}

func with[P any](raw json.RawMessage, f func(P) (any, error)) (any, error) {
	var p P
	if err := json.Unmarshal(raw, &p); err != nil {
		panic(err)
	}
	return f(p)
}

func call(ctx context.Context, s *store.Store, op string, raw json.RawMessage) (any, error) {
	var a args
	_ = json.Unmarshal(raw, &a)
	at := time.Time{}
	if a.At != nil {
		at = *a.At
	}
	done := func(err error) (any, error) { return true, err }
	switch op {
	case "sql":
		return done(func() error { _, err := s.WriteTx(ctx, []sqlite.Statement{{SQL: a.Text}}); return err }())
	case "create_thread":
		return with(raw, func(p protocol.ThreadCreateParams) (any, error) { return s.CreateThread(ctx, p) })
	case "get_thread":
		return s.GetThread(ctx, a.ID)
	case "list_threads":
		return with(raw, func(p protocol.ThreadListParams) (any, error) { return s.ListThreads(ctx, p) })
	case "list_thread_children":
		return s.ListThreadChildren(ctx, a.ID)
	case "list_idle_compact_candidates":
		return s.ListIdleCompactCandidates(ctx)
	case "update_thread":
		return with(raw, func(p protocol.ThreadUpdateParams) (any, error) { return s.UpdateThread(ctx, p) })
	case "update_thread_runtime_state":
		return done(s.UpdateThreadRuntimeState(ctx, a.ID, protocol.ThreadStatus(a.Text), a.Other, a.Flag))
	case "update_thread_runtime_state_if_run":
		return done(s.UpdateThreadRuntimeStateIfRun(ctx, a.ID, a.Other, protocol.ThreadStatus(a.Text), a.Text2, a.Flag))
	case "update_thread_worktree":
		return done(s.UpdateThreadWorktree(ctx, a.ID, a.Text, a.Text2, a.Other))
	case "update_thread_diff_stat":
		return done(s.UpdateThreadDiffStat(ctx, a.ID, a.Stat))
	case "update_thread_context_usage":
		return done(s.UpdateThreadContextUsage(ctx, a.ID, a.Context))
	case "update_thread_cache_expires":
		return done(s.UpdateThreadCacheExpires(ctx, a.ID, a.At))
	case "update_thread_last_turn_ended_at":
		return done(s.UpdateThreadLastTurnEndedAt(ctx, a.ID, at))
	case "update_thread_todos":
		return done(s.UpdateThreadTodos(ctx, a.ID, a.Todos))
	case "set_thread_archived":
		return s.SetThreadArchived(ctx, a.ID, a.Flag)
	case "set_thread_pinned":
		return s.SetThreadPinned(ctx, a.ID, a.Flag)
	case "set_thread_settled":
		return s.SetThreadSettled(ctx, a.ID, a.Flag)
	case "mark_thread_read":
		return s.MarkThreadRead(ctx, a.ID, a.Flag)
	case "delete_thread":
		return done(s.DeleteThread(ctx, a.ID))
	case "bulk_archive_threads":
		return s.BulkArchiveThreads(ctx, a.IDs, a.Flag)
	case "bulk_delete_threads":
		return s.BulkDeleteThreads(ctx, a.IDs)
	case "bulk_mark_threads_read":
		return s.BulkMarkThreadsRead(ctx, a.IDs, a.Flag)
	case "bulk_assign_folder":
		return done(s.BulkAssignFolder(ctx, a.ID, a.IDs))
	case "fork_thread":
		return with(raw, func(p protocol.ThreadForkParams) (any, error) { return s.ForkThread(ctx, p) })
	case "list_captains":
		return s.ListCaptains(ctx)
	case "create_captain":
		return with(raw, func(p protocol.CaptainCreateParams) (any, error) { return s.CreateCaptain(ctx, p) })
	case "update_captain":
		return with(raw, func(p protocol.CaptainUpdateParams) (any, error) { return s.UpdateCaptain(ctx, p) })
	case "promote_thread_to_captain":
		return with(raw, func(p protocol.CaptainPromoteThreadParams) (any, error) { return s.PromoteThreadToCaptain(ctx, p) })
	case "demote_captain":
		return s.DemoteCaptain(ctx, a.ID)
	case "list_captain_crew":
		return s.ListCaptainCrew(ctx, a.ID)
	case "add_captain_crew":
		return done(s.AddCaptainCrew(ctx, a.ID, a.Other))
	case "remove_captain_crew":
		return done(s.RemoveCaptainCrew(ctx, a.ID, a.Other))
	case "move_captain_crew":
		return with(raw, func(p protocol.CaptainCrewMoveParams) (any, error) { return done(s.MoveCaptainCrew(ctx, p)) })
	case "list_folders":
		return s.ListFolders(ctx)
	case "create_folder":
		return with(raw, func(p protocol.FolderCreateParams) (any, error) { return s.CreateFolder(ctx, p) })
	case "update_folder":
		return with(raw, func(p protocol.FolderUpdateParams) (any, error) { return s.UpdateFolder(ctx, p) })
	case "delete_folder":
		return done(s.DeleteFolder(ctx, a.ID))
	case "reorder_folders":
		return done(s.ReorderFolders(ctx, a.IDs))
	case "assign_thread_to_folder":
		return with(raw, func(p protocol.FolderThreadParams) (any, error) { return done(s.AssignThreadToFolder(ctx, p)) })
	case "unassign_thread_from_folder":
		return done(s.UnassignThreadFromFolder(ctx, a.ID, a.Other))
	case "list_tags":
		return s.ListTags(ctx)
	case "create_tag":
		return with(raw, func(p protocol.TagCreateParams) (any, error) { return s.CreateTag(ctx, p) })
	case "update_tag":
		return with(raw, func(p protocol.TagUpdateParams) (any, error) { return s.UpdateTag(ctx, p) })
	case "delete_tag":
		return done(s.DeleteTag(ctx, a.ID))
	case "assign_tag_to_thread":
		return done(s.AssignTagToThread(ctx, a.ID, a.Other))
	case "unassign_tag_from_thread":
		return done(s.UnassignTagFromThread(ctx, a.ID, a.Other))
	case "create_run":
		return with(raw, func(p protocol.Run) (any, error) { return s.CreateRun(ctx, p) })
	case "get_run":
		return s.GetRun(ctx, a.ID)
	case "list_runs":
		return s.ListRuns(ctx, a.ID)
	case "update_run_status":
		return done(s.UpdateRunStatus(ctx, a.ID, protocol.RunStatus(a.Text), a.Other, a.Text2, a.Usage, a.At))
	case "abort_active_runs":
		return s.AbortActiveRuns(ctx, a.Text)
	case "create_message":
		return with(raw, func(p protocol.Message) (any, error) { return s.CreateMessage(ctx, p) })
	case "update_message":
		return with(raw, func(p protocol.Message) (any, error) { return s.UpdateMessage(ctx, p) })
	case "edit_message_version":
		return with(raw, func(p protocol.MessageEditParams) (any, error) { return s.EditMessageVersion(ctx, p) })
	case "switch_message_version":
		return with(raw, func(p protocol.MessageSwitchVersionParams) (any, error) { return s.SwitchMessageVersion(ctx, p) })
	case "list_messages":
		return with(raw, func(p protocol.MessageListParams) (any, error) { return s.ListMessages(ctx, p) })
	case "upsert_turn_item":
		return with(raw, func(p protocol.TurnItem) (any, error) { return s.UpsertTurnItem(ctx, p) })
	case "get_turn_item":
		return s.GetTurnItem(ctx, a.ID)
	case "list_turn_items":
		return s.ListTurnItems(ctx, a.ID, a.Other)
	case "create_runtime_request":
		return with(raw, func(p protocol.RuntimeRequest) (any, error) { return s.CreateRuntimeRequest(ctx, p) })
	case "resolve_runtime_request":
		return with(raw, func(p protocol.RequestResolveParams) (any, error) { return s.ResolveRuntimeRequest(ctx, p) })
	case "dismiss_runtime_request":
		return done(s.DismissRuntimeRequest(ctx, a.ID))
	case "list_runtime_requests":
		return with(raw, func(p protocol.RequestListParams) (any, error) { return s.ListRuntimeRequests(ctx, p) })
	case "enqueue_message":
		return with(raw, func(p protocol.QueuedMessage) (any, error) { return s.EnqueueMessage(ctx, p) })
	case "enqueue_message_for_run":
		return s.EnqueueMessageForRun(ctx, protocol.QueuedMessage{ThreadID: a.ID, Text: a.Text}, a.Other)
	case "list_queued_messages":
		return s.ListQueuedMessages(ctx, a.ID)
	case "dequeue_next_message":
		return s.DequeueNextMessage(ctx, a.ID)
	case "delete_queued_message":
		return done(s.DeleteQueuedMessage(ctx, a.ID, a.Other))
	case "promote_queued_message":
		return done(s.PromoteQueuedMessage(ctx, a.ID, a.Other))
	case "create_checkpoint":
		return with(raw, func(p protocol.Checkpoint) (any, error) { return s.CreateCheckpoint(ctx, p) })
	case "list_checkpoints":
		return s.ListCheckpoints(ctx, a.ID)
	case "delete_checkpoints_after":
		return done(s.DeleteCheckpointsAfter(ctx, a.ID, a.N))
	case "create_turn_diff":
		return s.CreateTurnDiff(ctx, a.ID, a.Diff)
	case "list_turn_diffs":
		return s.ListTurnDiffs(ctx, a.ID)
	case "create_subagent_draft":
		return with(raw, func(p protocol.ThreadCreateParams) (any, error) { return s.CreateSubagentDraft(ctx, p) })
	case "revise_subagent_draft":
		return s.ReviseSubagentDraft(ctx, a.Thread, a.Text)
	case "start_subagent":
		_, err := s.WriteTx(ctx, store.SubagentStartProjections(a.Thread, a.State, at))
		return done(err)
	case "get_subagent_state":
		return s.GetSubagentState(ctx, a.ID)
	case "ensure_subagent_publication":
		return done(s.EnsureSubagentPublication(ctx, a.ID, a.Text))
	case "record_subagent_publication":
		return done(s.RecordSubagentPublication(ctx, a.ID, a.Text, a.Pull))
	case "release_subagent_report":
		return done(s.ReleaseSubagentReport(ctx, a.ID, a.Other))
	case "recover_subagent_reports":
		return s.RecoverSubagentReports(ctx)
	case "pending_subagent_reports":
		return s.PendingSubagentReports(ctx, a.ID)
	case "wake":
		reports, err := s.PendingSubagentReports(ctx, a.ID)
		if err == nil {
			_, err = s.WriteTx(ctx, store.SubagentWakeProjections(a.ID, reports, at))
		}
		return done(err)
	case "find_subagent":
		return s.FindSubagent(ctx, a.ID, a.Other, a.Text)
	case "create_outbound_draft":
		return with(raw, func(p protocol.ThreadCreateParams) (any, error) { return s.CreateOutboundDraft(ctx, p, "prj_far") })
	case "import_subagent_draft":
		return s.ImportSubagentDraft(ctx, a.Thread)
	case "discard_imported_draft":
		return done(s.DiscardImportedDraft(ctx, a.ID))
	case "acknowledge_peer_report":
		return done(s.AcknowledgePeerReport(ctx, a.ID, at))
	case "peer_project":
		return s.PeerProject(ctx, a.ID)
	case "active_peer_subagents":
		return s.ActivePeerSubagents(ctx)
	case "sync_peer_subagent":
		return s.SyncPeerSubagent(ctx, a.Thread, a.State, a.Text)
	case "set_peer_active":
		return done(s.SetPeerActive(ctx, a.ID, a.Flag))
	case "peer_subagents_by_host":
		return s.PeerSubagentsByHost(ctx, a.Text)
	case "create_reply_actions":
		return s.CreateReplyActions(ctx, a.ID, a.Other, a.Text, a.Inputs)
	case "list_reply_actions":
		return s.ListReplyActions(ctx, a.ID, a.Other)
	case "mark_reply_action_started":
		return s.MarkReplyActionStarted(ctx, a.ID, a.Other, at)
	case "mark_reply_action_failed":
		return s.MarkReplyActionFailed(ctx, a.ID, a.Text)
	}
	panic("unknown op " + op)
}

func main() {
	ctx := context.Background()
	s, err := store.Open(ctx, store.Options{DataDir: os.Args[1]})
	if err != nil {
		panic(err)
	}
	script, err := os.ReadFile(os.Args[2])
	if err != nil {
		panic(err)
	}
	vars := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(script)), "\n") {
		for k, v := range vars {
			line = strings.ReplaceAll(line, "{"+k+"}", v)
		}
		var st step
		if err := json.Unmarshal([]byte(line), &st); err != nil {
			panic(err)
		}
		start := time.Now().UnixNano()
		res, err := call(ctx, s, st.Op, st.P)
		if err != nil {
			res = map[string]string{"error": err.Error()}
		}
		out, merr := json.Marshal(res)
		if merr != nil {
			panic(merr)
		}
		if st.As != "" {
			var one struct{ ID string }
			var many []struct{ ID string }
			if json.Unmarshal(out, &one) == nil && one.ID != "" {
				vars[st.As] = one.ID
			} else if json.Unmarshal(out, &many) == nil && len(many) > 0 {
				vars[st.As] = many[0].ID
			}
		}
		fmt.Printf("%d\t%s\t%s\n", start, st.Op, out)
	}
	if err := s.Close(); err != nil {
		panic(err)
	}
}
