package ai

import (
	"encoding/json"
	"testing"
)

func TestDecodeJSONRepairsBrackets(t *testing.T) {
	cases := map[string]string{
		// Seen from GigaChat: the ops array closed with ")".
		`{"summary": "s", "ops": [{"op": "insert", "after": "b1", "text": "a (b) c"})}`:                             `a (b) c`,
		`Вот ответ: {"summary": "s", "ops": [{"op": "insert", "after": "b1", "text": "x"}}]}`:                       `x`,
		"```json\n{\"summary\": \"s\", \"ops\": [{\"op\": \"insert\", \"after\": \"b1\", \"text\": \"z ]\"}]}\n```": `z ]`,
	}
	for raw, want := range cases {
		var v struct {
			Ops []struct{ Text string } `json:"ops"`
		}
		if err := decodeJSON(raw, &v); err != nil || len(v.Ops) != 1 || v.Ops[0].Text != want {
			t.Errorf("%q: %+v %v", raw, v, err)
		}
	}
	var v map[string]any
	for _, bad := range []string{"no json here", "{", `{"summary": "s", "ops": [{"op": "insert", "text": "полови`, `{"summary": "s", "ops": [{"op": "insert", "after": "b1", "text": "y"}`} {
		if err := decodeJSON(bad, &v); err == nil {
			t.Errorf("cut-off or garbage output accepted: %q", bad)
		}
	}
	// Valid JSON is not touched.
	if err := decodeJSON(`{"a": ")"}`, &v); err != nil || v["a"] != ")" {
		t.Errorf("valid JSON changed: %v %v", v, err)
	}
	_ = json.Valid
}

func TestParseEditAcceptsPointNumbersAndStripsNumbering(t *testing.T) {
	raw := `{"summary": "s", "ops": [
		{"op": "insert", "after": "1.2", "text": "1.4. Работник может работать дистанционно.", "reason": "ст. 312.1 ТК РФ"},
		{"op": "replace", "id": "2.1.", "text": "2.1 Новый текст.", "reason": "r"},
		{"op": "delete", "id": "9.9", "reason": "unknown"},
		{"op": "delete", "id": "[pay-1]", "reason": "with brackets"}]}`
	ids := map[string]bool{"subject-2": true, "pay-1": true}
	alias := map[string]string{"1.2": "subject-2", "2.1": "pay-1"}
	res, err := ParseEditWith(raw, ids, alias)
	if err != nil || len(res.Ops) != 3 || res.Ops[2].ID != "pay-1" {
		t.Fatalf("ops: %+v %v", res, err)
	}
	if res.Ops[0].After != "subject-2" || res.Ops[0].Text != "Работник может работать дистанционно." {
		t.Fatalf("insert: %+v", res.Ops[0])
	}
	if res.Ops[1].ID != "pay-1" || res.Ops[1].Text != "Новый текст." {
		t.Fatalf("replace: %+v", res.Ops[1])
	}
}

func TestStripNumberingKeepsContentNumbers(t *testing.T) {
	for in, want := range map[string]string{
		"1.4. Работник может работать дистанционно.": "Работник может работать дистанционно.",
		"2.1 Новый текст.":                           "Новый текст.",
		"3. Предмет договора":                        "Предмет договора",
		"30 дней с момента подписания":               "30 дней с момента подписания",
		"1 000 рублей в месяц":                       "1 000 рублей в месяц",
		"3 экземпляра, по одному для каждой стороны": "3 экземпляра, по одному для каждой стороны",
	} {
		if got := StripNumbering(in); got != want {
			t.Errorf("StripNumbering(%q) = %q", in, got)
		}
	}
}
