package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadEnvFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TEST_ENVFILE_EXISTING", "from_system")
	os.Unsetenv("TEST_ENVFILE_NEW")

	path := filepath.Join(dir, ".env")
	content := "# comment\r\n" +
		"TEST_ENVFILE_A=hello\r\n" +
		"export TEST_ENVFILE_B='quoted value'\r\n" +
		"TEST_ENVFILE_C=\"double quoted\"\n" +
		"TEST_ENVFILE_EXISTING=from_file\n" +
		"TEST_ENVFILE_NEW=new_value\n" +
		"\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := LoadEnvFile(path); err != nil {
		t.Fatalf("LoadEnvFile failed: %v", err)
	}
	if got := os.Getenv("TEST_ENVFILE_A"); got != "hello" {
		t.Fatalf("A = %q", got)
	}
	if got := os.Getenv("TEST_ENVFILE_B"); got != "quoted value" {
		t.Fatalf("B = %q", got)
	}
	if got := os.Getenv("TEST_ENVFILE_C"); got != "double quoted" {
		t.Fatalf("C = %q", got)
	}
	if got := os.Getenv("TEST_ENVFILE_EXISTING"); got != "from_system" {
		t.Fatalf("existing env should win, got %q", got)
	}
	if got := os.Getenv("TEST_ENVFILE_NEW"); got != "new_value" {
		t.Fatalf("D = %q", got)
	}

	// 不存在的文件应报错。
	if err := LoadEnvFile(filepath.Join(dir, "not-exist.env")); err == nil {
		t.Fatal("expected error for missing file")
	}

	// 错误格式应报错。
	bad := filepath.Join(dir, "bad.env")
	if err := os.WriteFile(bad, []byte("THIS_LINE_HAS_NO_EQUALS\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := LoadEnvFile(bad); err == nil {
		t.Fatal("expected error for malformed line")
	}
}
