package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPIDFileNameFor(t *testing.T) {
	cases := map[string]string{
		"":                                PIDFileName(),
		"scripts/universal-db-mcp.log":    "universal-db-mcp.pid",
		"scripts/universal-db-mcp-w2.log": "universal-db-mcp-w2.pid",
		`D:\x\universal-db-mcp.log`:       "universal-db-mcp.pid",
		"foo":                             "foo.pid",
	}
	for in, want := range cases {
		if got := pidFileNameFor(in); got != want {
			t.Errorf("pidFileNameFor(%q)=%q want %q", in, got, want)
		}
	}
}

func TestWritePIDFilePerInstance(t *testing.T) {
	dir := t.TempDir()
	logA := filepath.Join(dir, "universal-db-mcp-a.log")
	logB := filepath.Join(dir, "universal-db-mcp-b.log")
	pa, err := WritePIDFile(logA)
	if err != nil {
		t.Fatal(err)
	}
	pb, err := WritePIDFile(logB)
	if err != nil {
		t.Fatal(err)
	}
	if pa == pb {
		t.Fatalf("pid files should differ per instance, got %s", pa)
	}
	if !strings.HasSuffix(pa, "universal-db-mcp-a.pid") || !strings.HasSuffix(pb, "universal-db-mcp-b.pid") {
		t.Fatalf("unexpected pid paths: %s %s", pa, pb)
	}
	data, err := os.ReadFile(pa)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(data)) == "" {
		t.Fatalf("unexpected empty pid file content: %q", data)
	}
}
