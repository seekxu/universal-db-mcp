package dialect

import (
	"strings"
	"testing"

	"github.com/seekxu/universal-db-mcp/internal/config"
)

func TestNormalizeAndDSN(t *testing.T) {
	cfg := &config.Config{DBType: "dm", Host: "127.0.0.1", Port: 5236, User: "SYSDBA", Password: "p", Schema: "APP"}
	d, err := Get("dm")
	if err != nil {
		t.Fatal(err)
	}
	if d.Name() != "dm" || d.DriverName() != "dm" {
		t.Fatalf("unexpected dm dialect: %v %v", d.Name(), d.DriverName())
	}
	if dsn := d.BuildDSN(cfg, "APP"); !strings.Contains(dsn, "dm://") || !strings.Contains(dsn, "schema=APP") {
		t.Fatalf("unexpected dm dsn: %s", dsn)
	}
	if d.PaginateSQL("SELECT 1", 2, 1) != "SELECT * FROM (SELECT 1) LIMIT 2 OFFSET 1" {
		t.Fatalf("unexpected dm pagination")
	}
	if d.NormalizeIdentifier("app") != "APP" {
		t.Fatalf("dm identifiers should be uppercased")
	}

	my, err := Get("mysql")
	if err != nil {
		t.Fatal(err)
	}
	cfg2 := &config.Config{DBType: "mysql", Host: "localhost", Port: 3306, User: "u", Password: "p", Schema: "demo"}
	myDSN := my.BuildDSN(cfg2, "demo")
	if !strings.Contains(myDSN, "@tcp(localhost:3306)/demo") {
		t.Fatalf("unexpected mysql dsn: %s", myDSN)
	}
	if !strings.Contains(my.ListTablesSQL("demo"), "information_schema.TABLES") {
		t.Fatalf("mysql table sql wrong")
	}
	if my.NormalizeIdentifier("DEMO") != "demo" {
		t.Fatalf("mysql identifiers should be lower")
	}

	pg, err := Get("postgres")
	if err != nil {
		t.Fatal(err)
	}
	cfg3 := &config.Config{DBType: "postgres", Host: "localhost", Port: 5432, User: "u", Password: "p", Schema: "public"}
	pgDSN := pg.BuildDSN(cfg3, "public")
	if !strings.Contains(pgDSN, "postgres://") {
		t.Fatalf("unexpected pg dsn: %s", pgDSN)
	}
	if !strings.Contains(pg.ListTablesSQL("public"), "information_schema.tables") {
		t.Fatalf("pg table sql wrong")
	}

	sq, err := Get("sqlite")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sq.ListTablesSQL("main"), "sqlite_master") {
		t.Fatalf("sqlite table sql wrong")
	}

	ora, err := Get("oracle")
	if err != nil {
		t.Fatal(err)
	}
	if ora.Name() != "oracle" || ora.DriverName() != "oracle" {
		t.Fatalf("unexpected oracle dialect: %v %v", ora.Name(), ora.DriverName())
	}
	cfg4 := &config.Config{DBType: "oracle", Host: "localhost", Port: 1521, User: "scott", Password: "p", Schema: "ORCLPDB1"}
	oraDSN := ora.BuildDSN(cfg4, "ORCLPDB1")
	if !strings.Contains(oraDSN, "oracle://") || !strings.Contains(oraDSN, "localhost:1521") || !strings.Contains(oraDSN, "ORCLPDB1") {
		t.Fatalf("unexpected oracle dsn: %s", oraDSN)
	}
	oraSID := ora.BuildDSN(&config.Config{DBType: "oracle", Host: "localhost", Port: 1521, User: "scott", Password: "p", Schema: "ORCL", OracleSID: "ORCL"}, "ORCL")
	if !strings.Contains(oraSID, "SID=ORCL") {
		t.Fatalf("unexpected oracle sID dsn: %s", oraSID)
	}
	if !strings.Contains(ora.ListTablesSQL("SCOTT"), "USER_TABLES") {
		t.Fatalf("oracle table sql wrong")
	}
	// 未探测版本时默认按 11g 的 ROWNUM 写法（兼容性最好）。
	if got := ora.PaginateSQL("SELECT 1 FROM DUAL", 2, 1); !strings.Contains(got, "ROWNUM") {
		t.Fatalf("unexpected default oracle pagination: %s", got)
	}
	va, ok := ora.(VersionAware)
	if !ok {
		t.Fatal("oracle dialect should implement VersionAware")
	}
	va.SetServerVersion(12)
	if got := ora.PaginateSQL("SELECT 1 FROM DUAL", 2, 1); got != "SELECT * FROM (SELECT 1 FROM DUAL) OFFSET 1 ROWS FETCH NEXT 2 ROWS ONLY" {
		t.Fatalf("unexpected oracle 12c pagination: %s", got)
	}
	va.SetServerVersion(19)
	if got := ora.PaginateSQL("SELECT 1 FROM DUAL", 5, 0); got != "SELECT * FROM (SELECT 1 FROM DUAL) OFFSET 0 ROWS FETCH NEXT 5 ROWS ONLY" {
		t.Fatalf("unexpected oracle 19c pagination: %s", got)
	}
	va.SetServerVersion(11)
	if got := ora.PaginateSQL("SELECT 1 FROM DUAL", 2, 1); got != "SELECT * FROM (SELECT _t.*, ROWNUM AS RN FROM (SELECT 1 FROM DUAL) _t WHERE ROWNUM <= 3) WHERE RN > 1" {
		t.Fatalf("unexpected oracle 11g pagination: %s", got)
	}
	if ora.NormalizeIdentifier("scott") != "SCOTT" {
		t.Fatalf("oracle identifiers should be uppercased")
	}

	if _, err := Get("nosuchdb"); err == nil {
		t.Fatal("expected unsupported db error")
	}
}
