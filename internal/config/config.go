// Package config loads the startup-only configuration for BugFlow.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/bcrypt"
	"gopkg.in/yaml.v3"
)

// Config is loaded once at startup. Changing it requires a restart and is
// intentionally read-only in the web UI.
type Config struct {
	Server struct {
		Listen string `yaml:"listen"`
	} `yaml:"server"`
	DataDir        string `yaml:"data_dir"`
	DatabasePath   string `yaml:"database_path"`
	ZentaoCredFile string `yaml:"zentao_cred_file"`
	PiBin          string `yaml:"pi_bin"`
	OmpBin         string `yaml:"omp_bin"`
	Admin          struct {
		Username     string `yaml:"username"`
		PasswordHash string `yaml:"password_hash"`
		PasswordFile string `yaml:"password_file"`
	} `yaml:"admin"`
	SessionSecret   string `yaml:"session_secret"`
	SessionTTLHours int    `yaml:"session_ttl_hours"`
	LogLevel        string `yaml:"log_level"`

	// Runtime-only derived values (not from YAML).
	ConfigPath   string `yaml:"-"`
	ResolvedPass string `yaml:"-"` // bcrypt hash actually used
}

// Default returns baseline startup defaults.
func Default() *Config {
	c := &Config{}
	c.Server.Listen = "0.0.0.0:8090"
	c.DataDir = "./data"
	c.ZentaoCredFile = "~/.config/bugflow/zentao_cred"
	c.PiBin = "pi"
	c.OmpBin = "omp"
	c.Admin.Username = "admin"
	c.SessionTTLHours = 168
	c.LogLevel = "info"
	return c
}

// Load reads YAML from path, applies env overrides and validates the result.
func Load(path string) (*Config, error) {
	c := Default()
	if path == "" {
		path = os.Getenv("BUGFLOW_CONFIG")
	}
	if path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read config %s: %w", path, err)
		}
		if err := yaml.Unmarshal(raw, c); err != nil {
			return nil, fmt.Errorf("parse config %s: %w", path, err)
		}
		c.ConfigPath = path
	}
	applyEnv(c)
	c.DataDir = expandHome(c.DataDir)
	c.ZentaoCredFile = expandHome(c.ZentaoCredFile)
	c.PiBin = expandHome(c.PiBin)
	c.OmpBin = expandHome(c.OmpBin)
	if c.Admin.PasswordFile != "" {
		pf := expandHome(c.Admin.PasswordFile)
		if !filepath.IsAbs(pf) && path != "" {
			pf = filepath.Join(filepath.Dir(path), pf)
		}
		c.Admin.PasswordFile = pf
	}
	if c.Server.Listen == "" {
		c.Server.Listen = "0.0.0.0:8090"
	}
	if c.DataDir == "" {
		c.DataDir = "./data"
	}
	if c.DatabasePath == "" {
		c.DatabasePath = filepath.Join(c.DataDir, "bugflow.db")
	} else {
		c.DatabasePath = expandHome(c.DatabasePath)
	}
	if c.SessionTTLHours <= 0 {
		c.SessionTTLHours = 168
	}
	if c.Admin.Username == "" {
		c.Admin.Username = "admin"
	}
	if err := c.resolveAdminPassword(); err != nil {
		return nil, err
	}
	if c.SessionSecret == "" {
		sec, err := loadOrCreateSecret(filepath.Join(c.DataDir, ".session_secret"))
		if err != nil {
			return nil, err
		}
		c.SessionSecret = sec
	}
	return c, nil
}

func applyEnv(c *Config) {
	set := func(dst *string, key string) {
		if v := os.Getenv(key); v != "" {
			*dst = v
		}
	}
	set(&c.Server.Listen, "BUGFLOW_LISTEN")
	set(&c.DataDir, "BUGFLOW_DATA_DIR")
	set(&c.DatabasePath, "BUGFLOW_DB_PATH")
	set(&c.ZentaoCredFile, "BUGFLOW_ZENTAO_CRED")
	set(&c.PiBin, "BUGFLOW_PI_BIN")
	set(&c.OmpBin, "BUGFLOW_OMP_BIN")
	set(&c.Admin.Username, "BUGFLOW_ADMIN_USER")
	set(&c.Admin.PasswordHash, "BUGFLOW_ADMIN_PASSWORD_HASH")
	if v := os.Getenv("BUGFLOW_ADMIN_PASSWORD_FILE"); v != "" {
		c.Admin.PasswordFile = v
	}
	set(&c.SessionSecret, "BUGFLOW_SESSION_SECRET")
	if v := os.Getenv("BUGFLOW_LOG_LEVEL"); v != "" {
		c.LogLevel = v
	}
}

func expandHome(p string) string {
	if p == "" {
		return p
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err == nil {
			if p == "~" {
				return home
			}
			return filepath.Join(home, p[2:])
		}
	}
	return p
}

func (c *Config) resolveAdminPassword() error {
	if c.Admin.PasswordHash != "" {
		if _, err := bcrypt.Cost([]byte(c.Admin.PasswordHash)); err != nil {
			return fmt.Errorf("admin.password_hash 不是合法的 bcrypt 散列: %w", err)
		}
		c.ResolvedPass = c.Admin.PasswordHash
		return nil
	}
	if c.Admin.PasswordFile == "" {
		return errors.New("必须配置 admin.password_hash 或 admin.password_file（或环境变量 BUGFLOW_ADMIN_PASSWORD_HASH / BUGFLOW_ADMIN_PASSWORD_FILE）")
	}
	st, err := os.Stat(c.Admin.PasswordFile)
	if err != nil {
		return fmt.Errorf("无法读取管理员密码文件: %w", err)
	}
	if st.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("管理员密码文件 %s 权限过宽（%o），要求仅属主可读（600）", c.Admin.PasswordFile, st.Mode().Perm())
	}
	if st.Size() > 4096 {
		return errors.New("管理员密码文件过大")
	}
	raw, err := os.ReadFile(c.Admin.PasswordFile)
	if err != nil {
		return err
	}
	pw := strings.TrimSpace(strings.SplitN(string(raw), "\n", 2)[0])
	if len(pw) < 8 {
		return errors.New("管理员密码文件中的初始密码长度至少 8 位")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	c.ResolvedPass = string(hash)
	return nil
}

func loadOrCreateSecret(path string) (string, error) {
	if raw, err := os.ReadFile(path); err == nil {
		s := strings.TrimSpace(string(raw))
		if len(s) >= 32 {
			return s, nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return "", err
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	s := hex.EncodeToString(buf)
	if err := os.WriteFile(path, []byte(s+"\n"), 0o600); err != nil {
		return "", err
	}
	return s, nil
}

// PublicView returns the read-only startup config shown in the settings page.
func (c *Config) PublicView() map[string]any {
	return map[string]any{
		"listen":           c.Server.Listen,
		"data_dir":         c.DataDir,
		"database_path":    c.DatabasePath,
		"zentao_cred_file": c.ZentaoCredFile,
		"pi_bin":           c.PiBin,
		"omp_bin":          c.OmpBin,
		"admin_username":   c.Admin.Username,
		"admin_password_source": func() string {
			if c.Admin.PasswordHash != "" {
				return "config"
			}
			if c.Admin.PasswordFile != "" {
				return "password_file"
			}
			return ""
		}(),
		"session_ttl_hours": c.SessionTTLHours,
		"log_level":         c.LogLevel,
		"config_path":       c.ConfigPath,
	}
}
