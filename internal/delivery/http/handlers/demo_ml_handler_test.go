package handlers

import (
	"strings"
	"testing"

	"Hospital-Referral-System/internal/infrastructure/ml"
)

func intPtr(i int) *int { return &i }

func TestDemoSeverityScoreRanksSickerPatientsHigher(t *testing.T) {
	stable := ml.ScoreRequest{
		Vitals:       ml.VitalsPayload{BPSystolic: 122, BPDiastolic: 78, HeartRate: 76, SpO2: 98, Temperature: 36.8},
		ClinicalText: ml.ClinicalTextPayload{ConditionAtReferral: "stable", ChiefComplaint: "Knee pain"},
	}
	critical := ml.ScoreRequest{
		Vitals: ml.VitalsPayload{BPSystolic: 84, BPDiastolic: 50, HeartRate: 134, SpO2: 86, Temperature: 38.9,
			RespiratoryRate: intPtr(30), GCSScore: intPtr(9)},
		ClinicalText: ml.ClinicalTextPayload{ConditionAtReferral: "critical", ChiefComplaint: "Collapse"},
	}

	low, lowReasons := DemoSeverityScore(stable)
	high, highReasons := DemoSeverityScore(critical)

	if !(low < 34 && demoTier(low) == "Routine") {
		t.Fatalf("stable patient should be Routine, got %.1f (%s)", low, demoTier(low))
	}
	if !(high >= 67 && high <= 99 && demoTier(high) == "Critical") {
		t.Fatalf("critical patient should be Critical and capped at 99, got %.1f", high)
	}
	for _, r := range [][]string{lowReasons, highReasons} {
		if !strings.HasPrefix(r[0], "Sample score") {
			t.Fatalf("first explanation must say the score is a sample, got %q", r[0])
		}
	}
	if len(highReasons) != 4 {
		t.Fatalf("expected the sample note plus the top 3 factors, got %v", highReasons)
	}
}
