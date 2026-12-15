package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/dogovor-ai/api/internal/calc"
	"github.com/dogovor-ai/api/internal/httpx"
	"github.com/dogovor-ai/api/internal/tmpl"
)

// moscow is UTC+3 (no DST since 2014): «today» for the calculator.
var moscow = time.FixedZone("MSK", 3*60*60)

// keyRatesInfo is the source note shown under the calculator.
type keyRatesInfo struct{ Source, Checked string }

// initCalc seeds the key rates once from knowledge/key-rates.json.
func (s *Server) initCalc() error {
	b, err := os.ReadFile(filepath.Join(s.Cfg.KnowledgeDir, "key-rates.json"))
	if err != nil {
		return fmt.Errorf("key rates: %w", err)
	}
	rates, err := calc.ParseRates(b)
	if err != nil {
		return fmt.Errorf("key rates: %w", err)
	}
	var meta struct{ Source, Checked string }
	_ = json.Unmarshal(b, &meta)
	s.rateInfo = keyRatesInfo{Source: meta.Source, Checked: meta.Checked}
	m := make(map[time.Time]int, len(rates))
	for _, r := range rates {
		m[r.From] = r.BP
	}
	n, err := s.Store.SeedKeyRates(context.Background(), m)
	if err == nil && n > 0 {
		s.Log.Info("key rates seeded", "rates", n)
	}
	return err
}

func (s *Server) loadRates(r *http.Request) ([]calc.Rate, error) {
	list, err := s.Store.ListKeyRates(r.Context())
	if err != nil {
		return nil, err
	}
	out := make([]calc.Rate, len(list))
	for i, k := range list {
		out[i] = calc.Rate{From: k.From, BP: k.BP}
	}
	return out, nil
}

// rub formats kopecks as "1234.56"; bpStr formats basis points as "21.00".
func rub(k int64) string  { return fmt.Sprintf("%d.%02d", k/100, k%100) }
func bpStr(bp int) string { return fmt.Sprintf("%d.%02d", bp/100, bp%100) }

var rubRe = regexp.MustCompile(`^[0-9]{1,13}(\.[0-9]{1,2})?$`)

// parseRub reads "1234.56", "1 234,56" (spaces, no-break and narrow no-break
// spaces as group separators) into kopecks; digits only, at most 10 bn ₽.
func parseRub(s string) (int64, bool) {
	s = strings.NewReplacer(" ", "", "\u00a0", "", "\u202f", "", ",", ".").Replace(strings.TrimSpace(s))
	if !rubRe.MatchString(s) {
		return 0, false
	}
	whole, frac, _ := strings.Cut(s, ".")
	w, _ := strconv.ParseInt(whole, 10, 64)
	f, _ := strconv.ParseInt((frac + "00")[:2], 10, 64)
	k := w*100 + f
	return k, k <= calc.MaxDebt
}

func (s *Server) calcRates(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListKeyRates(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	out := make([]map[string]string, len(list))
	for i, k := range list {
		out[i] = map[string]string{"from": k.From.Format("2006-01-02"), "rate": bpStr(k.BP)}
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, map[string]any{"rates": out, "source": s.rateInfo.Source, "checked": s.rateInfo.Checked, "editedAt": s.ratesEditedAt(r)})
}

// ratesEditedAt is the date of the latest admin change ("" if the rates are
// exactly as verified): the page must not call edited rates «сверены».
func (s *Server) ratesEditedAt(r *http.Request) string {
	t, err := s.Store.KeyRatesEditedAt(r.Context())
	if err != nil || t.IsZero() {
		return ""
	}
	return t.In(moscow).Format("2006-01-02")
}

// ratesNote says where the rates come from, honestly after admin edits.
func (s *Server) ratesNote(r *http.Request) string {
	note := "ключевая ставка Банка России, источник cbr.ru"
	if s.rateInfo.Checked != "" {
		if t, err := time.Parse("2006-01-02", s.rateInfo.Checked); err == nil {
			note += ", исходные данные сверены на " + t.Format("02.01.2006")
		}
	}
	if e := s.ratesEditedAt(r); e != "" {
		if t, err := time.Parse("2006-01-02", e); err == nil {
			note += "; изменены администратором " + t.Format("02.01.2006")
		}
	}
	return note
}

type calcReq struct {
	Amount            string `json:"amount"`
	From              string `json:"from"`
	To                string `json:"to"`
	Payments          []move `json:"payments"`
	Increases         []move `json:"increases"`
	ExcludeMoratorium bool   `json:"excludeMoratorium"`
}

type move struct{ Date, Amount string }

// parseCalc validates the form; it writes the 400 itself.
func (s *Server) parseCalc(w http.ResponseWriter, r *http.Request) (calc.Input, []calc.Rate, bool) {
	if allowed, err := s.limiter().Hit(r.Context(), "calc:"+httpx.ClientIP(r, s.Cfg.ProxyHops), 120, time.Hour); err == nil && !allowed {
		httpx.Error(w, http.StatusTooManyRequests, "calc_rate", "Слишком много расчётов. Попробуйте через час")
		return calc.Input{}, nil, false
	}
	var req calcReq
	bad := func(msg string) (calc.Input, []calc.Rate, bool) {
		httpx.Error(w, http.StatusBadRequest, "bad_request", msg)
		return calc.Input{}, nil, false
	}
	if err := httpx.Decode(w, r, &req); err != nil {
		return bad("Некорректный запрос")
	}
	if len(req.Payments) > 100 || len(req.Increases) > 100 {
		return bad("Не больше 100 оплат и 100 увеличений долга")
	}
	amount, ok := parseRub(req.Amount)
	if !ok || amount <= 0 {
		return bad("Укажите сумму долга от 0,01 до 10 000 000 000 ₽, например 150000 или 150 000,50")
	}
	from, err1 := time.Parse("2006-01-02", req.From)
	to, err2 := time.Parse("2006-01-02", req.To)
	if err1 != nil || err2 != nil {
		return bad("Укажите даты начала и окончания просрочки")
	}
	today := time.Now().In(moscow).Format("2006-01-02")
	if req.To > today {
		return bad("Дата окончания не может быть позже сегодняшнего дня")
	}
	in := calc.Input{Amount: amount, From: from, To: to, ExcludeMoratorium: req.ExcludeMoratorium}
	for _, list := range []struct {
		src []move
		dst *[]calc.Move
	}{{req.Payments, &in.Payments}, {req.Increases, &in.Increases}} {
		for _, m := range list.src {
			d, err := time.Parse("2006-01-02", m.Date)
			a, ok := parseRub(m.Amount)
			if err != nil || !ok || a <= 0 {
				return bad("Проверьте даты и суммы оплат и увеличений долга")
			}
			*list.dst = append(*list.dst, calc.Move{Date: d, Amount: a})
		}
	}
	rates, err := s.loadRates(r)
	if err != nil {
		s.fail(w, err)
		return calc.Input{}, nil, false
	}
	return in, rates, true
}

func calcError(w http.ResponseWriter, err error) {
	msg := "Проверьте данные расчёта"
	switch {
	case errors.Is(err, calc.ErrTooEarly):
		msg = "Калькулятор считает проценты по ключевой ставке с 01.08.2016: укажите дату начала не раньше"
	case errors.Is(err, calc.ErrBadAmount):
		msg = "Долг вместе с увеличениями не может быть больше 10 000 000 000 ₽"
	case errors.Is(err, calc.ErrBadRange):
		msg = "Дата начала просрочки позже даты окончания"
	case errors.Is(err, calc.ErrBadMove):
		msg = "Даты оплат и увеличений долга должны быть внутри периода просрочки"
	}
	httpx.Error(w, http.StatusBadRequest, "bad_request", msg)
}

func resultJSON(res calc.Result) map[string]any {
	periods := make([]map[string]any, len(res.Periods))
	for i, p := range res.Periods {
		periods[i] = map[string]any{"from": p.From.Format("2006-01-02"), "to": p.To.Format("2006-01-02"), "days": p.Days, "yearDays": p.YearDays, "rate": bpStr(p.BP), "debt": rub(p.Debt), "interest": rub(p.Interest)}
	}
	return map[string]any{"periods": periods, "interest": rub(res.Interest), "debtEnd": rub(res.DebtEnd)}
}

func (s *Server) calc395(w http.ResponseWriter, r *http.Request) {
	in, rates, ok := s.parseCalc(w, r)
	if !ok {
		return
	}
	res, err := calc.Compute(in, rates)
	if err != nil {
		calcError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resultJSON(res))
}

// rubRU formats kopecks for a document: «1 234,56».
func rubRU(k int64) string {
	s := strconv.FormatInt(k/100, 10)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteRune(' ')
		}
		b.WriteRune(c)
	}
	return fmt.Sprintf("%s,%02d", b.String(), k%100)
}

func (s *Server) calc395DOCX(w http.ResponseWriter, r *http.Request) {
	in, rates, ok := s.parseCalc(w, r)
	if !ok {
		return
	}
	res, err := calc.Compute(in, rates)
	if err != nil {
		calcError(w, err)
		return
	}
	date := func(t time.Time) string { return t.Format("02.01.2006") }
	rows := make([][]string, 0, len(res.Periods)+1)
	for _, p := range res.Periods {
		rows = append(rows, []string{date(p.From) + " – " + date(p.To), strconv.Itoa(p.Days), strings.Replace(bpStr(p.BP), ".", ",", 1) + " %", strconv.Itoa(p.YearDays), rubRU(p.Debt), rubRU(p.Interest)})
	}
	rows = append(rows, []string{"Итого", "", "", "", "", rubRU(res.Interest)})
	title := fmt.Sprintf("Расчёт процентов по ст. 395 ГК РФ: долг %s ₽, период %s – %s", rubRU(in.Amount), date(in.From), date(in.To))
	// Everything needed to re-check the calculation goes into the file.
	notes := []string{}
	moves := func(label string, ms []calc.Move) {
		if len(ms) == 0 {
			return
		}
		parts := make([]string, len(ms))
		for i, m := range ms {
			parts[i] = date(m.Date) + " — " + rubRU(m.Amount) + " ₽"
		}
		notes = append(notes, label+": "+strings.Join(parts, "; ")+".")
	}
	moves("Частичные оплаты (день оплаты считается с прежним долгом)", in.Payments)
	moves("Увеличение долга (с указанного дня)", in.Increases)
	if in.ExcludeMoratorium {
		notes = append(notes, "Период с 01.04.2022 по 01.10.2022 исключён из расчёта.")
	}
	notes = append(notes,
		"Итого проценты: "+rubRU(res.Interest)+" ₽. Долг на конец периода: "+rubRU(res.DebtEnd)+" ₽.",
		"Ставки: "+s.ratesNote(r)+".",
		"Расчёт справочный: по ключевой ставке Банка России, дни считаются включительно, год 365 или 366 дней. Если договор или закон устанавливает другой размер процентов, считайте по нему.",
	)
	var buf bytes.Buffer
	if err := tmpl.WriteTableDOCX(&buf, title, []string{"Период", "Дней", "Ставка", "Дней в году", "Долг, ₽", "Проценты, ₽"}, rows, notes...); err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
	w.Header().Set("Content-Disposition", `attachment; filename="raschet-395.docx"; filename*=UTF-8''%D0%A0%D0%B0%D1%81%D1%87%D1%91%D1%82%20%D0%BF%D0%BE%20%D1%81%D1%82.%20395.docx`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(buf.Bytes())
}

// ---------- admin ----------

func (s *Server) adminKeyRates(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListKeyRates(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	out := make([]map[string]any, len(list))
	for i, k := range list {
		out[i] = map[string]any{"from": k.From.Format("2006-01-02"), "rate": bpStr(k.BP), "updatedAt": k.UpdatedAt}
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, map[string]any{"rates": out, "source": s.rateInfo.Source, "checked": s.rateInfo.Checked, "editedAt": s.ratesEditedAt(r)})
}

func (s *Server) adminSetKeyRate(w http.ResponseWriter, r *http.Request) {
	var req struct{ From, Rate string }
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return
	}
	from, err := time.Parse("2006-01-02", req.From)
	bp, berr := calc.ParseBP(req.Rate)
	if err != nil || from.Before(calc.MinDate) || from.After(time.Now().AddDate(1, 0, 0)) {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Укажите дату начала действия ставки: не раньше 01.08.2016 и не позже чем через год")
		return
	}
	if berr != nil || bp <= 0 || bp > 10000 {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Ставка — число от 0,01 до 100, например 16,5")
		return
	}
	actor := sessionFrom(r).User.ID
	details := map[string]any{"rate": bpStr(bp)}
	if prev, err := s.Store.KeyRate(r.Context(), from); err == nil {
		details["previous"] = bpStr(prev)
	}
	if err := s.Store.UpsertKeyRate(r.Context(), from, bp, actor); err != nil {
		s.fail(w, err)
		return
	}
	_ = s.Store.AddAudit(r.Context(), actor, "key_rate.set", req.From, details)
	s.adminKeyRates(w, r)
}

func (s *Server) adminDeleteKeyRate(w http.ResponseWriter, r *http.Request) {
	from, err := time.Parse("2006-01-02", chi.URLParam(r, "date"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Ставка не найдена")
		return
	}
	if from.Equal(calc.MinDate) {
		httpx.Error(w, http.StatusBadRequest, "first_rate", "Ставку с 01.08.2016 удалить нельзя: с неё начинается расчёт. Её можно изменить")
		return
	}
	prev, err := s.Store.KeyRate(r.Context(), from)
	if s.storeErr(w, err, "Ставка не найдена") {
		return
	}
	if s.storeErr(w, s.Store.DeleteKeyRate(r.Context(), from), "Ставка не найдена") {
		return
	}
	_ = s.Store.AddAudit(r.Context(), sessionFrom(r).User.ID, "key_rate.delete", from.Format("2006-01-02"), map[string]any{"rate": bpStr(prev)})
	w.WriteHeader(http.StatusNoContent)
}
