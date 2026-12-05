package calc

// Reading a court's state duty slip (msk.arbitr.ru, asmo.arbitr.ru). The
// slip page carries the requisites as attributes of one <invoice> element:
//   <invoice recipient="…" kbk="18210801000011050110, 18210801000011060110"
//     inn="…" kpp="…" bik="…" account="…" treasury="…" okato="…" bank="…"
//     court="Арбитражном суде города Москвы" documents="иска">
// The daily check compares them with ours.

import (
	"errors"
	"html"
	"regexp"
	"strings"
	"unicode"
)

// Requisites is what a state duty slip prints (the same fields as
// store.Requisites; calc does not import store).
type Requisites struct {
	Payee, INN, KPP, Account, Bank, BIK, CorrAccount, OKTMO, KBK, Purpose string
	// KBKs: every KBK on the court's page, the default first. Only the
	// check uses it; it is not stored.
	KBKs []string `json:"-"`
}

var (
	invoiceTagRe = regexp.MustCompile(`(?is)<invoice\b[^>]*>`)
	attrRe       = regexp.MustCompile(`(?s)([a-z_]+)\s*=\s*"([^"]*)"`)
)

// ParseInvoice reads the requisites from a court's slip page. A page without
// any of the payment fields is an error, not empty requisites.
func ParseInvoice(page []byte) (Requisites, error) {
	tag := invoiceTagRe.Find(page)
	if tag == nil {
		return Requisites{}, errors.New("no slip on the page")
	}
	a := map[string]string{}
	for _, m := range attrRe.FindAllSubmatch(tag, -1) {
		a[string(m[1])] = strings.TrimSpace(html.UnescapeString(string(m[2])))
	}
	// The first KBK is the one the court fills in by default.
	kbk, _, _ := strings.Cut(a["kbk"], ",")
	r := NormalizeRequisites(Requisites{
		Payee: a["recipient"], INN: a["inn"], KPP: a["kpp"], Account: a["account"], Bank: a["bank"],
		BIK: a["bik"], CorrAccount: a["treasury"], OKTMO: a["okato"], KBK: kbk,
	})
	for _, k := range strings.Split(a["kbk"], ",") {
		if k = NormalizeRequisites(Requisites{KBK: k}).KBK; k != "" {
			r.KBKs = append(r.KBKs, k)
		}
	}
	if a["court"] != "" && a["documents"] != "" {
		r.Purpose = NormalizeRequisites(Requisites{Purpose: "Государственная пошлина за рассмотрение " + a["documents"] + " в " + a["court"]}).Purpose
	}
	for _, v := range []string{r.Payee, r.INN, r.KPP, r.Account, r.Bank, r.BIK, r.CorrAccount, r.OKTMO, r.KBK, r.Purpose} {
		if v == "" {
			return Requisites{}, errors.New("the slip lacks a payment field")
		}
	}
	return r, nil
}

func noSpaces(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}

// NormalizeRequisites drops the spaces in number fields («182 1 08 …») and
// collapses them in text fields.
func NormalizeRequisites(r Requisites) Requisites {
	for _, f := range []*string{&r.INN, &r.KPP, &r.Account, &r.BIK, &r.CorrAccount, &r.OKTMO, &r.KBK} {
		*f = noSpaces(*f)
	}
	for _, f := range []*string{&r.Payee, &r.Bank, &r.Purpose} {
		*f = strings.Join(strings.Fields(*f), " ")
	}
	return r
}

// SameRequisites compares two sets as a payment would: number fields
// exactly, text fields without regard to spaces and case («ОКЦ №7 ГУ БАНКА
// РОССИИ» is «ОКЦ № 7 ГУ Банка России»).
func SameRequisites(a, b Requisites) bool {
	a, b = NormalizeRequisites(a), NormalizeRequisites(b)
	text := func(s string) string { return strings.ToLower(noSpaces(s)) }
	return a.INN == b.INN && a.KPP == b.KPP && a.Account == b.Account && a.BIK == b.BIK &&
		a.CorrAccount == b.CorrAccount && a.OKTMO == b.OKTMO && a.KBK == b.KBK &&
		text(a.Payee) == text(b.Payee) && text(a.Bank) == text(b.Bank) && text(a.Purpose) == text(b.Purpose)
}
