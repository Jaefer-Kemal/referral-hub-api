package usecase

import (
	"testing"

	"Hospital-Referral-System/internal/domain/entity"
)

func TestShouldScoreReferral(t *testing.T) {
	u := &mlUseCase{}
	cases := []struct {
		name   string
		status entity.ReferralStatus
		ml     string
		force  bool
		want   bool
	}{
		{"freshly submitted", entity.StatusSubmitted, entity.MLStatusPending, false, true},
		{"liaison opened it before the scorer ran", entity.StatusUnderLiaisonReview, entity.MLStatusPending, false, true},
		{"forwarded, still pending", entity.StatusForwarded, entity.MLStatusPending, false, true},
		{"already scored", entity.StatusUnderLiaisonReview, entity.MLStatusSuccess, false, false},
		{"draft is never scored", entity.StatusDraft, entity.MLStatusPending, false, false},
		{"accepted is not rescored", entity.StatusAccepted, entity.MLStatusPending, false, false},
		{"failed and scorable", entity.StatusForwarded, entity.MLStatusFailed, false, true},
		{"forced rerun", entity.StatusAccepted, entity.MLStatusSuccess, true, true},
	}
	for _, c := range cases {
		ref := &entity.Referral{Status: c.status, MLStatus: c.ml}
		if got := u.shouldScoreReferral(ref, c.force); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
