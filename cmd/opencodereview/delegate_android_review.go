// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/alibaba/open-code-review/internal/agent"
	"github.com/alibaba/open-code-review/internal/androidreview"
	"github.com/alibaba/open-code-review/internal/delegate"
	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/pathutil"
	"github.com/alibaba/open-code-review/internal/tool"
	"github.com/spf13/cobra"
)

type delegateAndroidPreview struct {
	Version          int                  `json:"version"`
	Enabled          bool                 `json:"enabled"`
	CatalogVersion   string               `json:"catalog_version"`
	InputFingerprint string               `json:"input_fingerprint"`
	ResolvedBase     string               `json:"resolved_base,omitempty"`
	ResolvedHead     string               `json:"resolved_head,omitempty"`
	BaseIsEmpty      bool                 `json:"base_is_empty"`
	Units            []model.AndroidScope `json:"units"`
}
type delegateAndroidRules struct {
	Version        int    `json:"version"`
	CatalogVersion string `json:"catalog_version"`
	Guidance       string `json:"guidance"`
}
type delegateAndroidResult struct {
	SchemaVersion int                       `json:"schema_version"`
	Comments      []model.LlmComment        `json:"comments"`
	AndroidReview model.AndroidReviewReport `json:"android_review"`
}

func digestJSON(value any) string {
	raw, _ := json.Marshal(value)
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:])
}

func (dc *delegateContext) androidPreview(p *agent.DiffPreview) (*delegateAndroidPreview, error) {
	c, err := androidreview.LoadCatalog()
	if err != nil {
		return nil, err
	}
	if dc.resolution == nil {
		return nil, fmt.Errorf("comparison resolution unavailable")
	}
	units := make([]model.AndroidScope, 0, p.ReviewableCount)
	seen := map[model.AndroidTarget]bool{}
	for _, e := range p.Entries {
		if !e.WillReview {
			continue
		}
		target := model.AndroidTarget{Path: e.Path, Status: e.Status}
		if seen[target] {
			return nil, fmt.Errorf("duplicate selected target: %s", e.Path)
		}
		seen[target] = true
		units = append(units, model.AndroidScope{UnitID: digestJSON(target), Targets: []model.AndroidTarget{target}})
	}
	if len(units) != len(p.SelectedDiffs) {
		return nil, fmt.Errorf("selected diff identities are inconsistent")
	}
	paths := make([]string, 0, len(units))
	for _, unit := range units {
		paths = append(paths, unit.Targets[0].Path)
	}
	slices.Sort(paths)
	fingerprint := digestJSON([]any{dc.reviewMode(), dc.resolution, androidreview.Fingerprint(p.SelectedDiffs), dc.opts.background, delegate.GroupRules(dc.resolver(), paths)})
	return &delegateAndroidPreview{Version: 1, Enabled: true, CatalogVersion: c.Version, InputFingerprint: fingerprint, ResolvedBase: dc.resolution.ResolvedBase, ResolvedHead: dc.resolution.ResolvedHead, BaseIsEmpty: dc.resolution.BaseIsEmpty, Units: units}, nil
}
func androidRules() (*delegateAndroidRules, error) {
	c, err := androidreview.LoadCatalog()
	if err != nil {
		return nil, err
	}
	return &delegateAndroidRules{Version: 1, CatalogVersion: c.Version, Guidance: c.RenderGuidance()}, nil
}

func registerDelegateAndroidValidate() {
	var opts delegateOptions
	var input string
	cmd := &cobra.Command{Use: "android-validate", Short: "Validate a delegated Android assessment against current review input", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		if err := validateDelegateOptions(&opts); err != nil {
			return err
		}
		return executeDelegateAndroidValidate(opts, input)
	}}
	registerDelegateFlags(cmd, &opts)
	// The result is a machine-readable report, including on partial coverage.
	cmd.Flags().Lookup("format").DefValue = "json"
	opts.format = "json"
	cmd.Flags().StringVar(&input, "input", "", "path to delegated Android result JSON")
	delegateCmd.AddCommand(cmd)
}

func readAndroidEnvelope(path string) (model.AndroidDelegatedResult, error) {
	var result model.AndroidDelegatedResult
	info, err := os.Stat(path)
	if err != nil {
		return result, err
	}
	if !info.Mode().IsRegular() {
		return result, fmt.Errorf("input must be a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return result, err
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil {
		return result, err
	}
	if !info.Mode().IsRegular() {
		return result, fmt.Errorf("input must be a regular file")
	}
	raw, err := io.ReadAll(io.LimitReader(f, androidreview.MaxDelegatedInputBytes+1))
	if err != nil {
		return result, err
	}
	if len(raw) > androidreview.MaxDelegatedInputBytes {
		return result, fmt.Errorf("Android input exceeds 4 MiB")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&result); err != nil {
		return result, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return result, fmt.Errorf("unexpected trailing JSON input")
	}
	return result, nil
}

func executeDelegateAndroidValidate(opts delegateOptions, input string) error {
	if !opts.androidReview {
		return fmt.Errorf("android-validate requires --android-review")
	}
	if opts.format != "json" {
		return fmt.Errorf("android-validate requires JSON output")
	}
	envelope, err := readAndroidEnvelope(input)
	if err != nil {
		return err
	}
	dc, err := loadDelegateContext(opts)
	if err != nil {
		return err
	}
	ctx := context.Background()
	p, err := dc.preview(ctx)
	if err != nil {
		return err
	}
	expected, err := dc.androidPreview(p)
	if err != nil {
		return err
	}
	if envelope.SchemaVersion != 1 || envelope.CatalogVersion != expected.CatalogVersion {
		return fmt.Errorf("Android schema or catalog version mismatch")
	}
	if envelope.InputFingerprint != expected.InputFingerprint {
		return fmt.Errorf("Android input fingerprint mismatch; repeat preview and review")
	}
	c, err := androidreview.LoadCatalog()
	if err != nil {
		return err
	}
	store := androidreview.NewStore(c)
	scopes := map[string]model.AndroidScope{}
	for _, s := range expected.Units {
		if err := store.RegisterScope(s); err != nil {
			return err
		}
		scopes[s.UnitID] = s
	}
	submitted := map[string]model.AndroidUnitResult{}
	for _, u := range envelope.Units {
		s, ok := scopes[u.Scope.UnitID]
		if !ok || !slices.Equal(s.Targets, u.Scope.Targets) {
			return fmt.Errorf("unit scope does not match selected target")
		}
		if _, ok := submitted[s.UnitID]; ok {
			return fmt.Errorf("duplicate unit")
		}
		if len(u.Reason) > androidreview.MaxTextBytes {
			return fmt.Errorf("unit reason exceeds limit")
		}
		submitted[s.UnitID] = u
	}
	lookup := func(path string) *model.Diff {
		var found *model.Diff
		for i := range p.SelectedDiffs {
			d := &p.SelectedDiffs[i]
			if d.NewPath == path && !d.IsDeleted {
				if found != nil {
					return nil
				}
				found = d
			}
		}
		return found
	}
	current := tool.RevisionReader(dc.cc.RepoDir, dc.resolution.ResolvedHead, dc.cc.GitRunner)
	if dc.reviewMode() == "workspace" {
		current = tool.FileReader{RepoDir: dc.cc.RepoDir, Mode: tool.ModeWorkspace, Runner: dc.cc.GitRunner}
	}
	previous := tool.RevisionReader(dc.cc.RepoDir, dc.resolution.ResolvedBase, dc.cc.GitRunner)
	var ignores diff.GitignorePatterns
	if dc.resolution.ResolvedHead != "" {
		ignores, err = diff.LoadGitignoreAtRef(ctx, dc.cc.RepoDir, dc.resolution.ResolvedHead, dc.cc.GitRunner)
		if err != nil {
			return err
		}
	}
	read := func(ctx context.Context, side, path string) (string, error) {
		if diff.ProviderDirPrefix(path) != "" || ignores.Matches(path) {
			return "", fmt.Errorf("evidence path excluded by provider policy")
		}
		if reason := agent.EvidenceExclusion(agent.Args{FileFilter: dc.cc.FileFilter}, path); reason != agent.ExcludeNone {
			return "", fmt.Errorf("evidence path excluded: %s", reason)
		}
		for _, e := range p.Entries {
			if e.Path == path && !e.WillReview && e.ExcludeReason != model.ExcludeDeleted {
				return "", fmt.Errorf("evidence path excluded: %s", e.ExcludeReason)
			}
		}
		if side == "old" {
			return previous.ReadEvidence(ctx, path)
		}
		if dc.reviewMode() == "workspace" {
			// Reject aliases so a permitted source path cannot reference an excluded file.
			root, err := pathutil.CanonicalPath(dc.cc.RepoDir)
			if err != nil {
				return "", err
			}
			lexical := filepath.Join(root, filepath.FromSlash(path))
			resolved, err := filepath.EvalSymlinks(lexical)
			if err != nil {
				return "", err
			}
			if lexical != resolved {
				return "", fmt.Errorf("symlinked workspace evidence is not supported")
			}
		}
		return current.ReadEvidence(ctx, path)
	}
	checker := androidreview.NewEvidenceChecker(ctx, lookup, read)
	seen := map[string]map[model.AndroidDomain]bool{}
	comments := make([]model.LlmComment, 0)
	for _, a := range envelope.Assessments {
		scope, ok := scopes[a.UnitID]
		if !ok {
			return fmt.Errorf("assessment outside selected scope")
		}
		if _, ok := submitted[a.UnitID]; !ok {
			return fmt.Errorf("assessment has no submitted unit")
		}
		if seen[a.UnitID] == nil {
			seen[a.UnitID] = map[model.AndroidDomain]bool{}
		}
		if seen[a.UnitID][a.Domain] {
			return fmt.Errorf("duplicate domain assessment")
		}
		seen[a.UnitID][a.Domain] = true
		accepted, err := store.Submit(scope, a, checker)
		if err != nil {
			return err
		}
		for _, cm := range accepted {
			if d := lookup(cm.Path); d != nil {
				cm.StartLine, cm.EndLine, err = androidreview.LocateChangedAnchor(*d, cm.ExistingCode)
				if err != nil {
					return err
				}
			}
			comments = append(comments, cm)
		}
	}
	for id := range scopes {
		u, ok := submitted[id]
		reason := u.Reason
		complete := ok && u.Completed && len(store.MissingDomains(id)) == 0
		if !complete && reason == "" {
			reason = "unit or domain assessment incomplete"
		}
		store.MarkUnitCompleted(id, complete, reason)
	}
	// A delegated workspace is live, and a moving ref can also change between
	// preview and validation. Recompute after all evidence reads.
	fresh, err := loadDelegateContext(opts)
	if err != nil {
		return err
	}
	after, err := fresh.preview(ctx)
	if err != nil {
		return err
	}
	latest, err := fresh.androidPreview(after)
	if err != nil {
		return err
	}
	if latest.InputFingerprint != expected.InputFingerprint {
		return fmt.Errorf("Android input fingerprint changed during validation")
	}
	limits := []string{"Validation checks source references and coverage, not semantic correctness or runtime reproduction."}
	if dc.reviewMode() == "workspace" {
		limits = append(limits, "Workspace uses live reads; transient changes or unselected context drift cannot be excluded.")
	}
	passed, report := store.Report(comments, limits)
	report.InputFingerprint = expected.InputFingerprint
	if err := writeDelegateJSON(delegateAndroidResult{SchemaVersion: 1, Comments: passed, AndroidReview: report}); err != nil {
		return err
	}
	if report.Status != "complete" {
		return fmt.Errorf("Android assessment coverage is partial")
	}
	return nil
}
