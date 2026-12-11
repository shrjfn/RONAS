// Package vetting derives therapist review status. Approval is deterministic.
package vetting

import "errors"

// Steps run in order. A later step is actionable only after every earlier one passed.
var Steps = []string{"credentials", "culturalReview", "trialSessions"}

const (
	StepPending = "pending"
	StepPassed  = "passed"
	StepFailed  = "failed"

	StatusPending  = "pending"
	StatusInReview = "in_review"
	StatusApproved = "approved"
	StatusRejected = "rejected"
)

// StepStatuses maps each vetting step to pending, passed, or failed.
type StepStatuses struct {
	Credentials    string
	CulturalReview string
	TrialSessions  string
}

func (s StepStatuses) get(step string) string {
	switch step {
	case "credentials":
		return s.Credentials
	case "culturalReview":
		return s.CulturalReview
	case "trialSessions":
		return s.TrialSessions
	default:
		return ""
	}
}

// DeriveOverallStatus: any failure rejects; all passed approves; any progress
// means in review; untouched means pending.
func DeriveOverallStatus(steps StepStatuses) string {
	values := make([]string, len(Steps))
	for i, step := range Steps {
		values[i] = steps.get(step)
	}
	for _, v := range values {
		if v == StepFailed {
			return StatusRejected
		}
	}
	allPassed := true
	for _, v := range values {
		if v != StepPassed {
			allPassed = false
			break
		}
	}
	if allPassed {
		return StatusApproved
	}
	for _, v := range values {
		if v != StepPending {
			return StatusInReview
		}
	}
	return StatusPending
}

// IsStepActionable reports whether every earlier step has passed.
func IsStepActionable(steps StepStatuses, step string) bool {
	index := -1
	for i, name := range Steps {
		if name == step {
			index = i
			break
		}
	}
	if index < 0 {
		return false
	}
	for _, earlier := range Steps[:index] {
		if steps.get(earlier) != StepPassed {
			return false
		}
	}
	return true
}

// Errors of the approval rules (audit G-10).
var (
	// ErrDocumentsRequired: credentials cannot pass without a licence document.
	ErrDocumentsRequired = errors.New("documents_required")
	// ErrSecondReviewer: the decision that approves a therapist must come from
	// a different reviewer than the one who passed the credentials.
	ErrSecondReviewer = errors.New("second_reviewer_required")
)

// Decision is one reviewer's step outcome, with what the rules need to know.
type Decision struct {
	Step    string
	Outcome string
	// Actor is the reviewer making this decision.
	Actor string
	// HasLicense reports whether a licence document is on file.
	HasLicense bool
	// CredentialsPassedBy is who last passed the credentials step; empty when
	// no pass is on record (for example, a profile approved before history).
	CredentialsPassedBy string
}

// CheckDecision applies the approval rules to a decision on the current steps.
// Passing credentials needs a licence document. A decision that would approve
// the therapist needs a recorded credentials pass by someone else: no one
// approves a therapist alone.
func CheckDecision(before StepStatuses, d Decision) error {
	if d.Step == "credentials" && d.Outcome == StepPassed && !d.HasLicense {
		return ErrDocumentsRequired
	}
	after := Apply(before, d.Step, d.Outcome)
	if DeriveOverallStatus(after) != StatusApproved {
		return nil
	}
	credentialsBy := d.CredentialsPassedBy
	if d.Step == "credentials" {
		credentialsBy = d.Actor
	}
	if credentialsBy == "" || credentialsBy == d.Actor {
		return ErrSecondReviewer
	}
	return nil
}

// Apply sets one step and, when the outcome is not passed, sends every later
// step back to pending.
func Apply(steps StepStatuses, step, outcome string) StepStatuses {
	switch step {
	case "credentials":
		steps.Credentials = outcome
		if outcome != StepPassed {
			steps.CulturalReview = StepPending
			steps.TrialSessions = StepPending
		}
	case "culturalReview":
		steps.CulturalReview = outcome
		if outcome != StepPassed {
			steps.TrialSessions = StepPending
		}
	case "trialSessions":
		steps.TrialSessions = outcome
	}
	return steps
}
