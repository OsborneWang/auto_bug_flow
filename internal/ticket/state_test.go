package ticket_test

import (
	"errors"
	"path/filepath"
	"testing"

	"bugflow/internal/events"
	"bugflow/internal/store"
	"bugflow/internal/ticket"
)

func newTestStore(t *testing.T) (*store.Store, *ticket.Service) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st, ticket.New(st, events.New())
}

func createTicket(t *testing.T, st *store.Store, bugID int) *store.Ticket {
	t.Helper()
	tk := &store.Ticket{ZentaoBugID: bugID, Title: "测试 Bug", Priority: 2, Severity: 2, Status: ticket.StatusPendingTriage, Clarity: "unreviewed"}
	if _, err := st.InsertTicket(tk); err != nil {
		t.Fatal(err)
	}
	return tk
}

func TestStateMachineTransitions(t *testing.T) {
	st, svc := newTestStore(t)
	tk := createTicket(t, st, 1001)

	// Illegal direct transition pending_triage -> running.
	if _, err := svc.Transition(tk.ID, ticket.StatusRunning, "tester", "", "", nil); err == nil {
		t.Fatal("expected illegal transition error")
	} else {
		var ce *ticket.ConflictError
		if !errors.As(err, &ce) {
			t.Fatalf("expected ConflictError, got %T", err)
		}
	}
	if ticket.CanTransition(ticket.StatusMerged, ticket.StatusQueued) {
		t.Error("merged must be terminal")
	}
	if ticket.CanTransition(ticket.StatusCancelled, ticket.StatusPendingTriage) {
		t.Error("cancelled must be terminal")
	}
	// Clear path: pending_triage -> queued -> running -> awaiting_acceptance -> merging -> merged.
	tk, err := svc.ConfirmClear(tk.ID, "admin", "确认清晰")
	if err != nil || tk.Status != ticket.StatusQueued {
		t.Fatalf("confirm clear: %v %+v", err, tk)
	}
	if tk.QueuedAt == "" {
		t.Error("queued_at not set")
	}
	if _, err := svc.Transition(tk.ID, ticket.StatusRunning, "scheduler", "", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Transition(tk.ID, ticket.StatusAwaitingAcceptance, "worker", "", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Transition(tk.ID, ticket.StatusMerging, "admin", "", "", nil); err != nil {
		t.Fatal(err)
	}
	tk, err = svc.Transition(tk.ID, ticket.StatusMerged, "admin", "", "", nil)
	if err != nil || tk.Status != ticket.StatusMerged || tk.MergedAt == "" {
		t.Fatalf("merge: %v %+v", err, tk)
	}
	// Terminal cannot transition or cancel.
	if _, err := svc.Transition(tk.ID, ticket.StatusCancelled, "admin", "", "", nil); err == nil {
		t.Error("expected conflict from terminal state")
	}
	// Events recorded including notification for awaiting_acceptance / failed etc.
	evts, _ := st.ListTicketEvents(tk.ID, 100)
	if len(evts) < 5 {
		t.Errorf("expected timeline events, got %d", len(evts))
	}
	notes, _ := st.ListNotifications(false, 50)
	if len(notes) == 0 {
		t.Error("expected persisted notifications for awaiting_acceptance")
	}
}

func TestClarificationPlanFlow(t *testing.T) {
	st, svc := newTestStore(t)
	tk := createTicket(t, st, 1002)
	tk, err := svc.MarkNeedsClarification(tk.ID, "admin", "描述不清晰")
	if err != nil || tk.Status != ticket.StatusNeedsClarification || tk.Clarity != "needs_clarification" {
		t.Fatalf("mark unclear: %v %+v", err, tk)
	}
	if _, _, err := svc.AddHumanMessage(tk.ID, "admin", "这里应支持多选", "discussion"); err != nil {
		t.Fatal(err)
	}
	plan1, tk, err := svc.SavePlanDraft(tk.ID, "admin", "# 计划 v1")
	if err != nil || plan1.Version != 1 || tk.Status != ticket.StatusPlanReview {
		t.Fatalf("save plan: %v %+v", err, tk)
	}
	if _, _, err := svc.UpdatePlanDraft(tk.ID, plan1.ID, "admin", "# 计划 v1 修改"); err != nil {
		t.Fatal(err)
	}
	// New draft supersedes old draft.
	plan2, _, err := svc.SavePlanDraft(tk.ID, "analyst", "# 计划 v2")
	if err != nil || plan2.Version != 2 {
		t.Fatal(err)
	}
	// Cannot approve superseded plan.
	if _, _, err := svc.ApprovePlan(tk.ID, plan1.ID, "admin", ""); err == nil {
		t.Fatal("expected error approving superseded plan")
	}
	approved, tk, err := svc.ApprovePlan(tk.ID, plan2.ID, "admin", "批准")
	if err != nil || approved.Status != "approved" || approved.ApprovedBy != "admin" || approved.ApprovedAt == "" {
		t.Fatalf("approve: %v %+v", err, approved)
	}
	if tk.Status != ticket.StatusQueued || tk.PlanApprovedID != plan2.ID {
		t.Fatalf("ticket after approve: %+v", tk)
	}
	if _, _, err := svc.UpdatePlanDraft(tk.ID, plan2.ID, "admin", "x"); err == nil {
		t.Fatal("approved plan must be immutable")
	}
	// Plan list has v2 approved and v1 superseded.
	plans, _ := st.ListPlans(tk.ID)
	if len(plans) != 2 || plans[0].Status != "approved" || plans[1].Status != "superseded" {
		t.Errorf("unexpected plans: %+v", plans)
	}
}

func TestReturnToDiscussionAndRetryFailures(t *testing.T) {
	st, svc := newTestStore(t)
	tk := createTicket(t, st, 1003)
	_, _ = svc.MarkNeedsClarification(tk.ID, "admin", "")
	plan, tk, _ := svc.SavePlanDraft(tk.ID, "admin", "# plan")
	tk, err := svc.ReturnToDiscussion(tk.ID, "admin", "再讨论")
	if err != nil || tk.Status != ticket.StatusNeedsClarification {
		t.Fatalf("return: %v", err)
	}
	plan2, tk, _ := svc.SavePlanDraft(tk.ID, "admin", "# plan2")
	if _, _, err := svc.ApprovePlan(tk.ID, plan.ID, "admin", ""); err == nil {
		t.Fatal("old draft now superseded; approval should fail")
	}
	_, tk, err = svc.ApprovePlan(tk.ID, plan2.ID, "admin", "")
	if err != nil || tk.Status != ticket.StatusQueued {
		t.Fatalf("expected queued, got %s (%v)", tk.Status, err)
	}
	_, _ = svc.Transition(tk.ID, ticket.StatusRunning, "scheduler", "", "", nil)
	tk, err = svc.MarkFailed(tk.ID, "runner", "validation", "模型回退", "run_failed", "验证失败")
	if err != nil || tk.Status != ticket.StatusFailed || tk.LastFailureStage != "validation" {
		t.Fatalf("mark failed: %v %+v", err, tk)
	}
	tk, err = svc.Transition(tk.ID, ticket.StatusQueued, "admin", "retry", "重试", nil)
	if err != nil || tk.Status != ticket.StatusQueued {
		t.Fatalf("retry: %v", err)
	}
	tk, err = svc.Transition(tk.ID, ticket.StatusCancelled, "admin", "cancel", "取消", nil)
	if err != nil || tk.Status != ticket.StatusCancelled {
		t.Fatalf("cancel: %v", err)
	}
}

func TestAttachmentValidationAndLinking(t *testing.T) {
	st, svc := newTestStore(t)
	tk := createTicket(t, st, 2001)
	other := createTicket(t, st, 2002)
	att := &store.Attachment{TicketID: tk.ID, Filename: "a.png", MimeType: "image/png", SizeBytes: 10, FilePath: "/tmp/a.png"}
	if _, err := st.AddAttachment(att); err != nil {
		t.Fatal(err)
	}
	// Image-only human message is allowed.
	m, _, err := svc.AddHumanMessage(tk.ID, "admin", "", "discussion", att.ID)
	if err != nil || m == nil || len(m.Attachments) != 1 {
		t.Fatalf("image-only message failed: %v %+v", err, m)
	}
	// Same attachment cannot be linked twice.
	if _, _, err := svc.AddHumanMessage(tk.ID, "admin", "again", "discussion", att.ID); err == nil {
		t.Fatal("expected attachment reuse failure")
	}
	// Attachment from another ticket is rejected.
	att2 := &store.Attachment{TicketID: other.ID, Filename: "b.png", MimeType: "image/png", SizeBytes: 10, FilePath: "/tmp/b.png"}
	if _, err := st.AddAttachment(att2); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.AddHumanMessage(tk.ID, "admin", "x", "discussion", att2.ID); err == nil {
		t.Fatal("expected cross-ticket attachment rejection")
	}
	// Too many attachments rejected.
	ids := make([]int64, 7)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	if _, _, err := svc.AddHumanMessage(tk.ID, "admin", "x", "discussion", ids...); err == nil {
		t.Fatal("expected max attachment count validation")
	}
	// Empty content without attachments still rejected.
	if _, _, err := svc.AddHumanMessage(tk.ID, "admin", "   ", "discussion"); err == nil {
		t.Fatal("expected empty message rejection")
	}
}
