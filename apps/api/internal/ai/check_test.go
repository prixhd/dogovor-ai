package ai

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestParseCheck(t *testing.T) {
	ids := map[string]bool{"b1": true, "b2": true}
	raw := "Результат:\n```json\n" + `{"summary":"Два риска","findings":[
		{"block":"b2","risk":"Неустойка завышена","severity":"high","suggestion":"Снизить до 0,1%","op":"replace","text":"Неустойка 0,1% в день.","norm":"ст. 333 ГК РФ"},
		{"block":"b9","risk":"Чужой пункт","severity":"low","suggestion":"—","op":"none"},
		{"block":"b1","risk":"Нет подсудности","severity":"критическая","suggestion":"Добавить","op":"insert","text":"Споры разрешаются в суде."},
		{"block":"b1","risk":"Странная операция","severity":"low","suggestion":"—","op":"explode"}
	]}` + "\n```"
	summary, f, err := ParseCheck(raw, ids)
	if err != nil || summary != "Два риска" || len(f) != 2 {
		t.Fatalf("parse: %v %q %+v", err, summary, f)
	}
	if f[0].Block != "b2" || f[0].Op != "replace" || f[0].Text == "" || f[1].Severity != "medium" || f[1].Op != "insert" {
		t.Fatalf("findings: %+v", f)
	}
	if _, _, err := ParseCheck("не могу проверить", ids); err == nil {
		t.Fatal("not json: want error")
	}
	var many strings.Builder
	many.WriteString(`{"findings":[`)
	for i := 0; i < 40; i++ {
		if i > 0 {
			many.WriteString(",")
		}
		fmt.Fprintf(&many, `{"block":"b1","risk":"р%d","severity":"low","suggestion":"с","op":"none"}`, i)
	}
	many.WriteString("]}")
	if _, f, _ := ParseCheck(many.String(), ids); len(f) != 25 {
		t.Fatalf("cap: %d", len(f))
	}
}

func TestStubCheckFindsPenalty(t *testing.T) {
	doc := "[b1] ДОГОВОР ПОСТАВКИ\n[b2] За просрочку начисляется неустойка 1% в день от суммы.\n"
	out, _, err := Complete(context.Background(), Stub{}, Request{Task: TaskCheck, Meta: map[string]string{"doc": doc}})
	if err != nil {
		t.Fatal(err)
	}
	_, f, err := ParseCheck(out, map[string]bool{"b1": true, "b2": true})
	if err != nil || len(f) == 0 {
		t.Fatalf("stub check: %v\n%s", err, out)
	}
	found := false
	for _, x := range f {
		found = found || (x.Block == "b2" && strings.Contains(x.Norm, "333") && x.Op == "replace")
	}
	if !found {
		t.Fatalf("penalty finding expected: %+v", f)
	}
}

func TestParseCheckKeepsUserDataSafe(t *testing.T) {
	ids := map[string]bool{"b1": true}
	long := strings.Repeat("я", 2001)
	raw := `{"findings":[
		{"block":"b1","risk":"р1","severity":"low","suggestion":"с","op":"replace","text":"Телефон [телефон скрыт] указан неверно."},
		{"block":"b1","risk":"р2","severity":"low","suggestion":"с","op":"replace","text":"` + long + `"}]}`
	_, f, err := ParseCheck(raw, ids)
	if err != nil || len(f) != 2 {
		t.Fatalf("parse: %v %d", err, len(f))
	}
	for _, x := range f {
		if x.Op != "none" || x.Text != "" {
			t.Fatalf("masked or too long rewrite must become advice: %+v", x)
		}
	}
}
