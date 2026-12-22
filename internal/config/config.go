package config

import (
	"bufio"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

const defaultGoogleScopes = "openid email profile https://www.googleapis.com/auth/contacts"

// Config holds application runtime configuration loaded from environment variables (and optional .env).
type Config struct {
	AppEnv       string
	AppAddr      string
	AppBaseURL   string
	ContactEmail string
	CookieSecure bool

	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string
	DBDSN      string

	SessionSecret      string
	TokenEncryptionKey string
	SessionTTL         time.Duration

	GoogleClientID     string
	GoogleClientSecret string
	GoogleRedirectURL  string
	GoogleScopes       []string

	BaileysBaseURL string
	BaileysAPIKey  string
}

// GoogleOAuthConfigured reports whether the required Google OAuth credentials are present.
func (c Config) GoogleOAuthConfigured() bool {
	return c.GoogleClientID != "" && c.GoogleClientSecret != ""
}

// MySQLDSN returns a properly escaped MariaDB/MySQL DSN with UTC timestamps and utf8mb4 support.
func (c Config) MySQLDSN() string {
	if c.DBDSN != "" {
		return c.DBDSN
	}
	mc := mysql.NewConfig()
	mc.User = c.DBUser
	mc.Passwd = c.DBPassword
	mc.Net = "tcp"
	mc.Addr = c.DBHost + ":" + c.DBPort
	mc.DBName = c.DBName
	mc.ParseTime = true
	mc.Loc = time.UTC
	mc.Collation = "utf8mb4_unicode_ci"
	mc.Timeout = 5 * time.Second
	mc.ReadTimeout = 10 * time.Second
	mc.WriteTimeout = 10 * time.Second
	mc.Params = map[string]string{
		"charset":   "utf8mb4",
		"time_zone": "'+00:00'",
	}
	return mc.FormatDSN()
}

// DBDisplayTarget returns a safe, password-free description of the database target for logs and UI.
func (c Config) DBDisplayTarget() string {
	if c.DBDSN != "" {
		if parsed, err := mysql.ParseDSN(c.DBDSN); err == nil {
			return fmt.Sprintf("mariadb://%s/%s", parsed.Addr, parsed.DBName)
		}
		return "mariadb (custom DB_DSN)"
	}
	return fmt.Sprintf("mariadb://%s:%s/%s", c.DBHost, c.DBPort, c.DBName)
}

// Load reads an optional .env file (without overriding existing OS env vars) and populates Config.
func Load(envFile string) (Config, error) {
	if envFile != "" {
		if err := loadDotEnv(envFile); err != nil {
			return Config{}, err
		}
	}

	baseURL := strings.TrimRight(getEnv("APP_BASE_URL", "http://localhost:8080"), "/")
	redirectURL := getEnv("GOOGLE_REDIRECT_URL", baseURL+"/auth/google/callback")
	scopesRaw := getEnv("GOOGLE_SCOPES", defaultGoogleScopes)

	cfg := Config{
		AppEnv:             getEnv("APP_ENV", "development"),
		AppAddr:            getEnv("APP_ADDR", ":8080"),
		AppBaseURL:         baseURL,
		ContactEmail:       strings.TrimSpace(os.Getenv("APP_CONTACT_EMAIL")),
		CookieSecure:       getEnvBool("COOKIE_SECURE", strings.HasPrefix(baseURL, "https://")),
		DBHost:             getEnv("DB_HOST", "127.0.0.1"),
		DBPort:             getEnv("DB_PORT", "3306"),
		DBUser:             getEnv("DB_USER", "root"),
		DBPassword:         os.Getenv("DB_PASSWORD"),
		DBName:             getEnv("DB_NAME", "go_wa"),
		DBDSN:              strings.TrimSpace(os.Getenv("DB_DSN")),
		SessionSecret:      os.Getenv("SESSION_SECRET"),
		TokenEncryptionKey: os.Getenv("TOKEN_ENCRYPTION_KEY"),
		SessionTTL:         7 * 24 * time.Hour,
		GoogleClientID:     strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_ID")),
		GoogleClientSecret: strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_SECRET")),
		GoogleRedirectURL:  redirectURL,
		GoogleScopes:       splitScopes(scopesRaw),
		BaileysBaseURL:     strings.TrimRight(getEnv("BAILEYS_BASE_URL", "http://localhost:3001"), "/"),
		BaileysAPIKey:      strings.TrimSpace(os.Getenv("BAILEYS_API_KEY")),
	}

	if cfg.SessionSecret == "" || cfg.SessionSecret == "change-me-to-a-long-random-secret" {
		if cfg.AppEnv == "production" {
			return Config{}, fmt.Errorf("SESSION_SECRET must be set to a strong random value in production")
		}
		ephemeral, err := randomSecret(32)
		if err != nil {
			return Config{}, fmt.Errorf("generate ephemeral session secret: %w", err)
		}
		cfg.SessionSecret = ephemeral
		slog.Warn("SESSION_SECRET is not configured; using an ephemeral key (sessions and stored Google tokens will require re-login after restart)")
	}

	if cfg.TokenEncryptionKey == "" {
		cfg.TokenEncryptionKey = cfg.SessionSecret
	}

	return cfg, nil
}

func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("open env file %s: %w", path, err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			return fmt.Errorf("invalid line %d in %s: missing '='", lineNum, path)
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		if key == "" {
			continue
		}
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, val)
		}
	}
	return scanner.Err()
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

func splitScopes(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ' ' || r == ',' || r == '\t' || r == '\n'
	})
	seen := make(map[string]struct{}, len(fields))
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if f == "" {
			continue
		}
		if _, ok := seen[f]; ok {
			continue
		}
		seen[f] = struct{}{}
		out = append(out, f)
	}
	if len(out) == 0 {
		return []string{"openid", "email", "profile"}
	}
	return out
}

func randomSecret(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
