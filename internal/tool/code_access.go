// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package tool

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/alibaba/open-code-review/internal/gitcmd"
)

func RevisionReader(repo, revision string, runner *gitcmd.Runner) FileReader {
	if revision == "" {
		return FileReader{RepoDir: repo, Mode: ModeEmpty, Runner: runner}
	}
	return FileReader{RepoDir: repo, Mode: ModeCommit, Ref: revision, Runner: runner.WithAttributeSource(revision)}
}

type CodeAccess struct {
	newReader FileReader
	oldReader FileReader
}

func NewComparisonCodeAccess(current, previous FileReader) (*CodeAccess, error) {
	if current.Ref == "" || (current.Mode != ModeRange && current.Mode != ModeCommit) {
		return nil, fmt.Errorf("comparison code access requires a pinned new version")
	}
	if previous.Mode != ModeEmpty && (previous.Ref == "" || (previous.Mode != ModeRange && previous.Mode != ModeCommit)) {
		return nil, fmt.Errorf("comparison code access requires a pinned old version or an empty tree")
	}
	return &CodeAccess{newReader: current, oldReader: previous}, nil
}

func (access *CodeAccess) execute(ctx context.Context, args map[string]any, current *FileReader, run func(*FileReader) (string, error)) (string, error) {
	rawSide, supplied := args["side"]
	if access == nil {
		if supplied {
			return "", fmt.Errorf("side is not supported for this task")
		}
		return run(current)
	}
	side := "new"
	if supplied {
		var valid bool
		side, valid = rawSide.(string)
		if !valid || (side != "new" && side != "old") {
			return "", fmt.Errorf("side must be new or old")
		}
	}
	if side == "new" {
		return run(&access.newReader)
	}
	prefix := "SIDE: old\nREVISION: " + access.oldReader.Ref + "\n"
	if access.oldReader.Mode == ModeEmpty {
		prefix = "SIDE: old\nSOURCE: empty-tree\n"
	}
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("%s%w", prefix, err)
	}
	content, err := run(&access.oldReader)
	if err != nil {
		return "", fmt.Errorf("%s%w", prefix, err)
	}
	return prefix + content, nil
}

// ReadEvidence reads a bounded source blob from the same sealed sides as the review tools.
func (access *CodeAccess) ReadEvidence(ctx context.Context, side, path string) (string, error) {
	if access == nil {
		return "", fmt.Errorf("sealed source access unavailable")
	}
	var reader *FileReader
	switch side {
	case "new":
		reader = &access.newReader
	case "old":
		reader = &access.oldReader
	default:
		return "", fmt.Errorf("invalid source side")
	}
	return reader.ReadEvidence(ctx, path)
}

// ReadEvidence bounds source reads, including live workspace reads.
func (reader *FileReader) ReadEvidence(ctx context.Context, path string) (string, error) {
	const limit = 4 * 1024 * 1024
	var content strings.Builder
	err := reader.read(ctx, path, func(source io.Reader) error {
		n, err := io.Copy(&content, io.LimitReader(source, limit+1))
		if err != nil {
			return err
		}
		if n > limit {
			return fmt.Errorf("evidence source exceeds size limit")
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return content.String(), nil
}
