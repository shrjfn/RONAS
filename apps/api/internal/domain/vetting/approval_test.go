package vetting_test

import (
	"errors"
	"testing"

	"github.com/ronas/api/internal/domain/vetting"
)

func TestCheckDecision(t *testing.T) {
	pending := vetting.StepStatuses{Credentials: "pending", CulturalReview: "pending", TrialSessions: "pending"}
	twoPassed := vetting.StepStatuses{Credentials: "passed", CulturalReview: "passed", TrialSessions: "pending"}
	allPassed := vetting.StepStatuses{Credentials: "passed", CulturalReview: "passed", TrialSessions: "passed"}

	cases := []struct {
		name   string
		before vetting.StepStatuses
		d      vetting.Decision
		want   error
	}{
		{"credentials need a licence", pending, vetting.Decision{Step: "credentials", Outcome: "passed", Actor: "a"}, vetting.ErrDocumentsRequired},
		{"credentials with a licence", pending, vetting.Decision{Step: "credentials", Outcome: "passed", Actor: "a", HasLicense: true}, nil},
		{"failing credentials needs no licence", pending, vetting.Decision{Step: "credentials", Outcome: "failed", Actor: "a"}, nil},
		{"the approver passed credentials too", twoPassed, vetting.Decision{Step: "trialSessions", Outcome: "passed", Actor: "a", CredentialsPassedBy: "a"}, vetting.ErrSecondReviewer},
		{"no credentials pass on record", twoPassed, vetting.Decision{Step: "trialSessions", Outcome: "passed", Actor: "a"}, vetting.ErrSecondReviewer},
		{"a second reviewer approves", twoPassed, vetting.Decision{Step: "trialSessions", Outcome: "passed", Actor: "b", CredentialsPassedBy: "a"}, nil},
		{"failing the last step needs one reviewer", twoPassed, vetting.Decision{Step: "trialSessions", Outcome: "failed", Actor: "a", CredentialsPassedBy: "a"}, nil},
		{"re-passing credentials of an approved profile is an approval",
			allPassed, vetting.Decision{Step: "credentials", Outcome: "passed", Actor: "a", HasLicense: true, CredentialsPassedBy: "b"}, vetting.ErrSecondReviewer},
	}
	for _, c := range cases {
		if got := vetting.CheckDecision(c.before, c.d); !errors.Is(got, c.want) && got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
