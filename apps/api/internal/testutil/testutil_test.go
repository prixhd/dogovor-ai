package testutil

import "testing"

func TestCheckTestURL(t *testing.T) {
	ok := "postgres://u:p@localhost:5432/dogovor_test?sslmode=disable"
	if err := checkTestURL(ok, "postgres://u:p@localhost:5432/dogovor?sslmode=disable"); err != nil {
		t.Fatalf("test db refused: %v", err)
	}
	for name, c := range map[string][2]string{
		"no test in name": {"postgres://u:p@localhost:5432/dogovor?sslmode=disable", ""},
		"same as app db":  {ok, ok},
		"prod-like name":  {"postgres://u:p@db.example:5432/production", ""},
		"unparseable":     {"::not a url", ""},
	} {
		if err := checkTestURL(c[0], c[1]); err == nil {
			t.Errorf("%s: must be refused", name)
		}
	}
}
