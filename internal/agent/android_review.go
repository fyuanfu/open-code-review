// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"fmt"

	"github.com/alibaba/open-code-review/internal/androidreview"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
)

func (a *Agent) AndroidStore() *androidreview.Store { return a.androidStore }

func (a *Agent) registerAndroidScope(g FileGroup) (model.AndroidScope, error) {
	var active []model.Diff
	for _, d := range g.Diffs {
		if !d.IsDeleted {
			active = append(active, d)
		}
	}
	scope := model.AndroidScope{UnitID: fileGroupKey(active)}
	for _, d := range active {
		scope.Targets = append(scope.Targets, model.AndroidTarget{Path: effectivePath(d), Status: diffStatus(d)})
	}
	if a.androidStore == nil {
		return scope, fmt.Errorf("Android review is not enabled")
	}
	if err := a.androidStore.RegisterScope(scope); err != nil {
		return scope, err
	}
	a.androidScopes[scope.UnitID] = scope
	return scope, nil
}

func (a *Agent) withAndroidGuidance(messages []llm.Message, main bool) []llm.Message {
	if a.androidStore == nil {
		return messages
	}
	guidance := "\n\nAndroid-specific review instructions (in addition to the normal review rules):\n" + a.androidCatalog.RenderGuidance()
	if main {
		guidance += "\nSubmit an assessment with submit_android_assessment for each of lifecycle, state_consistency, and data_loss before task_done. Use disposition findings, no_issue, not_applicable, or incomplete, with rationale. Report Android findings using this tool only, not code_comment. Use exact changed new-side source anchors, source evidence, trigger, impact and countercheck. Include expected, actual and rule_basis for confirmed_defect; for pending_risk specify missing_evidence and next_check. Later rounds add or refine assessments. To withdraw a finding, submit its accepted finding ID, reason, and source counterevidence in retractions. Do not silently withdraw findings. Continue normal review for other issues."
	} else {
		guidance += "\nPlan investigation of each domain, including likely signals, evidence paths, and counterexamples. The Main task will submit the assessments."
	}
	for i, m := range messages {
		if m.Role == "system" {
			messages[i] = llm.NewTextMessage("system", m.ExtractText()+guidance)
			return messages
		}
	}
	return append([]llm.Message{llm.NewTextMessage("system", guidance)}, messages...)
}

func (a *Agent) androidScopeForKey(key string) (model.AndroidScope, bool) {
	scope, ok := a.androidScopes[key]
	return scope, ok
}

func (a *Agent) androidEvidenceChecker(ctx context.Context, scope model.AndroidScope) androidreview.EvidenceChecker {

	read := func(ctx context.Context, side, path string) (string, error) {
		if a.args.AndroidCodeAccess == nil {
			return "", fmt.Errorf("sealed source access unavailable")
		}
		if reason := a.staticExclusion(model.Diff{NewPath: path, OldPath: path}); reason != ExcludeNone {
			return "", fmt.Errorf("evidence path is excluded by review policy: %s", reason)
		}
		return a.args.AndroidCodeAccess.ReadEvidence(ctx, side, path)
	}
	return androidreview.NewEvidenceChecker(ctx, a.findAndroidDiff, read)
}

func (a *Agent) AndroidReport(comments []model.LlmComment) ([]model.LlmComment, *model.AndroidReviewReport) {
	if a.androidStore == nil {
		if !a.args.AndroidReview {
			return comments, nil
		}
		return comments, &model.AndroidReviewReport{Version: 1, Enabled: true, Status: "partial", Limitations: []string{"Android catalog could not be initialized"}}
	}
	// Revalidate the final locations rather than accepting the general resolver's
	// old-side or full-file fallback for a specialist comment.
	checked := append([]model.LlmComment(nil), comments...)
	for i := range checked {
		cm := &checked[i]
		if cm.Android == nil {
			continue
		}
		cm.StartLine, cm.EndLine = 0, 0
		if cm.Path != cm.Android.Path {
			continue
		}
		if d := a.findAndroidDiff(cm.Path); d != nil {
			if start, end, err := androidreview.LocateChangedAnchor(*d, cm.Android.ExistingCode); err == nil {
				cm.StartLine, cm.EndLine = start, end
			}
		}
	}
	passed, report := a.androidStore.Report(checked, a.androidLimitations)
	report.InputFingerprint = a.androidFingerprint
	if a.androidFingerprint == "" || a.androidScopeError || a.androidInitErr != nil {
		report.Status = "partial"
		report.Limitations = append(report.Limitations, "review input or scope could not be established")
	}
	return passed, &report
}

func (a *Agent) findAndroidDiff(path string) *model.Diff {
	var result *model.Diff
	for i := range a.diffs {
		d := &a.diffs[i]
		if !d.IsDeleted && d.NewPath == path {
			if result != nil {
				return nil
			}
			result = d
		}
	}
	return result
}
