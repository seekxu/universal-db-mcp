package config

import "testing"

func TestIsLoopbackAddr(t *testing.T) {
	cases := map[string]bool{
		"127.0.0.1:18765":  true,
		"localhost:18765":  true,
		"[::1]:18765":      true,
		"0.0.0.0:18765":    false,
		":18765":           false,
		"10.1.2.165:18765": false,
		"bad":              false,
	}
	for addr, want := range cases {
		if got := IsLoopbackAddr(addr); got != want {
			t.Errorf("IsLoopbackAddr(%q)=%v want %v", addr, got, want)
		}
	}
}

func TestValidateHTTPSecurity(t *testing.T) {
	ok := &Config{HTTPAddr: "127.0.0.1:18765"}
	if err := ok.ValidateHTTPSecurity(); err != nil {
		t.Fatalf("loopback without token should pass: %v", err)
	}
	bad := &Config{HTTPAddr: "0.0.0.0:18765"}
	if err := bad.ValidateHTTPSecurity(); err == nil {
		t.Fatal("non-loopback without token should fail")
	}
	ok2 := &Config{HTTPAddr: "0.0.0.0:18765", HTTPToken: "tok"}
	if err := ok2.ValidateHTTPSecurity(); err != nil {
		t.Fatalf("non-loopback with token should pass: %v", err)
	}
}

func TestLoadDefaults(t *testing.T) {
	t.Setenv("DAMENG_HOST", "127.0.0.1")
	t.Setenv("DAMENG_USER", "SYSDBA")
	t.Setenv("DAMENG_PASSWORD", "x")
	t.Setenv("DAMENG_SCHEMA", "APP")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != "127.0.0.1:18765" {
		t.Fatalf("unexpected default addr: %s", cfg.HTTPAddr)
	}
	if cfg.MaxQueryRows != 1000 || cfg.QueryTimeout != 60 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if cfg.DBType != "dm" {
		t.Fatalf("unexpected db type: %s", cfg.DBType)
	}
	if cfg.Transport != "stdio" {
		t.Fatalf("unexpected transport: %s", cfg.Transport)
	}
}

func TestLoadGenericDBType(t *testing.T) {
	t.Setenv("DB_TYPE", "mysql")
	t.Setenv("DB_HOST", "127.0.0.1")
	t.Setenv("DB_USER", "root")
	t.Setenv("DB_PASSWORD", "p")
	t.Setenv("DB_SCHEMA", "demo")
	t.Setenv("DB_PORT", "3307")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DBType != "mysql" || cfg.Port != 3307 || cfg.Schema != "demo" {
		t.Fatalf("unexpected generic config: %+v", cfg)
	}
}

func TestLoadOracleConfig(t *testing.T) {
	t.Setenv("DB_TYPE", "oracle")
	t.Setenv("DB_HOST", "127.0.0.1")
	t.Setenv("DB_USER", "scott")
	t.Setenv("DB_PASSWORD", "tiger")
	t.Setenv("DB_SCHEMA", "ORCLPDB1")
	t.Setenv("DB_ORACLE_SID", "ORCL")
	t.Setenv("DB_ORACLE_VERSION", "11")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DBType != "oracle" || cfg.Port != 1521 || cfg.OracleSID != "ORCL" || cfg.OracleVersion != 11 {
		t.Fatalf("unexpected oracle config: %+v", cfg)
	}
}
