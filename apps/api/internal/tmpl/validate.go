package tmpl

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dogovor-ai/api/internal/validate"
)

var (
	placeholderRe = regexp.MustCompile(`\{\{\s*([A-Za-z0-9_.]+)\s*(?:\|\s*([a-z]+))?\s*\}\}`)
	inlineIfRe    = regexp.MustCompile(`(?s)\{\{#if\s+([^}]+?)\}\}(.*?)(?:\{\{else\}\}(.*?))?\{\{/if\}\}`)
	slugRe        = regexp.MustCompile(`^[a-z0-9-]+$`)
	filters       = map[string]bool{"date": true, "money": true, "upper": true, "lower": true, "num": true}
)

// ValidationError is one template problem; Ref is the id of the field,
// block, role or step it is about (used to find the line in the source).
type ValidationError struct {
	Ref     string
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

// Validate checks template structure and cross references. Messages are in
// Russian: lawyers read them in the admin editor.
func Validate(t *Template) error {
	var errs []error
	add := func(ref, format string, a ...any) {
		errs = append(errs, &ValidationError{Ref: ref, Message: fmt.Sprintf(format, a...)})
	}

	if !slugRe.MatchString(t.Slug) {
		add("@slug", "slug %q: только латиница в нижнем регистре, цифры и дефис", t.Slug)
	}
	if t.Version < 1 {
		add("@version", "version должна быть не меньше 1")
	}
	if t.Title == "" || t.Category == "" {
		ref := "@title"
		if t.Title != "" {
			ref = "@category"
		}
		add(ref, "нужны название (title) и категория (category)")
	}
	switch t.Status {
	case "draft":
	case "reviewed":
		if _, err := time.Parse("2006-01-02", t.ReviewedAt); err != nil {
			add("@status", "у проверенного шаблона нужна дата reviewed_at")
		}
	default:
		add("@status", "статус %q: допустимы draft или reviewed", t.Status)
	}

	roles := map[string]bool{}
	for _, r := range t.Roles {
		if roles[r.ID] {
			add(r.ID, "повторяется роль %s", r.ID)
		}
		roles[r.ID] = true
	}

	fields := map[string]Field{}
	var order []Field
	for _, s := range t.Steps {
		if s.Role != "" && !roles[s.Role] {
			add(s.ID, "шаг %s: неизвестная роль %s", s.ID, s.Role)
		}
		for _, f := range s.Fields {
			if _, dup := fields[f.ID]; dup {
				add(f.ID, "повторяется id поля %s", f.ID)
			}
			fields[f.ID] = f
			order = append(order, f)
			if !fieldTypes[f.Type] {
				add(f.ID, "поле %s: неизвестный тип %q", f.ID, f.Type)
			}
			if f.Label == "" {
				add(f.ID, "у поля %s нет подписи (label)", f.ID)
			}
			if f.Role != "" && !roles[f.Role] {
				add(f.ID, "поле %s: неизвестная роль %s", f.ID, f.Role)
			}
			if f.Type == TypeSelect && len(f.Options) == 0 {
				add(f.ID, "у списка %s нет вариантов (options)", f.ID)
			}
		}
	}
	checkCond := func(ref, expr string) {
		ids, err := condFields(expr)
		if err != nil {
			add(ref, "%s: ошибка в условии %q", ref, expr)
		}
		for _, id := range ids {
			if _, ok := fields[id]; !ok {
				add(ref, "поле %s не объявлено", id)
			}
		}
	}
	for _, f := range order {
		checkCond(f.ID, f.ShowIf)
	}

	blocks := map[string]bool{}
	for _, b := range t.Body {
		if b.ID == "" || blocks[b.ID] {
			add(b.ID, "повторяется или пустой id пункта %q", b.ID)
		}
		blocks[b.ID] = true
		if !blockStyles[b.Style] {
			add(b.ID, "пункт %s: неизвестный стиль %q", b.ID, b.Style)
		}
		checkCond(b.ID, b.If)
		if b.Hint != "" && strings.TrimSpace(b.Hint) == "" {
			add(b.ID, "пояснение к пункту %s пустое", b.ID)
		}
		if strings.TrimSpace(b.Hint) == HintPlaceholder {
			add(b.ID, "замените заготовку пояснения к пункту %s своим текстом", b.ID)
		}
		if b.Hint != "" && !hintStyles[b.Style] {
			add(b.ID, "у пункта %s со стилем %s пояснение не показывается", b.ID, b.Style)
		}
		if utf8.RuneCountInString(b.Hint) > 500 {
			add(b.ID, "пояснение к пункту %s длиннее 500 символов", b.ID)
		}
		if strings.Contains(b.Hint, "{{") {
			add(b.ID, "в пояснении к пункту %s нельзя использовать {{…}}", b.ID)
		}
		texts := append([]string{b.Text}, b.Cols...)
		for _, txt := range texts {
			for _, m := range inlineIfRe.FindAllStringSubmatch(txt, -1) {
				checkCond(b.ID, m[1])
			}
			for _, m := range placeholderRe.FindAllStringSubmatch(inlineIfRe.ReplaceAllString(txt, "$2 $3"), -1) {
				if _, ok := fields[m[1]]; !ok {
					add(b.ID, "поле %s не объявлено", m[1])
				}
				if m[2] != "" && !filters[m[2]] {
					add(b.ID, "пункт %s: неизвестный фильтр %q", b.ID, m[2])
				}
			}
			if strings.Contains(placeholderRe.ReplaceAllString(inlineIfRe.ReplaceAllString(txt, ""), ""), "{{") {
				add(b.ID, "пункт %s: ошибка в {{…}}", b.ID)
			}
		}
	}
	return errors.Join(errs...)
}

// withDefaults returns data with field defaults filled for absent keys.
func withDefaults(t *Template, d Data) Data {
	out := make(Data, len(d))
	for k, v := range d {
		out[k] = v
	}
	for _, f := range t.Fields() {
		if _, ok := out[f.ID]; !ok && f.Default != nil {
			out[f.ID] = f.Default
		}
	}
	return out
}

// Visible reports whether a field is shown for the given data.
func Visible(f Field, d Data) bool { return evalCond(f.ShowIf, d) }

// ValidateData checks user input; returns field id -> message (Russian):
// wrong values and empty required fields. Hidden fields are skipped, unknown
// keys are ignored by the caller.
func ValidateData(t *Template, in Data) map[string]string {
	errs := ValidateFormat(t, in)
	for _, id := range MissingRequired(t, in) {
		errs[id] = "Обязательное поле"
	}
	return errs
}

// ValidateFormat reports only wrong values (a number field with letters, an
// INN of the wrong length). An empty field is not an error here: a document
// can be downloaded with blanks to fill in by hand (client's edits of 02.12).
func ValidateFormat(t *Template, in Data) map[string]string {
	d := withDefaults(t, in)
	errs := map[string]string{}
	for _, f := range t.Fields() {
		if !Visible(f, d) {
			continue
		}
		v := d[f.ID]
		s := valueString(v)
		if s == "" || (f.Type == TypeToggle && !truthy(v)) {
			continue
		}
		if msg := checkValue(f, s); msg != "" {
			errs[f.ID] = msg
		}
	}
	return errs
}

// MissingRequired lists the visible required fields left empty, in template
// order: reported (the download toast counts them), never blocking.
func MissingRequired(t *Template, in Data) []string {
	d := withDefaults(t, in)
	var out []string
	for _, f := range t.Fields() {
		if !f.Required || f.Type == TypeToggle || !Visible(f, d) {
			continue
		}
		if valueString(d[f.ID]) == "" {
			out = append(out, f.ID)
		}
	}
	return out
}

// ValidateValue checks one non-empty value against its field, whatever the
// field's condition: for values from outside the questionnaire (AI prefill).
// Returns a message, or "" when the value is acceptable.
func ValidateValue(f Field, v any) string {
	s := valueString(v)
	if s == "" {
		return "Пустое значение"
	}
	return checkValue(f, s)
}

// checkValue checks a non-empty value's type, range and format.
func checkValue(f Field, s string) string {
	// Characters, as the browser's maxLength counts them: in bytes a Cyrillic
	// text of 2501 letters was already «too long» and blocked the download.
	if utf8.RuneCountInString(s) > 5000 {
		return "Слишком длинное значение"
	}
	var err error
	switch f.Type {
	case TypeNumber, TypeMoney:
		n, ok := parseNumber(s)
		switch {
		case !ok:
			err = errors.New("введите число")
		case f.Min != nil && n < *f.Min:
			err = fmt.Errorf("не меньше %v", *f.Min)
		case f.Max != nil && n > *f.Max:
			err = fmt.Errorf("не больше %v", *f.Max)
		case n < 0:
			err = errors.New("не может быть отрицательным")
		}
	case TypeDate:
		if _, e := time.Parse("2006-01-02", s); e != nil {
			err = errors.New("неверная дата")
		}
	case TypeSelect:
		ok := false
		for _, o := range f.Options {
			ok = ok || o.Value == s
		}
		if !ok {
			err = errors.New("выберите вариант из списка")
		}
	case TypeINN:
		err = validate.INN(s)
	case TypeOGRN:
		err = validate.OGRN(s)
	case TypeBIK:
		err = validate.BIK(s)
	case TypeAccount:
		if len(strings.TrimSpace(s)) != 20 {
			err = errors.New("счёт содержит 20 цифр")
		}
	case TypeEmail:
		err = validate.Email(s)
	case TypePhone:
		err = validate.Phone(s)
	}
	if err != nil {
		r := []rune(err.Error())
		return strings.ToUpper(string(r[0])) + string(r[1:])
	}
	return ""
}
