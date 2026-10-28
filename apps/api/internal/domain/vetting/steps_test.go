// Translated from src/features/vetting/steps.test.ts
package vetting_test

import (
	"reflect"
	"testing"

	"github.com/ronas/api/internal/domain/vetting"
)

func allPending() vetting.StepStatuses {
	return vetting.StepStatuses{
		Credentials:    vetting.StepPending,
		CulturalReview: vetting.StepPending,
		TrialSessions:  vetting.StepPending,
	}
}

func TestVettingStepOrder(t *testing.T) {
	want := []string{"credentials", "culturalReview", "trialSessions"}
	if !reflect.DeepEqual(vetting.Steps, want) {
		t.Fatalf("%v", vetting.Steps)
	}
}

func TestDeriveOverallStatus(t *testing.T) {
	t.Run("is pending when nothing reviewed", func(t *testing.T) {
		if vetting.DeriveOverallStatus(allPending()) != "pending" {
			t.Fatal("pending")
		}
	})

	t.Run("is in_review once any step passed", func(t *testing.T) {
		steps := allPending()
		steps.Credentials = "passed"
		if vetting.DeriveOverallStatus(steps) != "in_review" {
			t.Fatal("in_review")
		}
	})

	t.Run("is approved only when all steps passed", func(t *testing.T) {
		steps := vetting.StepStatuses{Credentials: "passed", CulturalReview: "passed", TrialSessions: "passed"}
		if vetting.DeriveOverallStatus(steps) != "approved" {
			t.Fatal("approved")
		}
	})

	t.Run("is rejected on any failure, even with passes", func(t *testing.T) {
		steps := vetting.StepStatuses{Credentials: "passed", CulturalReview: "failed", TrialSessions: "pending"}
		if vetting.DeriveOverallStatus(steps) != "rejected" {
			t.Fatal("rejected")
		}
	})
}

func TestIsStepActionable(t *testing.T) {
	t.Run("first step is always actionable", func(t *testing.T) {
		if !vetting.IsStepActionable(allPending(), "credentials") {
			t.Fatal("credentials")
		}
	})

	t.Run("later steps require all prior passes", func(t *testing.T) {
		steps := allPending()
		steps.Credentials = "passed"
		if !vetting.IsStepActionable(steps, "culturalReview") {
			t.Fatal("cultural")
		}
		if vetting.IsStepActionable(steps, "trialSessions") {
			t.Fatal("trial")
		}
	})
}
