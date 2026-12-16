package config

import (
	"os"
	"path/filepath"
	"time"

	"github.com/joho/godotenv"
)

// Config menampung semua konfigurasi environment aplikasi
type Config struct {
	AppName string
	AppEnv  string
	AppPort string

	DBDriver   string // Driver database ("postgres")
	DBName     string // Nama database PostgreSQL
	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBSSLMode  string

	// Konfigurasi JWT & Autentikasi
	JWTSecret          string
	JWTAccessDuration  time.Duration
	JWTRefreshDuration time.Duration

	// Konfigurasi Zona Waktu & Akuntansi
	AppTimezone                   string
	AccountingEnforceMakerChecker bool
}

// LoadConfig membaca environment variables dari .env (jika ada) dan OS env
func LoadConfig() *Config {
	// Cari .env di direktori kerja saat ini atau naik ke direktori induk (penting saat unit test berjalan di subfolder)
	dir, err := os.Getwd()
	if err == nil {
		for {
			envPath := filepath.Join(dir, ".env")
			if _, err := os.Stat(envPath); err == nil {
				_ = godotenv.Load(envPath)
				break
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}

	appEnv := getEnv("APP_ENV", "development")
	enforceMakerChecker := appEnv == "production"
	if val := os.Getenv("ACCOUNTING_ENFORCE_MAKER_CHECKER"); val != "" {
		enforceMakerChecker = val == "true" || val == "1"
	}

	return &Config{
		AppName:                       getEnv("APP_NAME", "HOSIM-GO"),
		AppEnv:                        appEnv,
		AppPort:                       getEnv("APP_PORT", "8080"),
		DBDriver:                      getEnv("DB_DRIVER", "postgres"),
		DBName:                        getEnv("DB_NAME", "hosim_go"),
		DBHost:                        getEnv("DB_HOST", "localhost"),
		DBPort:                        getEnv("DB_PORT", "5432"),
		DBUser:                        getEnv("DB_USER", "postgres"),
		DBPassword:                    getEnv("DB_PASSWORD", "postgres"),
		DBSSLMode:                     getEnv("DB_SSLMODE", "disable"),
		JWTSecret:                     getEnv("JWT_SECRET", "hosim-secret-key-change-this-in-production-12345678"),
		JWTAccessDuration:             getEnvDuration("JWT_ACCESS_DURATION", 15*time.Minute),
		JWTRefreshDuration:            getEnvDuration("JWT_REFRESH_DURATION", 7*24*time.Hour),
		AppTimezone:                   getEnv("APP_TIMEZONE", "Asia/Jakarta"),
		AccountingEnforceMakerChecker: enforceMakerChecker,
	}
}

// BusinessLocation memuat *time.Location untuk zona waktu operasional dengan fallback WIB (UTC+7).
func BusinessLocation(tz string) *time.Location {
	if tz != "" {
		if loc, err := time.LoadLocation(tz); err == nil {
			return loc
		}
	}
	return time.FixedZone("WIB", 7*3600)
}

// IsProduction mengecek apakah aplikasi berjalan di environment produksi
func (c *Config) IsProduction() bool {
	return c.AppEnv == "production"
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	if val := os.Getenv(key); val != "" {
		if d, err := time.ParseDuration(val); err == nil {
			return d
		}
	}
	return fallback
}
