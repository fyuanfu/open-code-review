// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package reviewtask

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/alibaba/open-code-review/internal/androidreview"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/telemetry"
	"github.com/alibaba/open-code-review/internal/tool"
)

func (r *Runner) completeTask(key string) tool.TaskCheckpoint {
	if r.deps.AndroidStore != nil {
		if missing := r.deps.AndroidStore.MissingDomains(key); len(missing) > 0 {
			return tool.Of(fmt.Sprintf("Android assessment incomplete for %v; submit the missing domains or report FAILED.", missing))
		}
	}
	return tool.Complete()
}

func (r *Runner) handleAndroidAssessment(ctx context.Context, key string, call llm.ToolCall, rec *session.TaskRecord) tool.TaskCheckpoint {
	name := tool.SubmitAndroidAssessment.Name()
	if r.deps.AndroidStore == nil || r.deps.AndroidScopeLookup == nil || r.deps.AndroidEvidenceChecker == nil {
		return r.toolFailureResult(key, name, tool.NotAvailableMsg)
	}
	number := r.RecordToolCall(name)
	started := time.Now()
	_, span := telemetry.StartToolSpan(ctx, name)
	defer span.End()
	fail := func(err error) tool.TaskCheckpoint {
		duration := time.Since(started)
		telemetry.RecordToolResult(span, name, duration.Milliseconds(), err)
		telemetry.RecordToolCall(ctx, name, duration, false)
		telemetry.PrintToolCallError(name, err)
		r.RecordToolFailure(number, name, key, err.Error(), rec, call.Function.Arguments, duration)
		return r.toolFailureResult(key, name, "Error: "+err.Error())
	}
	scope, ok := r.deps.AndroidScopeLookup(key)
	if !ok {
		return fail(fmt.Errorf("no Android review scope for this task"))
	}
	if len(call.Function.Arguments) > androidreview.MaxDelegatedInputBytes {
		return fail(fmt.Errorf("assessment exceeds input limit"))
	}
	var a model.AndroidAssessment
	if err := json.Unmarshal([]byte(call.Function.Arguments), &a); err != nil {
		return fail(fmt.Errorf("invalid assessment: %w", err))
	}
	if a.UnitID != "" && a.UnitID != scope.UnitID {
		return fail(fmt.Errorf("cannot submit for a different review unit"))
	}
	a.UnitID = scope.UnitID
	comments, err := r.deps.AndroidStore.Submit(scope, a, r.deps.AndroidEvidenceChecker(ctx, scope))
	if err != nil {
		return fail(err)
	}
	if len(comments) > 0 {
		if r.deps.CommentWorkerPool != nil {
			asyncCtx := context.WithoutCancel(ctx)
			r.deps.CommentWorkerPool.SubmitFor(key, func() ([]model.LlmComment, error) { r.processReviewComments(asyncCtx, comments); return nil, nil })
		} else {
			r.processReviewComments(ctx, comments)
		}
	}
	var ids []string
	for _, f := range a.Findings {
		ids = append(ids, androidreview.FindingID(f))
	}
	result := fmt.Sprintf("Android assessment accepted; %d newly confirmed comments queued. Evidence gaps remain separate as pending risks. Finding IDs: %s. Retractions: %d.", len(comments), strings.Join(ids, ", "), len(a.Retractions))
	if rec != nil {
		rec.AddToolResult(name, call.Function.Arguments, result)
	}
	duration := time.Since(started)
	telemetry.RecordToolResult(span, name, duration.Milliseconds(), nil)
	telemetry.RecordToolCall(ctx, name, duration, true)
	telemetry.PrintToolCallFinished(name, duration)
	r.resetToolFailureStreak(key, name)
	return tool.Of(result)
}
