package main

// postgresEnums lists every Postgres enum type the entities use, with all of its values.
// ensureEnums creates missing types and adds missing values, so a fresh database can be built
// with `go run ./cmd/migrate` alone. Keep this in step with the constants in internal/domain/entity.
var postgresEnums = []struct {
	Name   string
	Values []string
}{
	{"diagnosiscertainty", []string{"CONFIRMED", "SUSPECTED", "SYMPTOM_ONLY"}},
	{"arrivalstatus", []string{"EXPECTED", "ARRIVED", "ADMITTED", "MISSED"}},
	{"deliverystatus", []string{"QUEUED", "SENT", "DELIVERED", "FAILED", "RESEND", "CANCELLED", "MANUAL_REQUIRED"}},
	{"accesstype", []string{"TREATING_DOCTOR", "CONSULTED_DOCTOR"}},
	{"missreason", []string{"PATIENT_NO_SHOW", "PATIENT_CONTACTED_RESCHEDULE", "HOSPITAL_CANCELLED", "HOSPITAL_CAPACITY_ISSUE"}},
	{"triagestatus", []string{"AUTO_SCORED", "REVIEWED", "OVERRIDDEN"}},
	{"queuestatus", []string{"WAITING", "SCHEDULED", "ARRIVED", "MISSED", "CANCELLED"}}, // no Go type; kept from schema_update_v2.sql
	{"notificationtype", []string{"ACCEPTANCE", "SCHEDULING", "REMINDER", "RESCHEDULE", "MISSED", "MISSED_RESCHEDULE"}},
	{"referralstatus", []string{"DRAFT", "SUBMITTED", "UNDER_LIAISON_REVIEW", "FORWARDED", "UNDER_SPECIALIST_REVIEW", "ACCEPTED", "SCHEDULED", "COMPLETED", "NEED_REVISION", "CANCELLED", "REJECTED_BY_LIAISON", "REJECTED_BY_SPECIALIST", "REDIRECTED", "REJECTED_AFTER_SEND", "DECEASED"}},
	{"actiontype", []string{"CREATE_REFERRAL", "APPROVE_REFERRAL", "REJECT_REFERRAL", "ACCEPT_REFERRAL", "REDIRECT_REFERRAL", "OVERRIDE_ML_SCORE", "VIEW_PATIENT_DATA", "LOGIN", "LOGOUT", "EXPORT_DATA", "MANAGE_USERS", "ASSIGN_ROLES", "MANAGE_CAPACITY", "VIEW_AUDIT_LOG", "RESET_MFA", "MANAGE_HOSPITALS", "MANAGE_DEPTS", "API_CALL", "OVERRIDE_QUEUE", "GENERATE_REPORTS", "UPDATE_PATIENT_STATUS", "CANCEL_REFERRAL", "UPDATE_SYSTEM_CONFIG", "CONFIRM_ARRIVAL", "ASSIGN_DOCTOR", "WALK_IN_REGISTERED", "MARK_MISSED", "ADD_CLINICAL_UPDATE", "RECORD_OUTCOME", "BATCH_SCHEDULE_RUN", "MANUAL_EMERGENCY_SCHEDULE", "DAILY_WEIGHT_UPDATE", "UNASSIGN_DOCTOR", "GRANT_CONSULT_ACCESS", "REVOKE_CONSULT_ACCESS", "MANAGE_CHAT"}},
}
