package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"corporate-workspace/internal/version"
)

type Config struct {
	App          AppConfig          `json:"app"`
	Server       ServerConfig       `json:"server"`
	Database     DatabaseConfig     `json:"database"`
	Paths        PathsConfig        `json:"paths"`
	Security     SecurityConfig     `json:"security"`
	Calendar     CalendarConfig     `json:"calendar"`
	Bootstrap    BootstrapConfig    `json:"bootstrap"`
	Integrations IntegrationsConfig `json:"integrations"`
}

type AppConfig struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type ServerConfig struct {
	Address    string   `json:"address"`
	PublicPort int      `json:"public_port"`
	AdminHosts []string `json:"admin_hosts"`
}

type DatabaseConfig struct {
	Driver string `json:"driver"`
	SQLite struct {
		Path string `json:"path"`
	} `json:"sqlite"`
	Postgres struct {
		DSN string `json:"dsn"`
	} `json:"postgres"`
	MySQL struct {
		DSN string `json:"dsn"`
	} `json:"mysql"`
}

type PathsConfig struct {
	Data    string `json:"data"`
	Logs    string `json:"logs"`
	Backups string `json:"backups"`
	Uploads string `json:"uploads"`
}

type SecurityConfig struct {
	CookieSecure      bool   `json:"cookie_secure"`
	SessionTTLSeconds int    `json:"session_ttl_seconds"`
	SecretKey         string `json:"secret_key"`
}

// CalendarConfig sets defaults for companies that have not saved their own
// calendar settings. WeekStart accepts "monday" (default) or "sunday".
type CalendarConfig struct {
	WeekStart string `json:"week_start"`
}

// WeekStartValue converts the configured week start into 0 (Sunday) or
// 1 (Monday). Unknown values fall back to Monday.
func (c CalendarConfig) WeekStartValue() int {
	if strings.EqualFold(strings.TrimSpace(c.WeekStart), "sunday") {
		return 0
	}

	return 1
}

type BootstrapConfig struct {
	SeedDemoData bool `json:"seed_demo_data"`
}

type IntegrationsConfig struct {
	MattermostBaseURL string `json:"mattermost_base_url"`
}

func Defaults() Config {
	var c Config
	c.App = AppConfig{Name: "Corporate Workspace", Version: version.Version}
	c.Server = ServerConfig{Address: "", PublicPort: 8080, AdminHosts: []string{"localhost", "127.0.0.1", "::1"}}
	c.Database.Driver = "sqlite"
	c.Database.SQLite.Path = "data/corporate-workspace.db"
	c.Paths = PathsConfig{Data: "data", Logs: "logs", Backups: "backups", Uploads: "uploads"}
	c.Security.SessionTTLSeconds = 28800
	c.Calendar = CalendarConfig{WeekStart: "monday"}
	c.Bootstrap.SeedDemoData = false
	c.Integrations = IntegrationsConfig{MattermostBaseURL: ""}
	return c
}

// GenerateSecretKey returns 32 random bytes as 64 hex characters.
func GenerateSecretKey() (string, error) {
	raw := make([]byte, 32)

	if _, err := rand.Read(raw); err != nil {
		return "", err
	}

	return hex.EncodeToString(raw), nil
}

func LoadOrCreate(p string) (Config, bool, error) {
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		return Config{}, false, err
	}

	b, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		c := Defaults()
		key, keyErr := GenerateSecretKey()
		if keyErr != nil {
			return Config{}, false, keyErr
		}

		c.Security.SecretKey = key
		b, _ = json.MarshalIndent(c, "", "  ")
		if err = os.WriteFile(p, b, 0600); err != nil {
			return Config{}, false, err
		}
		return c, true, nil
	}
	if err != nil {
		return Config{}, false, err
	}

	var c Config
	if err = json.Unmarshal(b, &c); err != nil {
		return c, false, fmt.Errorf("parse config: %w", err)
	}

	d := Defaults()
	if c.App.Name == "" {
		c.App.Name = d.App.Name
	}
	if c.App.Version == "" {
		c.App.Version = d.App.Version
	}
	if c.Server.Address == "" {
		c.Server.Address = d.Server.Address
	}
	if c.Database.Driver == "" {
		c.Database.Driver = d.Database.Driver
	}
	if c.Database.SQLite.Path == "" {
		c.Database.SQLite.Path = d.Database.SQLite.Path
	}
	if c.Paths.Data == "" {
		c.Paths.Data = d.Paths.Data
	}
	if c.Paths.Logs == "" {
		c.Paths.Logs = d.Paths.Logs
	}
	if c.Paths.Backups == "" {
		c.Paths.Backups = d.Paths.Backups
	}
	if c.Paths.Uploads == "" {
		c.Paths.Uploads = d.Paths.Uploads
	}
	if c.Security.SessionTTLSeconds <= 0 {
		c.Security.SessionTTLSeconds = d.Security.SessionTTLSeconds
	}
	if c.Calendar.WeekStart == "" {
		c.Calendar.WeekStart = d.Calendar.WeekStart
	}

	if c.Security.SecretKey == "" {
		key, err := GenerateSecretKey()
		if err != nil {
			return Config{}, false, err
		}

		c.Security.SecretKey = key

		out, err := json.MarshalIndent(c, "", "  ")
		if err != nil {
			return Config{}, false, err
		}

		if err := os.WriteFile(p, out, 0600); err != nil {
			return Config{}, false, fmt.Errorf("save generated secret key: %w", err)
		}
	}

	return c, false, nil
}

func EnsureRuntimeDirectories(c Config) error {
	for _, x := range []string{c.Paths.Data, c.Paths.Logs, c.Paths.Backups, c.Paths.Uploads} {
		if err := os.MkdirAll(x, 0755); err != nil {
			return err
		}
	}
	return nil
}

func (c Config) MattermostEnabled() bool {
	return strings.TrimSpace(c.Integrations.MattermostBaseURL) != ""
}

// PublicBaseURL builds the externally visible address of a company host.
// The scheme follows cookie_secure; default ports are omitted.
func (c Config) PublicBaseURL(host string) string {
	scheme, defaultPort := "http", 80
	if c.Security.CookieSecure {
		scheme, defaultPort = "https", 443
	}

	if c.Server.PublicPort <= 0 || c.Server.PublicPort == defaultPort {
		return scheme + "://" + host
	}

	return scheme + "://" + host + ":" + strconv.Itoa(c.Server.PublicPort)
}

// IsAdminHost reports whether the hostname (without port) may serve the
// super admin panel. An empty list falls back to the loopback names.
func (c Config) IsAdminHost(hostname string) bool {
	hosts := c.Server.AdminHosts
	if len(hosts) == 0 {
		hosts = []string{"localhost", "127.0.0.1", "::1"}
	}

	hostname = strings.ToLower(strings.TrimSpace(hostname))

	for _, host := range hosts {
		if strings.ToLower(strings.TrimSpace(host)) == hostname {
			return true
		}
	}

	return false
}
