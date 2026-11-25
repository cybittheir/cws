package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	App          AppConfig          `json:"app"`
	Server       ServerConfig       `json:"server"`
	Database     DatabaseConfig     `json:"database"`
	Paths        PathsConfig        `json:"paths"`
	Security     SecurityConfig     `json:"security"`
	Bootstrap    BootstrapConfig    `json:"bootstrap"`
	Integrations IntegrationsConfig `json:"integrations"`
}

type AppConfig struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type ServerConfig struct {
	Address string `json:"address"`
	BaseURL string `json:"base_url"`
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
	CookieSecure      bool `json:"cookie_secure"`
	SessionTTLSeconds int  `json:"session_ttl_seconds"`
}

type BootstrapConfig struct {
	SeedDemoData bool `json:"seed_demo_data"`
}

type IntegrationsConfig struct {
	MattermostBaseURL string `json:"mattermost_base_url"`
}

func Defaults() Config {
	var c Config
	c.App = AppConfig{Name: "Corporate Workspace", Version: "0.2.2.1"}
	c.Server = ServerConfig{Address: ":8080", BaseURL: "http://localhost:8080"}
	c.Database.Driver = "sqlite"
	c.Database.SQLite.Path = "data/corporate-workspace.db"
	c.Paths = PathsConfig{Data: "data", Logs: "logs", Backups: "backups", Uploads: "uploads"}
	c.Security.SessionTTLSeconds = 28800
	c.Bootstrap.SeedDemoData = false
	c.Integrations = IntegrationsConfig{MattermostBaseURL: ""}
	return c
}

func LoadOrCreate(p string) (Config, bool, error) {
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		return Config{}, false, err
	}

	b, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		c := Defaults()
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
	if c.Server.BaseURL == "" {
		c.Server.BaseURL = d.Server.BaseURL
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
