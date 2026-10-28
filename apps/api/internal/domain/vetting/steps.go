// Package vetting derives therapist review status. Approval is deterministic.
package vetting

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
