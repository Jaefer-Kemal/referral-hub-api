package main

import (
	"fmt"
	"log"
	"os"
	"strings"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"Hospital-Referral-System/config"
	"Hospital-Referral-System/internal/domain/entity"
)

func main() {
	cfg := config.LoadConfig()

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=%s TimeZone=Africa/Addis_Ababa",
			cfg.DB.Host, cfg.DB.User, cfg.DB.Password, cfg.DB.DB_Name, cfg.DB.Port, cfg.DB.SSLMode)
	}

	db, err := gorm.Open(postgres.New(postgres.Config{
		DSN:                  dsn,
		PreferSimpleProtocol: true,
	}), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	log.Println("Connected to database for migration...")

	// 1. Postgres enum types must exist (with every value) before the tables that use them.
	if err := ensureEnums(db); err != nil {
		log.Fatalf("Enum setup failed: %v", err)
	}

	// 2. AutoMigrate every entity. This creates missing tables and adds new columns and indexes.
	err = db.AutoMigrate(
		&entity.Hospital{},
		&entity.Department{},
		&entity.HospitalDepartment{},
		&entity.User{},
		&entity.Session{},
		&entity.Patient{},
		&entity.ICDCode{},
		&entity.Referral{},
		&entity.ReferralForm{},
		&entity.ReferralDiagnosis{},
		&entity.ReferralNetwork{},
		&entity.Vital{},
		&entity.ReferralEmergencyDetail{},
		&entity.ReferralStatusHistory{},
		&entity.StaffReplacementLog{},
		&entity.Attachment{},
		&entity.AuditLog{},
		&entity.MLPrediction{},
		&entity.Conversation{},
		&entity.ConversationParticipant{},
		&entity.ChatMessage{},
		&entity.SystemConfig{},
		&entity.DailySchedule{},
		&entity.CapacityOverride{},
		&entity.TriageQueue{},
		&entity.Notification{},
		&entity.InAppNotification{},
		&entity.ClinicalUpdate{},
		&entity.ReferralAccess{},
		&entity.ReferralOutcome{},
		&entity.ReferralRedirection{},
		&entity.JobCheckpoint{},
		&entity.SchedulerCheckpoint{},
	)
	if err != nil {
		log.Fatalf("AutoMigrate failed: %v", err)
	}
	log.Println("AutoMigrate completed.")

	// 3. Manual Column Renames / Data Fixes
	// If any specific renames were requested or identified, we handle them here.
	// For example, if 'middle_name' was previously 'mname', we would use:
	// db.Migrator().RenameColumn(&entity.User{}, "mname", "middle_name")

	// Ensure 'middle_name' has default empty string for existing records if not caught by AutoMigrate
	db.Model(&entity.User{}).Where("middle_name IS NULL").Update("middle_name", "")

	// Fix Referral statuses if they were renamed (e.g. DRAFT to something else)
	// Currently we use standard ENUM-like strings, so no logic needed unless they changed.

	log.Println("Dynamic column checks completed.")

	// 4. Ensure critical indexes for new filtering logic
	// AutoMigrate handles many GORM tags, but we can be explicit here for complex composite indexes.
	log.Println("Migration successful!")
}

// ensureEnums creates each enum type that is missing and adds any value the code uses
// that the database doesn't have yet. Safe to run on every deploy.
func ensureEnums(db *gorm.DB) error {
	for _, e := range postgresEnums {
		var exists bool
		if err := db.Raw("SELECT EXISTS (SELECT 1 FROM pg_type WHERE typname = ?)", e.Name).Scan(&exists).Error; err != nil {
			return err
		}
		if !exists {
			quoted := make([]string, len(e.Values))
			for i, v := range e.Values {
				quoted[i] = "'" + strings.ReplaceAll(v, "'", "''") + "'"
			}
			if err := db.Exec(fmt.Sprintf("CREATE TYPE %s AS ENUM (%s)", e.Name, strings.Join(quoted, ", "))).Error; err != nil {
				return fmt.Errorf("create type %s: %w", e.Name, err)
			}
			log.Printf("Created enum type %s", e.Name)
			continue
		}
		for _, v := range e.Values {
			// ADD VALUE cannot take a bind parameter; the values come from this file, not from users.
			stmt := fmt.Sprintf("ALTER TYPE %s ADD VALUE IF NOT EXISTS '%s'", e.Name, strings.ReplaceAll(v, "'", "''"))
			if err := db.Exec(stmt).Error; err != nil {
				return fmt.Errorf("add %s to %s: %w", v, e.Name, err)
			}
		}
	}
	return nil
}
