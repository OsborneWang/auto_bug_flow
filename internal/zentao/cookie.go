package zentao

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// CookieFilePath returns the platform-managed ZenTao cookie file path.
func CookieFilePath(dataDir string) string {
	return filepath.Join(dataDir, "zentao_cookie")
}

// NormalizeCookie accepts either a raw cookie value, "zentaosid=...", or a
// full "Cookie: ..." header and returns a canonical header value.
func NormalizeCookie(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(strings.ToLower(s), "cookie:") {
		s = strings.TrimSpace(s[len("cookie:"):])
	}
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

// SaveCookie stores the ZenTao Cookie securely (mode 600) under dataDir.
func SaveCookie(dataDir, raw string) error {
	cookie := NormalizeCookie(raw)
	if cookie == "" || !strings.Contains(cookie, "=") {
		return errors.New("禅道 Cookie 格式无效（应包含 name=value）")
	}
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		return err
	}
	path := CookieFilePath(dataDir)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(cookie+"\n"), 0o600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// LoadCookie reads the platform-managed ZenTao Cookie.
func LoadCookie(dataDir string) (string, error) {
	raw, err := os.ReadFile(CookieFilePath(dataDir))
	if err != nil {
		if os.IsNotExist(err) {
			return "", errors.New("尚未配置禅道 Cookie，请在平台设置中填写")
		}
		return "", err
	}
	cookie := NormalizeCookie(string(raw))
	if cookie == "" || !strings.Contains(cookie, "=") {
		return "", errors.New("禅道 Cookie 为空或格式无效，请在平台设置中更新")
	}
	return cookie, nil
}

func ClearCookie(dataDir string) error {
	err := os.Remove(CookieFilePath(dataDir))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func CookieConfigured(dataDir string) bool {
	_, err := LoadCookie(dataDir)
	return err == nil
}
