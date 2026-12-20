// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package model

// AndroidDomain identifies an independently assessed Android risk domain.
type AndroidDomain string

const (
	DomainLifecycle        AndroidDomain = "lifecycle"
	DomainStateConsistency AndroidDomain = "state_consistency"
	DomainDataLoss         AndroidDomain = "data_loss"
)

type AndroidTarget struct {
	Path   string `json:"path"`
	Status string `json:"status"`
}

type AndroidScope struct {
	UnitID  string          `json:"unit_id"`
	Targets []AndroidTarget `json:"targets"`
}

type AndroidEvidence struct {
	Path        string `json:"path"`
	Side        string `json:"side"`
	Snippet     string `json:"snippet,omitempty"`
	StartLine   int    `json:"start_line,omitempty"`
	EndLine     int    `json:"end_line,omitempty"`
	Explanation string `json:"explanation"`
}

type AndroidFinding struct {
	ID              string            `json:"id"`
	PatternID       string            `json:"pattern_id"`
	Domain          string            `json:"domain"`
	Status          string            `json:"status"`
	Path            string            `json:"path"`
	ExistingCode    string            `json:"existing_code"`
	Title           string            `json:"title"`
	Trigger         string            `json:"trigger"`
	Expected        string            `json:"expected,omitempty"`
	Actual          string            `json:"actual,omitempty"`
	Impact          string            `json:"impact"`
	RuleBasis       string            `json:"rule_basis,omitempty"`
	Countercheck    string            `json:"countercheck,omitempty"`
	NextCheck       string            `json:"next_check,omitempty"`
	Severity        string            `json:"severity"`
	Evidence        []AndroidEvidence `json:"evidence"`
	MissingEvidence []string          `json:"missing_evidence"`
	RelatedPatterns []string          `json:"related_patterns,omitempty"`
}

type AndroidRetraction struct {
	FindingID string            `json:"finding_id"`
	Reason    string            `json:"reason"`
	Evidence  []AndroidEvidence `json:"evidence"`
}

type AndroidAssessment struct {
	Retractions []AndroidRetraction `json:"retractions,omitempty"`
	UnitID      string              `json:"unit_id"`
	Domain      AndroidDomain       `json:"domain"`
	Disposition string              `json:"disposition"`
	Rationale   string              `json:"rationale"`
	Findings    []AndroidFinding    `json:"findings"`
}

type AndroidDomainResult struct {
	Domain      AndroidDomain `json:"domain"`
	Disposition string        `json:"disposition"`
	Rationale   string        `json:"rationale"`
	FindingIDs  []string      `json:"finding_ids"`
}

type AndroidUnitResult struct {
	Scope     AndroidScope          `json:"scope"`
	Completed bool                  `json:"completed"`
	Reason    string                `json:"reason,omitempty"`
	Domains   []AndroidDomainResult `json:"domains"`
}

type AndroidCounts struct {
	ConfirmedDefects int `json:"confirmed_defects"`
	PendingRisks     int `json:"pending_risks"`
	FilteredOut      int `json:"filtered_out"`
	CompletedDomains int `json:"completed_domains"`
	TotalDomains     int `json:"total_domains"`
}

type AndroidReviewReport struct {
	Retractions      []AndroidRetraction `json:"retractions,omitempty"`
	Version          int                 `json:"version"`
	Enabled          bool                `json:"enabled"`
	Status           string              `json:"status"`
	CatalogVersion   string              `json:"catalog_version"`
	InputFingerprint string              `json:"input_fingerprint,omitempty"`
	Units            []AndroidUnitResult `json:"units"`
	PendingRisks     []AndroidFinding    `json:"pending_risks"`
	Counts           AndroidCounts       `json:"counts"`
	Limitations      []string            `json:"limitations"`
}

type AndroidDelegatedResult struct {
	SchemaVersion    int                 `json:"schema_version"`
	CatalogVersion   string              `json:"catalog_version"`
	InputFingerprint string              `json:"input_fingerprint"`
	Units            []AndroidUnitResult `json:"units"`
	Assessments      []AndroidAssessment `json:"assessments"`
}
