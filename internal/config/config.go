package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	AppName       string
	AppEnv        string
	AppAddr       string
	JWTSecret     string
	CookieSecure  bool
	DBHost        string
	DBPort        string
	DBName        string
	DBUser        string
	DBPassword    string
	DBSSLMode     string
	DBMaxConns    int32
	AdminUsername string
	AdminPassword string
}

func Load() (Config, error) {
	// .env is optional in production. Search the current directory and parent
	// directories so `go run main.go` also works from cmd/server.
	loadDotEnvFromParents()

	maxConns, _ := strconv.Atoi(getEnv("DB_MAX_CONNS", "10"))
	c := Config{
		AppName:       getEnv("APP_NAME", "Ризетки-Кабеля-Интернейшонал"),
		AppEnv:        getEnv("APP_ENV", "production"),
		AppAddr:       getEnv("APP_ADDR", "127.0.0.1:8080"),
		JWTSecret:     strings.TrimSpace(os.Getenv("APP_JWT_SECRET")),
		CookieSecure:  getEnv("APP_COOKIE_SECURE", "false") == "true",
		DBHost:        strings.TrimSpace(os.Getenv("DB_HOST")),
		DBPort:        getEnv("DB_PORT", "5432"),
		DBName:        strings.TrimSpace(os.Getenv("DB_NAME")),
		DBUser:        strings.TrimSpace(os.Getenv("DB_USER")),
		DBPassword:    os.Getenv("DB_PASSWORD"),
		DBSSLMode:     getEnv("DB_SSLMODE", "require"),
		DBMaxConns:    int32(maxConns),
		AdminUsername: getEnv("ADMIN_USERNAME", "admin"),
		AdminPassword: os.Getenv("ADMIN_PASSWORD"),
	}

	if c.AppName == "" || c.AppAddr == "" {
		return Config{}, errors.New("APP_NAME и APP_ADDR должны быть заполнены")
	}
	if len(c.JWTSecret) < 32 {
		return Config{}, errors.New("APP_JWT_SECRET должен содержать не менее 32 символов")
	}
	if c.DBHost == "" || c.DBName == "" || c.DBUser == "" || c.DBPassword == "" {
		return Config{}, errors.New("заполните DB_HOST, DB_NAME, DB_USER и DB_PASSWORD в .env")
	}
	if _, err := strconv.Atoi(c.DBPort); err != nil {
		return Config{}, fmt.Errorf("неверный DB_PORT: %w", err)
	}
	if c.DBSSLMode != "disable" && c.DBSSLMode != "require" && c.DBSSLMode != "verify-ca" && c.DBSSLMode != "verify-full" {
		return Config{}, errors.New("DB_SSLMODE должен быть disable, require, verify-ca или verify-full")
	}
	if c.DBMaxConns <= 0 {
		c.DBMaxConns = 10
	}
	return c, nil
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}

func loadDotEnvFromParents() {
	dir, err := os.Getwd()
	if err != nil {
		_ = godotenv.Load()
		return
	}
	for depth := 0; depth < 4; depth++ {
		candidate := filepath.Join(dir, ".env")
		if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
			_ = godotenv.Load(candidate)
			return
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	_ = godotenv.Load()
}
