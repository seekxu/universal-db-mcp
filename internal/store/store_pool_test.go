package store

import "testing"

func TestSetSchemaSQL(t *testing.T) {
	if got := setSchemaSQL("APP"); got != `SET SCHEMA "APP"` {
		t.Fatalf("unexpected: %q", got)
	}
	if got := setSchemaSQL(`A"B`); got != `SET SCHEMA "A""B"` {
		t.Fatalf("unexpected escaped: %q", got)
	}
}
