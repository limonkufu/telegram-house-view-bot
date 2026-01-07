package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDotEnvFiles(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	if err := os.WriteFile(envPath, []byte("DOTENV_TEST=hello\n"), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}

	unset := withUnsetEnv(t, "DOTENV_TEST")

	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(wd)
	})

	if err := loadDotEnvFiles(".env"); err != nil {
		t.Fatalf("loadDotEnvFiles: %v", err)
	}
	if got := os.Getenv("DOTENV_TEST"); got != "hello" {
		t.Fatalf("expected DOTENV_TEST to be set, got %q", got)
	}

	unset()
}

func TestDotEnvDoesNotOverrideExisting(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	if err := os.WriteFile(envPath, []byte("DOTENV_EXISTING=from-file\n"), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}

	unset := withUnsetEnv(t, "DOTENV_EXISTING")
	if err := os.Setenv("DOTENV_EXISTING", "from-env"); err != nil {
		t.Fatalf("setenv: %v", err)
	}

	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(wd)
	})

	if err := loadDotEnvFiles(".env"); err != nil {
		t.Fatalf("loadDotEnvFiles: %v", err)
	}
	if got := os.Getenv("DOTENV_EXISTING"); got != "from-env" {
		t.Fatalf("expected DOTENV_EXISTING to remain, got %q", got)
	}

	unset()
}

func TestParseEnvLine(t *testing.T) {
	_, _, ok := parseEnvLine("# comment")
	if ok {
		t.Fatalf("expected comment to be ignored")
	}
	key, value, ok := parseEnvLine("export FOO=\"bar\"")
	if !ok || key != "FOO" || value != "bar" {
		t.Fatalf("unexpected export parse: %v %q=%q", ok, key, value)
	}
	key, value, ok = parseEnvLine("SINGLE='value with spaces'")
	if !ok || key != "SINGLE" || value != "value with spaces" {
		t.Fatalf("unexpected single quote parse: %v %q=%q", ok, key, value)
	}
	key, value, ok = parseEnvLine("INLINE=value # comment")
	if !ok || key != "INLINE" || value != "value" {
		t.Fatalf("unexpected inline comment parse: %v %q=%q", ok, key, value)
	}
}

func withUnsetEnv(t *testing.T, keys ...string) func() {
	t.Helper()

	previous := map[string]*string{}
	for _, key := range keys {
		if value, ok := os.LookupEnv(key); ok {
			valueCopy := value
			previous[key] = &valueCopy
		} else {
			previous[key] = nil
		}
		_ = os.Unsetenv(key)
	}

	return func() {
		for key, value := range previous {
			if value == nil {
				_ = os.Unsetenv(key)
				continue
			}
			_ = os.Setenv(key, *value)
		}
	}
}
