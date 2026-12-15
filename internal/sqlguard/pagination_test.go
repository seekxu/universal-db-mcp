package sqlguard

import "testing"

func TestHasRownum(t *testing.T) {
	cases := map[string]bool{
		"SELECT * FROM (SELECT A.*, ROWNUM RN FROM T A) WHERE RN > 1":             true,
		"SELECT A.*, RN FROM T A":                                                 false,
		"SELECT * FROM T WHERE ROWNUM <= 10":                                      true,
		"select * from t where rownum <= 10":                                      true,
		"SELECT 'ROWNUM' AS X FROM DUAL":                                          false,
		"SELECT * FROM T -- ROWNUM":                                               false,
		"SELECT * FROM (SELECT ROWNUM RN, A.* FROM T A) WHERE RN BETWEEN 1 AND 2": true,
	}
	for sql, want := range cases {
		if got := HasRownum(sql); got != want {
			t.Errorf("HasRownum(%q)=%v want %v", sql, got, want)
		}
	}
}
