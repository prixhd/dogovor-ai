package ai

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// TaskCheck asks the model to review a contract and list its risks.
const TaskCheck Task = "check"

// CheckFormat is the JSON the model must return for TaskCheck.
const CheckFormat = `{"summary": "общий вывод в 1-2 предложениях", "findings": [
  {"block": "<id абзаца>", "risk": "что не так и чем грозит", "severity": "high|medium|low",
   "suggestion": "что сделать", "op": "replace|insert|delete|none",
   "text": "новый текст абзаца (для replace) или нового абзаца после него (для insert)",
   "norm": "ст. N ГК РФ, если есть в <norms>"}
]}`

// maxFindings caps the risk list.
const maxFindings = 25

// Finding is one risk found in a contract.
type Finding struct {
	Block      string `json:"block"`
	Risk       string `json:"risk"`
	Severity   string `json:"severity"`
	Suggestion string `json:"suggestion"`
	Op         string `json:"op"`
	Text       string `json:"text,omitempty"`
	Norm       string `json:"norm,omitempty"`
	// Verified is set by the server: the cited article is in the norms base.
	Verified *bool `json:"verified,omitempty"`
	// Citations are all articles mentioned in the finding, checked by the server.
	Citations []Citation `json:"citations,omitempty"`
}

var severities = map[string]bool{"high": true, "medium": true, "low": true}

// ParseCheck extracts the risk list, dropping findings about unknown blocks
// or with an unknown operation; an unknown severity becomes "medium".
func ParseCheck(raw string, ids map[string]bool) (string, []Finding, error) {
	var in struct {
		Summary  string     `json:"summary"`
		Findings *[]Finding `json:"findings"`
	}
	if err := decodeJSON(raw, &in); err != nil {
		return "", nil, err
	}
	if in.Findings == nil { // "{}" or a broken answer is not "no risks"
		return "", nil, errors.New("model output has no findings list")
	}
	out := make([]Finding, 0, len(*in.Findings))
	for _, f := range *in.Findings {
		if len(out) >= maxFindings {
			break
		}
		f.Block = strings.TrimSpace(f.Block)
		if !ids[f.Block] {
			continue
		}
		f.Risk, f.Suggestion = truncate(strings.TrimSpace(f.Risk), 600), truncate(strings.TrimSpace(f.Suggestion), 600)
		f.Text, f.Norm = plainText(f.Text), truncate(strings.TrimSpace(f.Norm), 100)
		// The model saw masked text: a rewrite with «[телефон скрыт]» would
		// overwrite the user's real data, and a cut rewrite would lose the end
		// of the clause. Such findings stay as advice without an edit.
		if HasMask(f.Text) || utf8.RuneCountInString(f.Text) > 2000 {
			f.Op, f.Text = "none", ""
		}
		f.Verified, f.Citations = nil, nil
		if !severities[f.Severity] {
			f.Severity = "medium"
		}
		switch f.Op {
		case "replace", "insert":
			if f.Text == "" {
				f.Op = "none"
			}
		case "delete":
			f.Text = ""
		case "none", "":
			f.Op, f.Text = "none", ""
		default:
			continue
		}
		if f.Risk == "" {
			continue
		}
		out = append(out, f)
	}
	return truncate(strings.TrimSpace(in.Summary), 600), out, nil
}

var penaltyRe = regexp.MustCompile(`(?i)неустойк|пен[яи]\b|штраф`)

// stubCheck finds simple risks by keywords (demo mode without a model).
func stubCheck(meta map[string]string) string {
	lines := docLineRe.FindAllStringSubmatch(meta["doc"], -1)
	var f []Finding
	for _, l := range lines {
		id, text := l[1], l[2]
		low := strings.ToLower(text)
		switch {
		case penaltyRe.MatchString(text):
			f = append(f, Finding{Block: id, Risk: "Размер неустойки не ограничен: при долгой просрочке она может превысить сумму долга.", Severity: "high",
				Suggestion: "Ограничить неустойку разумным пределом.", Op: "replace", Text: text + " Общий размер неустойки не может превышать 10% от суммы просроченного обязательства.", Norm: "ст. 333 ГК РФ"})
		case strings.Contains(low, "в одностороннем порядке"):
			f = append(f, Finding{Block: id, Risk: "Одностороннее изменение условий допускается только в случаях, предусмотренных законом или договором.", Severity: "medium",
				Suggestion: "Уточнить, в каких случаях и с каким уведомлением это возможно.", Op: "none", Norm: "ст. 310 ГК РФ"})
		}
	}
	if len(lines) > 0 {
		last := lines[len(lines)-1][1]
		f = append(f, Finding{Block: last, Risk: "Не указан порядок разрешения споров.", Severity: "low",
			Suggestion: "Добавить претензионный порядок и подсудность.", Op: "insert", Text: "Споры разрешаются путём переговоров, а при недостижении согласия — в суде по месту нахождения ответчика."})
	}
	b, _ := json.Marshal(map[string]any{"summary": fmt.Sprintf("Найдено рисков: %d. (Демо-режим: проверка по ключевым словам, ИИ-модель не подключена.)", len(f)), "findings": f})
	return string(b)
}
