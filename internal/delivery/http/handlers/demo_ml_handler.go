package handlers

import (
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"Hospital-Referral-System/internal/infrastructure/ml"
)

// DemoModelVersion marks scores made by the demo stand-in, so the front end can
// label them as samples. Real scores carry the ML service's own model version.
const DemoModelVersion = "demo-sample-1"

// DemoMLHandler stands in for the Python scoring service on the public demo,
// where the real model (Bio_ClinicalBERT + XGBoost, about 2 GB of memory) isn't running.
// It answers the same /health, /score and /feedback calls with a simple rule-based
// score built from the vitals and the doctor's condition label, so the real
// scoring flow (submit, background scoring, acceptance gate) still runs end to end.
// Mounted only when DEMO_SAMPLE_SCORES=true.
type DemoMLHandler struct{}

func NewDemoMLHandler() *DemoMLHandler { return &DemoMLHandler{} }

func (h *DemoMLHandler) Health(c *gin.Context) {
	c.JSON(http.StatusOK, ml.HealthResponse{Status: "ok", ModelsLoaded: true, ModelVersion: DemoModelVersion})
}

func (h *DemoMLHandler) Feedback(c *gin.Context) {
	var req ml.FeedbackRequest
	_ = c.ShouldBindJSON(&req)
	c.JSON(http.StatusOK, ml.FeedbackResponse{
		Status:        "ok",
		PredictionID:  req.PredictionID,
		WasOverridden: req.WasOverridden,
		Message:       "Demo: feedback is not used for training.",
	})
}

func (h *DemoMLHandler) Score(c *gin.Context) {
	start := time.Now()
	var req ml.ScoreRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "invalid scoring request"})
		return
	}
	score, reasons := DemoSeverityScore(req)
	c.JSON(http.StatusOK, ml.ScoreResponse{
		PredictionID:     "demo-" + uuid.NewString(),
		SeverityScore:    score,
		SeverityTier:     demoTier(score),
		Explanations:     reasons,
		ModelVersion:     DemoModelVersion,
		ProcessingTimeMs: float64(time.Since(start).Microseconds()) / 1000,
	})
}

type demoFactor struct {
	label  string
	points float64
}

// DemoSeverityScore turns vitals and the condition label into a 0-100 score.
// It follows the same idea as early-warning scores (NEWS2): each vital that is
// out of range adds points. It is a stand-in for the demo, not a clinical tool.
func DemoSeverityScore(req ml.ScoreRequest) (float64, []string) {
	v := req.Vitals
	var factors []demoFactor
	add := func(label string, pts float64) {
		if pts != 0 {
			factors = append(factors, demoFactor{label, pts})
		}
	}

	switch {
	case v.SpO2 > 0 && v.SpO2 < 88:
		add("Very low oxygen saturation", 22)
	case v.SpO2 > 0 && v.SpO2 < 92:
		add("Low oxygen saturation", 14)
	case v.SpO2 > 0 && v.SpO2 < 95:
		add("Slightly low oxygen saturation", 6)
	}
	switch {
	case v.HeartRate >= 131 || (v.HeartRate > 0 && v.HeartRate <= 40):
		add("Heart rate far outside the normal range", 16)
	case v.HeartRate >= 111 || (v.HeartRate > 0 && v.HeartRate <= 50):
		add("Elevated heart rate", 10)
	case v.HeartRate >= 91:
		add("Slightly raised heart rate", 4)
	}
	switch {
	case v.BPSystolic > 0 && v.BPSystolic <= 90:
		add("Low systolic blood pressure", 18)
	case v.BPSystolic >= 180:
		add("Very high systolic blood pressure", 14)
	case v.BPSystolic > 0 && v.BPSystolic <= 100:
		add("Borderline low systolic blood pressure", 8)
	case v.BPSystolic >= 160:
		add("High systolic blood pressure", 6)
	}
	switch {
	case v.Temperature >= 39.1 || (v.Temperature > 0 && v.Temperature <= 35):
		add("Abnormal body temperature", 8)
	case v.Temperature >= 38.1:
		add("Fever", 4)
	}
	if rr := v.RespiratoryRate; rr != nil {
		switch {
		case *rr >= 25 || *rr <= 8:
			add("Breathing rate far outside the normal range", 12)
		case *rr >= 21:
			add("Fast breathing", 6)
		}
	}
	if gcs := v.GCSScore; gcs != nil {
		switch {
		case *gcs <= 8:
			add("Reduced consciousness (GCS 8 or below)", 22)
		case *gcs <= 12:
			add("Reduced consciousness", 12)
		case *gcs < 15:
			add("Mildly reduced consciousness", 5)
		}
	}
	switch strings.ToLower(strings.TrimSpace(req.ClinicalText.ConditionAtReferral)) {
	case "critical":
		add("Doctor marked the condition as critical", 26)
	case "unstable":
		add("Doctor marked the condition as unstable", 18)
	case "urgent":
		add("Doctor marked the condition as urgent", 12)
	case "stable":
		add("Doctor marked the condition as stable", -4)
	}

	score := 15.0
	for _, f := range factors {
		score += f.points
	}
	score = math.Round(math.Max(1, math.Min(99, score))*10) / 10

	sort.SliceStable(factors, func(i, j int) bool { return math.Abs(factors[i].points) > math.Abs(factors[j].points) })
	reasons := []string{"Sample score: the AI scoring service isn't running in this demo."}
	for i, f := range factors {
		if i == 3 {
			break
		}
		reasons = append(reasons, fmt.Sprintf("%s (%+.0f pts)", f.label, f.points))
	}
	if len(factors) == 0 {
		reasons = append(reasons, "Vitals within normal ranges")
	}
	return score, reasons
}

// demoTier uses the same cut-offs as the Python service.
func demoTier(score float64) string {
	switch {
	case score >= 67:
		return "Critical"
	case score >= 34:
		return "Urgent"
	default:
		return "Routine"
	}
}
