package config

import (
	"os"
	"strings"
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	Port                   string
	AdminToken             string
	StorageDriver          string // "firestore" or "memory"
	GCPProjectID           string
	GoogleCredentialsFile  string
	FirestoreDatabaseID    string
	AblyAPIKey             string
	CORSAllowedOrigins     []string
}

// Load reads configuration from environment variables with sensible local defaults.
func Load() Config {
	originsRaw := getEnv("CORS_ALLOWED_ORIGINS", "*")
	var origins []string
	for _, o := range strings.Split(originsRaw, ",") {
		if trimmed := strings.TrimSpace(o); trimmed != "" {
			origins = append(origins, trimmed)
		}
	}

	projectID := strings.TrimSpace(os.Getenv("GCP_PROJECT_ID"))
	if projectID == "" {
		projectID = strings.TrimSpace(os.Getenv("GOOGLE_CLOUD_PROJECT"))
	}

	return Config{
		Port:                  getEnv("PORT", "8080"),
		AdminToken:            getEnv("ADMIN_TOKEN", "dev-admin-secret-change-me"),
		StorageDriver:         strings.ToLower(getEnv("STORAGE_DRIVER", "memory")),
		GCPProjectID:          projectID,
		GoogleCredentialsFile: os.Getenv("GOOGLE_APPLICATION_CREDENTIALS"),
		FirestoreDatabaseID:   os.Getenv("FIRESTORE_DATABASE_ID"),
		AblyAPIKey:            os.Getenv("ABLY_API_KEY"),
		CORSAllowedOrigins:    origins,
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
