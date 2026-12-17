package integration

import "testing"

// TestPhase5 shares one Postgres across the subtests. Each subtest that needs
// a controlled therapist set empties the product tables first.
func TestPhase5(t *testing.T) {
	e := newEnv(t)
	cases := []struct {
		name string
		run  func(*testing.T, *env)
	}{
		{"route gates", testRouteGates},
		{"me", testMe},
		{"intake validation", testIntakeValidation},
		{"intake encryption round trip", testIntakeEncryptionRoundTrip},
		{"intake reads node fixture", testIntakeReadsNodeFixture},
		{"intake note is owner only", testIntakeNoteIsOwnerOnly},
		{"crisis flag on intake", testCrisisFlagOnIntake},
		{"update profile", testUpdateProfile},
		{"update preferences", testUpdatePreferences},
		{"intro offer", testIntroOffer},
		{"therapist profile", testTherapistProfile},
		{"therapist profile update resets vetting", testTherapistProfileUpdateResetsVetting},
		{"admin vetting queue", testAdminVettingQueue},
		{"admin overview", testAdminOverview},
		{"set vetting step", testSetVettingStep},
		{"set vetting step concurrent writes", testSetVettingStepConcurrentWrites},
		{"matches need a profile", testMatchesNeedsAProfile},
		{"match filtering", testMatchFiltering},
		{"matches empty is a list", testMatchesEmptyIsAList},
		{"match others", testMatchOthers},
		{"intro mode", testIntroMode},
		{"model reorder", testModelReorder},
		{"selection", testSelection},
		{"selection requires approval at the moment", testSelectionRequiresApprovalAtTheMoment},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e.t = t
			tc.run(t, e)
		})
	}
	e.t = t
}
