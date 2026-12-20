# Android risk review implementation status

## T1 — shared catalog and review contracts

Status: implemented; engineering checks passed; pending OCR model review and independent human review. This is not feature acceptance.

- Catalog V1 contains 12 patterns across lifecycle, state consistency and data loss.
- Tests preceded implementation; missing interfaces and the external mutation regression produced expected failures before passing.
- `make license-add`, `make check`, `make test` (30 packages, including race detection), `make build`, and `git diff --check` passed.
- Baseline and final tests ran with inherited OTEL_TRACES_SAMPLER and OTEL_TRACES_SAMPLER_ARG unset, because the environment's 1% trace sampling caused telemetry assertions to fail before any source change.
- OCR self-review attempted with `ocr review --audience agent --background "Android risk review enhancement: shared domain catalog and deterministic evidence contracts"`; blocked by absence of a configured LLM endpoint. No model review result is claimed.
- Evidence checker is simulated in T1 tests; actual sealed source access is a T3 requirement. Full coverage gate and model-quality evaluation remain outstanding.
- Owner authorized submission on the feature branch for subsequent human review; main is untouched.

## T2–T3 — native CLI, review flow and evidence-backed output

Status: implementation and initial focused engineering checks completed; final regression and independent review pending.

### Implemented behavior

- `ocr review --android-review` explicitly enables the three domains in the existing Plan/Main workflow, including small diffs that skip Plan and later rounds without plan guidance. The default remains unchanged.
- Native review registers all selected groups before dispatch. The existing task key binds each assessment to the assigned scope; no additional independent LLM review loop.
- `submit_android_assessment` accepts one domain at a time. Only source-supported confirmed findings enter the ordinary comment worker/collector/filter path; pending risks remain separate. `task_done` cannot complete an enabled group with missing/incomplete domain dispositions.
- Evidence access uses the already sealed old/new CodeAccess revisions (including workspace snapshots); reference paths must satisfy review exclusion policy. Anchors must uniquely match a consecutive new-side hunk excerpt with at least one added line. Final output rechecks the anchor instead of inheriting the general resolver's old-side fallback.
- JSON adds optional `android_review`; text lists coverage, pending risks, limitations, and visible retractions. A partial specialist review retains the report and exits non-zero. Enabled SARIF/resume are rejected, including attempts to resume a specialist session without the flag.
- Optional `retractions` is an additive refinement of FR-05: each entry has `finding_id`, `reason`, and source `evidence`. The model receives accepted IDs, and the store rejects silent withdrawal, cross-scope retraction and fabricated evidence. Retracted findings are no longer counted as confirmed or pending; the report retains their counterevidence. A retracted ID cannot be silently reinstated.
- Raw source matching and valid disposition submission do not establish semantic or dynamic correctness. Real model performance and Android-device behavior are not established by the mocked endpoint tests.

### Verification initially observed

- T2 red interfaces and T3 red tool/evidence/output tests failed as expected before implementation.
- T2 agent, CLI and session package tests passed. T3 focused androidreview, reviewtask, tool, toolsconfig, agent and CLI package tests passed, including mocked LLM native complete/partial result, no-model preview, and refusal to resume.
- Explicit-retraction test initially failed due to missing contract; focused tests passed after implementation.
- `make build` and final `make check` passed. OCR self-review was attempted but no LLM endpoint is configured; no self-review verdict is claimed.
- Independent human review, real LLM evaluation, delegation mode, Skill integration, synthetic corpus and AI Note historical bug replay remain outstanding. No merge into main and no PR was requested.

### Final engineering evidence for this increment

- Full `make test`: all 30 Go packages passed with `-race -count=1`; the same telemetry-sampler isolation as T1 was used.
- `make coverage`: PASS, 91.0% project-wide statement coverage (threshold 90%). The new androidreview package measured 81.7%; this is not a per-package coverage pass claim.
- The full regression/coverage commands were started before the final text-output hardening and text-specific test. The final `make check`, CLI build, and separate focused `make test PACKAGES="./cmd/opencodereview -run 'TestAndroid'"` passed on the final output implementation, including the text test, exact snapshot sides, no-model preview, and complete/partial JSON behavior. No full-suite result is attributed to the newly added text-only test.
- The self-review command on the final built CLI exited 1 with "no valid LLM endpoint configured". Model evaluation and independent human review are BLOCKED/NOT RUN, not passed.
- T2/T3 are published together as one reviewable increment because enabling the CLI before its submission/reporting loop is connected would expose a misleading intermediate capability. The original plan remains a checklist for final acceptance, not a statement that every acceptance scenario has been exercised.

## T4–T5 — delegated validation and dual-mode Skill entry points

### Implementation

- Opt-in `ocr delegate preview --android-review` adds a versioned specialist extension with the exact selected path/status identities and deterministic unit IDs. The actual selected diff content, resolved comparison, optional background and grouped rule content contribute to the fingerprint; line counts alone cannot establish identity. Opt-out preview and rule JSON retain their existing schema and grouping.
- Opt-in `ocr delegate rule --android-review` exposes the same catalog and rendered specialist guidance used by Native. Both JSON and text expose the extension; validation emits JSON only.
- `ocr delegate android-validate --android-review --input ...` is model-free. It bounds input to 4 MiB, checks schema/catalog/fingerprint, verifies each admitted scope, rejects duplicate units/domain assessments, validates source anchors and evidence with the shared contract and store, and recomputes counts. Missing scopes, missing or incomplete dispositions and skipped units remain partial and cause a nonzero exit after report emission. A unit only contributes completed-domain counts when the entire unit is complete, consistent with the native store.
- Committed evidence is read from resolved old/new revisions. Workspace evidence is live and rejects symlink aliases. Re-read selection, comparison and rule/background context after validation. Changed selected inputs fail rather than silently reusing the report. Transient modifications and changes to unselected context can still escape the fingerprint; the host must preserve and recheck actual reviewed diffs. This is source/contract validation, not proof of model reasoning or runtime behavior.
- The files implementing T4 are named `delegate_android_review.go` and `delegate_android_review_test.go` rather than the originally planned `*_android.go` names: Go treats an `_android.go` suffix as an Android OS build constraint, which would omit the delegation implementation on developer desktops and CI.
- Canonical native/delegation Skills, plugin and Codex Skill mirrors, and all three native PR helper copies explicitly forward the opt-in. Native PR trust policy and fixed revisions are retained. Delegated Skills instruct the host to investigate and countercheck all three domains, construct the envelope, validate, and separate confirmed defects from pending risks. Independent slash commands/IDE entry points and package distribution are not newly certified. Old CLI failures must not be treated as an Android review success.
- See `usage.md` for activation, input/output contracts and compatibility limits.

### Verification

- New Go focused tests passed after implementation (eight CLI tests and one Skill instruction contract test), including workspace and commit/range drift, pinned input success, duplicate domains, missing scopes/domains, malformed findings/anchors/evidence, downgrade to pending, no reviewable files, 4 MiB cap, deleted/recreated identity, excludes and symlink alias refusal.
- Node plugin contract test passed, including equality of canonical and published Skill/helper mirrors. Python PR helper suite passed (21 tests), including explicit Android flag forwarding, unchanged default arguments, policy and pinned SHA checks, and cleanup refusal with incompatible options.
- This implementation is not a claim of Android-domain accuracy. T6 synthetic benchmarks and actual historical AI Note replay, T7 real-model runs, independent human review, and distribution acceptance remain outstanding.
- Final low-concurrency `make check` and `make build` passed after an earlier concurrent compilation was killed by the executor's memory limit. The final built binary passed an isolated no-model CLI smoke test: preview, rule, default JSON complete/partial validation, nonzero drift refusal and no session persistence.
- `make coverage` on the final source passed the project-wide gate at 90.9% (CLI package 89.6%, shared androidreview package 81.7%; not per-package 90% claims). Both Go verification commands used the prior telemetry-sampler isolation to avoid the environment's 1% tracing configuration changing baseline tests.
- The required OCR self-review was attempted with the final built binary and failed before model invocation because no valid LLM endpoint is configured. The earlier user-approved branch-only delivery with pending model/human review remains the working disposition; no model self-review verdict is claimed.
- Final full `make test` after evidence hardening: all 30 Go packages passed with race detection, including the new range-drift, evidence-exclusion and Skill-contract tests. T4 and T5 are separate commits on the existing feature branch; main is unchanged.

## T6.1–T6.4 — offline evaluation harness (not model acceptance)

- Added 24 synthetic cases (12 matched positive/negative pairs, shared before snapshots) in `internal/androidreview/testdata/cases/`. Twelve cases include cross-file evidence; 23 have at most five lines of patch churn. They are source-level scenario fixtures, not built or device-tested Android applications. Their semantic labels still require independent expert review.
- `scripts/android-review-eval.py` materializes standalone neutral Git repositories, validates historical provenance declarations, checks immutable run/report identities and coverage, computes independently adjudicated metrics, and exposes per-case, per-mode/arm/round/domain results, paired incremental/lost TPs and worst-round metrics. It does not call a model or auto-adjudicate.
- User confirmed that real historical assets are not currently available. Empty history manifest and 192 unexecuted synthetic runs correctly produce BLOCKED and exit 1; no historical or model metrics were invented. The four-arm two-round A/B protocol and artifact schema are documented in `evaluation.md`. Independent review of ground truth, real-model evaluation, actual historical replay, escape analysis, retuning and T7 remain outstanding.
- Ten Python tests passed with the previously built T5 binary, including actual native/delegate preview for all 24 materialized fixtures (48 CLI calls), report binding, incomplete coverage refusal, duplicate TP handling, pending status separation, and drift rejection. Native fake-provider execution remains covered by existing Go tests, not by a new model-quality claim.
- `make license-add`, `make check` and `make coverage` passed; project statement coverage 90.9%. No production Go files changed. Self-review using current available OCR binary failed before model invocation (no valid LLM endpoint). Independent model/human review remains pending.
- Full `make test` passed all 30 Go packages with race detection. The verification used the prior telemetry-sampler isolation. The final Python scorer refinements were separately tested; CLI preview smoke ran on the T5 build because production Go source did not change.
