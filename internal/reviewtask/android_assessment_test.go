// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package reviewtask

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/androidreview"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/tool"
)

func TestSubmitAndroidAssessment(t *testing.T) {
	ctx := context.Background()
	catalog, err := androidreview.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	store := androidreview.NewStore(catalog)
	scope := model.AndroidScope{UnitID: "Note.kt", Targets: []model.AndroidTarget{{Path: "Note.kt", Status: "modified"}}}
	if err := store.RegisterScope(scope); err != nil {
		t.Fatal(err)
	}
	d := model.Diff{NewPath: "Note.kt", OldPath: "Note.kt", Diff: "@@ -1 +1 @@\n-old()\n+clear()"}
	checker := androidreview.NewEvidenceChecker(ctx, func(string) *model.Diff { return &d }, func(_ context.Context, side, path string) (string, error) { return "clear()\n", nil })
	collector := tool.NewCommentCollector()
	r := NewRunner(Deps{Tools: tool.NewRegistry(), CommentCollector: collector, DiffLookup: func(string) *model.Diff { return &d }, AndroidStore: store, AndroidScopeLookup: func(key string) (model.AndroidScope, bool) { return scope, key == scope.UnitID }, AndroidEvidenceChecker: func(context.Context, model.AndroidScope) androidreview.EvidenceChecker { return checker }})
	call := func(name string, p any) tool.TaskCheckpoint {
		raw, _ := json.Marshal(p)
		return r.executeToolCall(ctx, scope.UnitID, llm.ToolCall{Function: llm.FunctionCall{Name: name, Arguments: string(raw)}}, nil, "")
	}
	if call("task_done", map[string]string{"state": "DONE"}).Completed {
		t.Fatal("completed without domain assessments")
	}
	f := model.AndroidFinding{PatternID: "DL-01", Domain: "data_loss", Status: "confirmed_defect", Path: "Note.kt", ExistingCode: "clear()", Title: "Draft lost", Trigger: "write fails", Expected: "draft remains", Actual: "cleared", Impact: "lost draft", RuleBasis: "recovery contract", Countercheck: "no other save", Severity: "high", Evidence: []model.AndroidEvidence{{Path: "Note.kt", Side: "new", Snippet: "clear()", Explanation: "unconditional clear"}}}
	a := model.AndroidAssessment{Domain: model.DomainDataLoss, Disposition: "findings", Rationale: "save failure", Findings: []model.AndroidFinding{f}}
	a.Findings[0].Path = "other.kt"
	if !strings.Contains(call("submit_android_assessment", a).Data, "Error") {
		t.Fatal("out-of-unit target accepted")
	}
	a.Findings[0] = f
	a.Findings[0].Countercheck = ""
	if strings.Contains(call("submit_android_assessment", a).Data, "Error") || len(collector.Comments()) != 0 {
		t.Fatal("pending should not enter comments")
	}
	a.Findings[0] = f
	if strings.Contains(call("submit_android_assessment", a).Data, "Error") || len(collector.Comments()) != 1 {
		t.Fatal("confirmed should enter existing collector")
	}
	if c := collector.Comments()[0]; c.Android == nil || c.StartLine != 1 {
		t.Fatalf("wrong comment: %+v", c)
	}
	for _, dom := range []model.AndroidDomain{model.DomainLifecycle, model.DomainStateConsistency} {
		if cp := call("submit_android_assessment", model.AndroidAssessment{Domain: dom, Disposition: "no_issue", Rationale: "examined ownership and state"}); strings.Contains(cp.Data, "Error") {
			t.Fatal(cp.Data)
		}
	}
	if !call("task_done", map[string]string{"state": "DONE"}).Completed {
		t.Fatal("complete assessment rejected")
	}
	store.MarkUnitCompleted(scope.UnitID, true, "")
	_, report := store.Report(collector.Comments(), nil)
	if report.Counts.ConfirmedDefects != 1 || report.Counts.PendingRisks != 0 || report.Status != "complete" {
		t.Fatalf("%+v", report)
	}
}
