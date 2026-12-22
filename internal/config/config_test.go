package config

import (
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
)

func TestMySQLDSNAndSafeDisplayTarget(t *testing.T) {
	cfg := Config{
		DBHost:     "127.0.0.1",
		DBPort:     "3306",
		DBUser:     "gowa",
		DBPassword: "p@ss:word/with?chars",
		DBName:     "go_wa",
	}

	dsn := cfg.MySQLDSN()
	parsed, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatalf("FormatDSN produced unparseable DSN %q: %v", dsn, err)
	}
	if parsed.User != cfg.DBUser || parsed.Passwd != cfg.DBPassword || parsed.DBName != cfg.DBName {
		t.Fatalf("unexpected parsed DSN credentials/db: user=%q db=%q", parsed.User, parsed.DBName)
	}
	if !parsed.ParseTime || parsed.Collation != "utf8mb4_unicode_ci" {
		t.Fatalf("expected parseTime=true and utf8mb4_unicode_ci, got parseTime=%v collation=%q", parsed.ParseTime, parsed.Collation)
	}

	display := cfg.DBDisplayTarget()
	if strings.Contains(display, cfg.DBPassword) {
		t.Fatalf("DBDisplayTarget leaked password: %q", display)
	}
	if display != "mariadb://127.0.0.1:3306/go_wa" {
		t.Fatalf("unexpected display target: %q", display)
	}
}
