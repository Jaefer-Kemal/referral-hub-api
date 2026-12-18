// Command demoseed fills a demo deployment with sample referrals by playing each
// role through the real HTTP API: doctors create and submit, liaison officers
// review, specialists accept or reject, the department head batch-schedules and
// reception confirms arrivals. Every record, status change, audit entry and AI
// score is therefore produced by the application itself.
//
// Run it once against a freshly seeded server, before turning on DEMO_READ_ONLY:
//
//	BASE_URL=http://localhost:8081 SEED_USER_PASSWORD=... go run ./cmd/demoseed
//
// It refuses to run if the database already has referrals.
// All patients and cases are fictional.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// Hospitals, departments and staff created by internal/seeds.
const (
	hospTA    = "a1000000-0000-0000-0000-000000000001" // Tikur Anbessa Specialized Hospital
	hospSP    = "a2000000-0000-0000-0000-000000000002" // St. Paul's Hospital Millennium Medical College
	hospBL    = "a3000000-0000-0000-0000-000000000003" // Meskerem Comprehensive Specialized Hospital (".bl" accounts)
	hospY12   = "a9000000-0000-0000-0000-000000000009" // Yekatit 12 Hospital (secondary)
	hospAdama = "a4000000-0000-0000-0000-000000000004" // Adama Primary Hospital

	deptCardio = "b1000000-0000-0000-0000-000000000001"
	deptOrtho  = "b3000000-0000-0000-0000-000000000003"
	deptPeds   = "b5000000-0000-0000-0000-000000000005"
	deptIntMed = "b4000000-0000-0000-0000-000000000004"

	liaisonTA = "d1000000-0000-0000-0000-000000000002"
	cardioDoc = "d1000000-0000-0000-0000-000000000001" // doctor.ta works in cardiology, so reception can assign them as the treating doctor
)

type sender struct{ doctor, liaisonEmail, liaisonID, hospital string }

var (
	fromTA = sender{"doctor.ta@hospital.et", "liaison.ta@hospital.et", liaisonTA, hospTA}
	fromSP = sender{"doctor.sp@hospital.et", "liaison.sp@hospital.et", "", hospSP}
	fromBL = sender{"doctor.bl@hospital.et", "liaison.bl@hospital.et", "", hospBL}
	// The referral ladder: Adama Primary -> Yekatit 12 -> tertiary hospitals.
	fromAdama = sender{"doctor.adama@hospital.et", "liaison.adama@hospital.et", "d4000000-0000-0000-0000-000000000002", hospAdama}
	fromY12   = sender{"doctor.y12@hospital.et", "liaison.y12@hospital.et", "d9000000-0000-0000-0000-000000000002", hospY12}
)

type target struct{ hospital, dept, specialist, reception, head string }

var (
	toTACardio  = target{hospTA, deptCardio, "specialist.ta@hospital.et", "reception.ta@hospital.et", "depthead.ta@hospital.et"}
	toSPOrtho   = target{hospSP, deptOrtho, "specialist.sp@hospital.et", "reception.sp@hospital.et", "depthead.sp@hospital.et"}
	toBLPeds    = target{hospBL, deptPeds, "specialist.bl@hospital.et", "reception.bl@hospital.et", "depthead.bl@hospital.et"}
	toY12IntMed = target{hospY12, deptIntMed, "specialist.y12@hospital.et", "", ""}
)

type patient struct {
	First, Middle, Last, Sex, Phone, DOB, Region string
}

type vitals struct {
	Sys, Dia, HR int
	SpO2, Temp   float64
	RR, GCS      int
}

type demoCase struct {
	Key                                                       string
	From                                                      sender
	To                                                        target
	Patient                                                   patient
	Category                                                  string // ROUTINE, URGENT, EMERGENCY
	Condition                                                 string // stable, urgent, unstable, critical
	Summary, History, Exam, Investigations, Treatment, Reason string
	ICD                                                       string
	Vitals                                                    vitals
	Note                                                      string // reason shown when the liaison or specialist declines or asks for changes
}

type client struct {
	base, password string
	http           *http.Client
	tokens         map[string]string
}

type result struct {
	status int
	body   []byte
	json   map[string]any
}

func (c *client) do(method, path, email string, body any) (*result, error) {
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.base+path, rdr)
	req.Header.Set("Content-Type", "application/json")
	if email != "" {
		tok, err := c.token(email)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	return c.send(req)
}

func (c *client) send(req *http.Request) (*result, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	r := &result{status: resp.StatusCode, body: raw}
	_ = json.Unmarshal(raw, &r.json)
	return r, nil
}

func (c *client) token(email string) (string, error) {
	if t, ok := c.tokens[email]; ok {
		return t, nil
	}
	var r *result
	var err error
	for attempt := 0; attempt < 8; attempt++ {
		r, err = c.do("POST", "/api/v1/auth/login", "", map[string]string{"email": email, "password": c.password})
		if err != nil {
			return "", err
		}
		if r.status != http.StatusTooManyRequests {
			break
		}
		log.Printf("sign-in limit reached; waiting before signing in as %s", email)
		time.Sleep(15 * time.Second)
	}
	t, _ := r.json["access_token"].(string)
	if r.status != 200 || t == "" {
		return "", fmt.Errorf("sign-in failed for %s: %d %s", email, r.status, r.body)
	}
	c.tokens[email] = t
	return t, nil
}

// must runs a request and stops the program unless the status matches.
func (c *client) must(want int, method, path, email string, body any) *result {
	r, err := c.do(method, path, email, body)
	if err != nil {
		log.Fatalf("%s %s: %v", method, path, err)
	}
	if r.status != want {
		log.Fatalf("%s %s as %s: want %d, got %d: %s", method, path, email, want, r.status, r.body)
	}
	return r
}

func idFrom(r *result) string {
	for _, path := range [][]string{{"data", "id"}, {"data", "referral", "id"}, {"referral", "id"}, {"id"}} {
		var cur any = r.json
		for _, k := range path {
			m, ok := cur.(map[string]any)
			if !ok {
				cur = nil
				break
			}
			cur = m[k]
		}
		if s, ok := cur.(string); ok && s != "" {
			return s
		}
	}
	log.Fatalf("no id in response: %s", r.body)
	return ""
}

func (c *client) createPatient(doctor string, p patient, n int) string {
	dob, _ := time.Parse("2006-01-02", p.DOB)
	r := c.must(201, "POST", "/api/v1/patients", doctor, map[string]any{
		"first_name": p.First, "middle_name": p.Middle, "last_name": p.Last, "sex": p.Sex,
		"phone_number": p.Phone, "date_of_birth": dob, "home_region": p.Region,
		"national_id": fmt.Sprintf("DEMO-%04d", n),
	})
	return idFrom(r)
}

func (c *client) referralBody(k demoCase, patientID string) map[string]any {
	v := k.Vitals
	body := map[string]any{
		"patient_id": patientID, "sender_hospital_id": k.From.hospital,
		"target_hospital_id": k.To.hospital, "target_dept_id": k.To.dept,
		"clinical_summary": k.Summary, "patient_history": k.History,
		"physical_examination_findings": k.Exam, "investigation_results": k.Investigations,
		"treatment_given_before_referral": k.Treatment, "reason_of_referral": k.Reason,
		"reason_for_referral_category": k.Category, "condition_at_referral": k.Condition,
		"mode_of_transport": transportFor(k.Category),
		"diagnoses":         []map[string]any{{"icd_code": k.ICD, "is_primary": true, "diagnosis_certainty": "CONFIRMED"}},
		"vitals": map[string]any{"systolic_bp": v.Sys, "diastolic_bp": v.Dia, "heart_rate": v.HR,
			"sp_o2": v.SpO2, "temperature": v.Temp, "respiratory_rate": v.RR, "gcs_score": v.GCS},
	}
	if k.From.liaisonID != "" {
		body["liaison_officer_id"] = k.From.liaisonID
	}
	if k.Category == "EMERGENCY" {
		body["emergency_detail"] = map[string]any{"emergency_justification": k.Reason}
	}
	return body
}

func (c *client) createDraft(k demoCase, patientID string) string {
	body := c.referralBody(k, patientID)
	body["status"] = "DRAFT"
	raw, _ := json.Marshal(body)

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("referral", string(raw))
	_ = mw.Close()
	req, _ := http.NewRequest("POST", c.base+"/api/v1/doctor/referrals", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	tok, err := c.token(k.From.doctor)
	if err != nil {
		log.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	r, err := c.send(req)
	if err != nil || r.status != 201 {
		log.Fatalf("create referral %s: %v %d %s", k.Key, err, r.status, r.body)
	}
	return idFrom(r)
}

func (c *client) submit(k demoCase, refID, patientID string) {
	c.must(200, "PUT", "/api/v1/doctor/referrals/"+refID+"/submit", k.From.doctor, c.referralBody(k, patientID))
	c.waitForScore(k, refID)
}

// waitForScore gives the background scorer time to finish, as a person would,
// before the next step saves the referral again.
func (c *client) waitForScore(k demoCase, refID string) {
	for i := 0; i < 40; i++ {
		r := c.must(200, "GET", "/api/v1/doctor/referrals/"+refID, k.From.doctor, nil)
		if strings.Contains(string(r.body), `"ml_status":"SUCCESS"`) {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	log.Fatalf("%s: no AI score after 10 seconds. Is ML_SERVICE_BASE_URL pointing at /demo-ml with DEMO_SAMPLE_SCORES=true?", k.Key)
}

func (c *client) liaisonRead(k demoCase, id string) {
	c.must(200, "POST", "/api/v1/liaison/referrals/"+id+"/read", k.From.liaisonEmail, nil)
}

func (c *client) forward(k demoCase, id string) {
	c.liaisonRead(k, id)
	c.must(200, "PUT", "/api/v1/liaison/referrals/"+id+"/review-checklist", k.From.liaisonEmail, map[string]bool{
		"patient_identity_verified": true, "clinical_history_attached": true,
		"vitals_included": true, "attachments_included": true,
	})
	c.must(200, "POST", "/api/v1/liaison/referrals/"+id+"/forward", k.From.liaisonEmail, nil)
}

// accept waits for the background AI score, then accepts.
func (c *client) accept(k demoCase, id string) {
	// Opening it may already have happened (e.g. before an override); that is fine.
	if _, err := c.do("POST", "/api/v1/specialist/referrals/"+id+"/read", k.To.specialist, nil); err != nil {
		log.Fatal(err)
	}
	for i := 0; i < 30; i++ {
		r, err := c.do("POST", "/api/v1/specialist/referrals/"+id+"/accept", k.To.specialist, nil)
		if err != nil {
			log.Fatal(err)
		}
		if r.status == 200 {
			return
		}
		if !strings.Contains(strings.ToLower(string(r.body)), "ml") && !strings.Contains(strings.ToLower(string(r.body)), "severity") {
			log.Fatalf("accept %s: %d %s", k.Key, r.status, r.body)
		}
		time.Sleep(time.Second)
	}
	log.Fatalf("accept %s: the AI score never arrived. Is ML_SERVICE_BASE_URL pointing at /demo-ml with DEMO_SAMPLE_SCORES=true?", k.Key)
}

func main() {
	base := strings.TrimRight(os.Getenv("BASE_URL"), "/")
	if base == "" {
		base = "http://localhost:8081"
	}
	pw := os.Getenv("SEED_USER_PASSWORD")
	if pw == "" {
		pw = "password123"
	}
	c := &client{base: base, password: pw, http: &http.Client{Timeout: 5 * time.Minute}, tokens: map[string]string{}}

	// SEED_RESUME=waiting continues a run that stopped after the batch scheduling step:
	// it only adds the cases that wait in the queue, and the sample chats.
	resume := os.Getenv("SEED_RESUME") == "waiting"

	// Refuse to add a second copy.
	r := c.must(200, "GET", "/api/v1/system-admin/referrals?limit=1&page=1", "superadmin@moh.gov.et", nil)
	if strings.Contains(string(r.body), `"id"`) && !resume {
		log.Println("Referrals already exist; nothing to do.")
		return
	}

	ids := map[string]string{}
	pats := map[string]string{}
	start := func(n int, k demoCase, submit bool) string {
		pats[k.Key] = c.createPatient(k.From.doctor, k.Patient, n)
		id := c.createDraft(k, pats[k.Key])
		if submit {
			c.submit(k, id, pats[k.Key])
		}
		ids[k.Key] = id
		log.Printf("%-24s %s", k.Key, id)
		return id
	}

	for n, k := range cases {
		if resume {
			break
		}
		switch kind(k.Key) {
		case "draft":
			start(n, k, false)
		case "submitted":
			start(n, k, true)
		case "liaison-reviewing":
			c.liaisonRead(k, start(n, k, true))
		case "needs-revision":
			id := start(n, k, true)
			c.liaisonRead(k, id)
			c.must(200, "POST", "/api/v1/liaison/referrals/"+id+"/revise", k.From.liaisonEmail,
				map[string]string{"reason": noteOr(k, "Please attach the chest X-ray report and the latest weight.")})
		case "rejected-by-liaison":
			id := start(n, k, true)
			c.liaisonRead(k, id)
			c.must(200, "POST", "/api/v1/liaison/referrals/"+id+"/reject", k.From.liaisonEmail,
				map[string]string{"reason": noteOr(k, "Duplicate of a referral already sent for this patient last week.")})
		case "forwarded":
			c.forward(k, start(n, k, true))
		case "specialist-reviewing":
			id := start(n, k, true)
			c.forward(k, id)
			c.must(200, "POST", "/api/v1/specialist/referrals/"+id+"/read", k.To.specialist, nil)
		case "rejected-by-specialist":
			id := start(n, k, true)
			c.forward(k, id)
			c.must(200, "POST", "/api/v1/specialist/referrals/"+id+"/read", k.To.specialist, nil)
			c.must(200, "POST", "/api/v1/specialist/referrals/"+id+"/reject", k.To.specialist,
				map[string]string{"reason": noteOr(k, "Stable fracture; can be managed at the referring hospital with a follow-up in clinic.")})
		case "scheduled", "score-overridden":
			id := start(n, k, true)
			c.forward(k, id)
			if kind(k.Key) == "score-overridden" {
				c.must(200, "POST", "/api/v1/specialist/referrals/"+id+"/read", k.To.specialist, nil)
				// Let the sample score land, then show a specialist overriding it.
				time.Sleep(3 * time.Second)
				c.must(200, "POST", "/api/v1/specialist/referrals/"+id+"/ml-severity-override", k.To.specialist, map[string]any{
					"score": 78, "justification": "Syncope at rest with a known valve problem; the vitals alone understate the risk.",
				})
			}
			c.accept(k, id)
		case "completed", "arrived-today":
			id := start(n, k, true)
			c.forward(k, id)
			c.accept(k, id)
			c.must(200, "POST", "/api/v1/specialist/referrals/"+id+"/emergency-schedule", k.To.specialist, map[string]string{
				"appointment_date": time.Now().Format("2006-01-02"), "justification": "Critical presentation; seen the same day.",
			})
			// Reception endpoints take the referral id.
			c.must(200, "POST", "/api/v1/receptionist/referrals/"+id+"/arrive", k.To.reception, nil)
			c.must(200, "POST", "/api/v1/receptionist/referrals/"+id+"/assign-doctor", k.To.reception, map[string]string{"doctor_id": cardioDoc})
			if kind(k.Key) == "completed" {
				c.must(200, "POST", "/api/v1/referrals/"+id+"/clinical/updates", "doctor.ta@hospital.et", map[string]string{
					"update_reason": "CONDITION_CHANGE", "clinical_notes": "Primary PCI to the LAD done. Chest pain resolved, stable on the ward.",
				})
				c.must(200, "POST", "/api/v1/referrals/"+id+"/clinical/outcome", "doctor.ta@hospital.et", map[string]any{
					"outcome": "improved", "length_of_stay_days": 4, "was_referral_appropriate": true,
					"outcome_notes": "Discharged on dual antiplatelet therapy. Follow-up at the referring hospital in 2 weeks.",
				})
			}
		case "redirected":
			// Accepted at Tikur Anbessa, then sent on to Meskerem, which has a cardiology slot sooner.
			id := start(n, k, true)
			c.forward(k, id)
			c.accept(k, id)
			c.must(200, "POST", "/api/v1/specialist/referrals/"+id+"/redirect", k.To.specialist, map[string]any{
				"target_hospital_id": hospBL, "department_id": deptCardio,
				"reason": "Our echocardiography list is full for three weeks; Meskerem cardiology can see her this week.",
			})
		case "accepted-waiting":
			// Accepted after the batch run below, so it stays in the waiting queue.
		default:
			log.Fatalf("unknown case %s", k.Key)
		}
	}

	// Department heads book everything accepted so far.
	if !resume {
		// A realistic cardiology list: six routine visits a day, two overbooked, so the batch
		// books most accepted referrals over the coming days instead of leaving them waiting.
		c.must(200, "PUT", "/api/v1/department-head/daily-capacity", toTACardio.head,
			map[string]int{"standard_daily_limit": 6, "overbook_limit": 2})
		c.must(200, "POST", "/api/v1/department-head/schedule/batch", toTACardio.head, nil)
	}

	for n, k := range cases {
		if kind(k.Key) == "accepted-waiting" {
			id := start(n, k, true)
			c.forward(k, id)
			c.accept(k, id)
		}
	}
	seedChats(c, ids)
	log.Printf("Done: %d sample referrals.", len(ids))
}

// transportFor varies how patients travel, so the sample referrals do not all read "ambulance".
func transportFor(category string) string {
	switch category {
	case "EMERGENCY":
		return "AMBULANCE"
	case "URGENT":
		return "HOSPITAL_TRANSFER"
	default:
		return "PRIVATE"
	}
}

// kind strips a trailing "-2", "-3", ... so several cases can follow the same path.
func kind(key string) string {
	i := strings.LastIndex(key, "-")
	if i > 0 && i < len(key)-1 {
		if _, err := strconv.Atoi(key[i+1:]); err == nil {
			return key[:i]
		}
	}
	return key
}

func noteOr(k demoCase, fallback string) string {
	if k.Note != "" {
		return k.Note
	}
	return fallback
}

// Staff accounts (see internal/seeds) used for the sample conversations.
const (
	userDocTA       = "d1000000-0000-0000-0000-000000000001"
	userSpecTA      = "d1000000-0000-0000-0000-000000000003"
	userHeadTA      = "d1000000-0000-0000-0000-000000000005"
	userReceptionTA = "d1000000-0000-0000-0000-000000000004"
)

// seedChats adds a few short conversations so Messages is not empty. A failed message is only logged:
// the referral data above is what matters.
func seedChats(c *client, ids map[string]string) {
	say := func(from, to string, referralKey, text string) {
		body := map[string]any{"receiver_id": to, "content": text}
		if id, ok := ids[referralKey]; ok && referralKey != "" {
			body["referral_id"] = id
		}
		r, err := c.do("POST", "/api/v1/chat/messages", from, body)
		if err != nil || r.status >= 300 {
			log.Printf("chat message skipped (%s -> %s): %v %v", from, to, err, r)
		}
	}
	say("doctor.ta@hospital.et", liaisonTA, "forwarded-4", "Mr Mesfin's family is asking for an update. Has the referral to St. Paul's gone through?")
	say("liaison.ta@hospital.et", userDocTA, "forwarded-4", "Yes, I sent it this morning. The orthopaedic team will answer today; I will message you as soon as they do.")
	say("doctor.ta@hospital.et", liaisonTA, "needs-revision", "I have added the chest X-ray report and her latest weight. Please check again.")
	say("liaison.ta@hospital.et", userDocTA, "needs-revision", "Received, thank you. I will read it now and send it on if it is complete.")
	say("specialist.ta@hospital.et", userReceptionTA, "", "Mr Teshome has fainted twice this week. Please let me know the moment he arrives so I can see him first.")
	say("specialist.ta@hospital.et", userHeadTA, "", "The echo machine is booked until Thursday. Please keep the urgent slots open for new referrals.")
	say("depthead.ta@hospital.et", userSpecTA, "", "Agreed. I will keep two urgent slots a day until the machine is free.")
}
