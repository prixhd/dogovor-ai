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

// parseRub reads "1234.56", "1 234,56" into kopecks.
func parseRub(s string) (int64, bool) {
	s = strings.NewReplacer(" ", "", " ", "", ",", ".").Replace(strings.TrimSpace(s))
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" || len(frac) > 2 {
		return 0, false
	}
	w, err1 := strconv.ParseInt(whole, 10, 64)
	f, err2 := strconv.ParseInt((frac + "00")[:2], 10, 64)
	if err1 != nil || err2 != nil || w < 0 || w > 10_000_000_000 {
		return 0, false
	}
	return w*100 + f, true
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
	httpx.JSON(w, http.StatusOK, map[string]any{"rates": out, "source": s.rateInfo.Source, "checked": s.rateInfo.Checked})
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
	if allowed, err := s.Store.Hit(r.Context(), "calc:"+httpx.ClientIP(r, s.Cfg.TrustProxy), 120, time.Hour); err == nil && !allowed {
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
		return bad("Укажите сумму долга, например 150000 или 150 000,50")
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
		msg = "Калькулятор считает с 01.08.2016: до этой даты проценты по ст. 395 ГК РФ определялись по другим ставкам"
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
	var buf bytes.Buffer
	if err := tmpl.WriteTableDOCX(&buf, title, []string{"Период", "Дней", "Ставка", "Дней в году", "Долг, ₽", "Проценты, ₽"}, rows); err != nil {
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
	httpx.JSON(w, http.StatusOK, map[string]any{"rates": out, "source": s.rateInfo.Source, "checked": s.rateInfo.Checked})
}

func (s *Server) adminSetKeyRate(w http.ResponseWriter, r *http.Request) {
	var req struct{ From, Rate string }
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return
	}
	from, err := time.Parse("2006-01-02", req.From)
	bp, berr := calc.ParseBP(req.Rate)
	if err != nil || from.Before(time.Date(2013, 9, 13, 0, 0, 0, 0, time.UTC)) {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Укажите дату начала действия ставки")
		return
	}
	if berr != nil || bp <= 0 || bp > 10000 {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Ставка — число от 0,01 до 100, например 16,5")
		return
	}
	actor := sessionFrom(r).User.ID
	if err := s.Store.UpsertKeyRate(r.Context(), from, bp, actor); err != nil {
		s.fail(w, err)
		return
	}
	_ = s.Store.AddAudit(r.Context(), actor, "key_rate.set", req.From, map[string]any{"rate": bpStr(bp)})
	s.adminKeyRates(w, r)
}

func (s *Server) adminDeleteKeyRate(w http.ResponseWriter, r *http.Request) {
	from, err := time.Parse("2006-01-02", chi.URLParam(r, "date"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Ставка не найдена")
		return
	}
	if s.storeErr(w, s.Store.DeleteKeyRate(r.Context(), from), "Ставка не найдена") {
		return
	}
	_ = s.Store.AddAudit(r.Context(), sessionFrom(r).User.ID, "key_rate.delete", from.Format("2006-01-02"), nil)
	w.WriteHeader(http.StatusNoContent)
}
