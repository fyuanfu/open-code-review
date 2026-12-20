// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package androidreview

import (
	"context"
	"fmt"
	"strings"

	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/model"
)

type SourceReader func(ctx context.Context, side, path string) (string, error)

type sourceEvidenceChecker struct {
	ctx    context.Context
	lookup func(string) *model.Diff
	read   SourceReader
}

func NewEvidenceChecker(ctx context.Context, lookup func(string) *model.Diff, read SourceReader) EvidenceChecker {
	return &sourceEvidenceChecker{ctx: ctx, lookup: lookup, read: read}
}

func normalizedLines(content string) []string {
	lines := strings.Split(strings.Trim(strings.ReplaceAll(content, "\r\n", "\n"), "\n"), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return lines
}

// LocateChangedAnchor admits only an unambiguous consecutive new-side excerpt
// overlapping an added line. It never falls back to the old side or other files.
func LocateChangedAnchor(d model.Diff, snippet string) (int, int, error) {
	if d.IsDeleted || d.IsBinary || !nonempty(snippet) {
		return 0, 0, fmt.Errorf("anchor requires changed new-side source")
	}
	want := normalizedLines(snippet)
	var start, end int
	for _, h := range diff.ParseHunks(d.Diff) {
		var lines []string
		var changed []bool
		for _, l := range h.Lines {
			if l.Type != diff.HunkDeleted {
				lines = append(lines, strings.TrimSpace(l.Content))
				changed = append(changed, l.Type == diff.HunkAdded)
			}
		}
		for i := 0; i+len(want) <= len(lines); i++ {
			match, added := true, false
			for j, v := range want {
				if lines[i+j] != v {
					match = false
					break
				}
				added = added || changed[i+j]
			}
			if match && added {
				if start != 0 {
					return 0, 0, fmt.Errorf("anchor has multiple changed matches")
				}
				start = h.NewStart + i
				end = start + len(want) - 1
			}
		}
	}
	if start <= 0 {
		return 0, 0, fmt.Errorf("anchor does not match a changed new-side excerpt")
	}
	return start, end, nil
}

func (c *sourceEvidenceChecker) CheckAnchor(target model.AndroidTarget, snippet string) error {
	if c.lookup == nil || c.read == nil {
		return fmt.Errorf("sealed diff or source access unavailable")
	}
	d := c.lookup(target.Path)
	if d == nil || d.NewPath != target.Path {
		return fmt.Errorf("target not present in selected new-side diff")
	}
	start, end, err := LocateChangedAnchor(*d, snippet)
	if err != nil {
		return err
	}
	return c.CheckEvidence(model.AndroidEvidence{Path: target.Path, Side: "new", Snippet: snippet, StartLine: start, EndLine: end})
}

func (c *sourceEvidenceChecker) CheckEvidence(e model.AndroidEvidence) error {
	if c.read == nil || !safePath(e.Path) || (e.Side != "old" && e.Side != "new") {
		return fmt.Errorf("sealed evidence access unavailable or invalid")
	}
	raw, err := c.read(c.ctx, e.Side, e.Path)
	if err != nil {
		return err
	}
	lines := strings.Split(strings.TrimSuffix(strings.ReplaceAll(raw, "\r\n", "\n"), "\n"), "\n")
	if raw == "" {
		return fmt.Errorf("empty evidence source")
	}
	if e.StartLine > 0 {
		end := e.EndLine
		if end == 0 {
			end = e.StartLine
		}
		if end < e.StartLine || end > len(lines) {
			return fmt.Errorf("evidence range outside source")
		}
		lines = lines[e.StartLine-1 : end]
	} else if e.EndLine != 0 {
		return fmt.Errorf("evidence end without start")
	}
	if !nonempty(e.Snippet) {
		if e.StartLine > 0 {
			return nil
		}
		return fmt.Errorf("missing evidence snippet or range")
	}
	want := normalizedLines(e.Snippet)
	for i := 0; i+len(want) <= len(lines); i++ {
		ok := true
		for j, v := range want {
			if strings.TrimSpace(lines[i+j]) != v {
				ok = false
				break
			}
		}
		if ok {
			return nil
		}
	}
	return fmt.Errorf("evidence snippet does not occur on selected side and range")
}
