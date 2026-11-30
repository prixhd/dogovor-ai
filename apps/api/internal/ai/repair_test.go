package ai

import (
	"encoding/json"
	"testing"
)

func TestDecodeJSONRepairsBrackets(t *testing.T) {
	cases := map[string]string{
		// Seen from GigaChat: the ops array closed with ")".
		`{"summary": "s", "ops": [{"op": "insert", "after": "b1", "text": "a (b) c"})}`:                             `a (b) c`,
		`Вот ответ: {"summary": "s", "ops": [{"op": "insert", "after": "b1", "text": "x"}}`:                         `x`,
		`{"summary": "s", "ops": [{"op": "insert", "after": "b1", "text": "y"}`:                                     `y`,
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
	if err := decodeJSON("no json here", &v); err == nil {
		t.Error("garbage accepted")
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
