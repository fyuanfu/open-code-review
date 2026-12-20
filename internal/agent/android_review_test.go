// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/model"
)

func TestAndroidGuidanceForSmallDiff(t *testing.T) {
	setTestHome(t, t.TempDir())
	tpl := budgetAgentTestTemplate()
	tpl.PlanModeLineThreshold = 100
	tpl.MainTask.Messages[0].Content = "review {{system_rule}}"
	tpl.PlanTask = &template.LlmConversation{Messages: []template.ChatMessage{{Role: "system", Content: "plan {{system_rule}}"}}}
	ordinary := New(Args{Template: tpl})
	enabled := New(Args{Template: tpl, AndroidReview: true})
	if ordinary.AndroidStore() != nil || enabled.AndroidStore() == nil {
		t.Fatal("opt-in store initialization")
	}
	if tpl.PlanRequired(1, 1, 1) {
		t.Fatal("small diff should skip plan")
	}
	before, _ := json.Marshal(ordinary.buildMainTaskMessages("project custom rule", "", " +edit", "", ""))
	if strings.Contains(string(before), "android-risk-v1") || !strings.Contains(string(before), "project custom rule") {
		t.Fatal(string(before))
	}
	for _, plan := range []string{"", "optional plan"} {
		actual, _ := json.Marshal(enabled.buildMainTaskMessages("project custom rule", "", " +edit", plan, ""))
		for _, need := range []string{"android-risk-v1", "lifecycle", "state_consistency", "data_loss", "submit_android_assessment", "project custom rule", "counterexample"} {
			if !strings.Contains(string(actual), need) {
				t.Errorf("missing %s", need)
			}
		}
	}
	after, _ := json.Marshal(ordinary.buildMainTaskMessages("project custom rule", "", " +edit", "", ""))
	if string(before) != string(after) {
		t.Fatal("default changed")
	}
	plan, _ := json.Marshal(enabled.buildGroupPlanMessages("+edit", "", "project custom rule"))
	if !strings.Contains(string(plan), "android-risk-v1") || strings.Contains(string(plan), "submit_android_assessment") {
		t.Fatal(string(plan))
	}
}

func TestAndroidScopeSelection(t *testing.T) {
	setTestHome(t, t.TempDir())
	a := New(Args{AndroidReview: true, Template: budgetAgentTestTemplate()})
	g := FileGroup{Diffs: []model.Diff{{NewPath: "Note.kt", OldPath: "Note.kt"}, {NewPath: "new.kt", IsNew: true}, {NewPath: "/dev/null", OldPath: "removed.kt", IsDeleted: true}}}
	scope, err := a.registerAndroidScope(g)
	if err != nil || len(scope.Targets) != 2 {
		t.Fatalf("%+v %v", scope, err)
	}
	if scope.Targets[0].Path != "Note.kt" || scope.Targets[1].Status != "added" {
		t.Fatalf("%+v", scope)
	}
	_, report := a.AndroidStore().Report(nil, nil)
	if report.Status != "partial" || report.Counts.TotalDomains != 3 {
		t.Fatalf("%+v", report)
	}
}

func TestAndroidReportRejectsUnlocatedAndOldSide(t *testing.T) {
	setTestHome(t, t.TempDir())
	a := New(Args{AndroidReview: true, Template: budgetAgentTestTemplate()})
	// The ordinary resolver may use an old-side or full-file fallback. Android
	// findings must not inherit that location.
	a.diffs = []model.Diff{{OldPath: "Note.kt", NewPath: "/dev/null", IsDeleted: true, Diff: "@@ -1 +0,0 @@\n-clear()"}, {NewPath: "Note.kt", OldPath: "/dev/null", IsNew: true, Diff: "@@ -0,0 +1 @@\n+clear()"}}
	if got := a.findAndroidDiff("Note.kt"); got == nil || got.IsDeleted {
		t.Fatalf("wrong new-side identity: %+v", got)
	}
	if got := a.findAndroidDiff("unknown.kt"); got != nil {
		t.Fatal("unknown target accepted")
	}
}
