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
