package calc

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func parseFile(t *testing.T, name string) Requisites {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	r, err := ParseInvoice(raw)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// Copies of the courts' slips saved 05.12.2026 (msk writes the KBK in one
// piece, mo in groups: «182 1 08 01000 01 1050 110»).
func TestParseInvoiceMsk(t *testing.T) {
	r := parseFile(t, "msk-invoice.html")
	want := Requisites{Payee: "Казначейство России (ФНС России)", INN: "7727406020", KPP: "770701001", Account: "03100643000000018500",
		BIK: "017003983", CorrAccount: "40102810445370000059", OKTMO: "45914000", KBK: "18210801000011050110",
		Purpose: "Государственная пошлина за рассмотрение иска в Арбитражном суде города Москвы"}
	want.Bank, want.KBKs = r.Bank, r.KBKs
	if !reflect.DeepEqual(r, want) || !strings.Contains(r.Bank, "Тульской области") {
		t.Fatalf("got  %+v\nwant %+v", r, want)
	}
}

func TestParseInvoiceMo(t *testing.T) {
	r := parseFile(t, "mo-invoice.html")
	if r.OKTMO != "45378000" || r.KBK != "18210801000011050110" || r.INN != "7727406020" || r.Bank != "ОКЦ № 7 ГУ Банка России по ЦФО//УФК по Тульской области, г. Тула" {
		t.Fatalf("got %+v", r)
	}
	if !strings.HasPrefix(r.Purpose, "Государственная пошлина за рассмотрение иска в Арбитражном суде Московской области/заявления") {
		t.Fatalf("purpose %q", r.Purpose)
	}
}

// A page without the slip (works, a new layout) is a failed read, never
// empty requisites.
func TestParseInvoiceGarbage(t *testing.T) {
	for _, page := range []string{
		`<html>Технические работы</html>`,
		`<invoice inn="7727406020" kpp="770701001"></invoice>`,
		`<invoice recipient="x" kbk="" inn="7727406020" kpp="770701001" bik="017003983" account="03100643000000018500" treasury="40102810445370000059" okato="45914000" court="Арбитражном суде города Москвы" documents="иска"></invoice>`,
	} {
		if r, err := ParseInvoice([]byte(page)); err == nil {
			t.Errorf("%q: no error, got %+v", page, r)
		}
	}
}

func TestSameRequisitesIgnoresSpacesAndCase(t *testing.T) {
	msk := parseFile(t, "msk-invoice.html")
	ours := msk
	ours.Bank = "ОКЦ № 7 ГУ Банка России по ЦФО//УФК по Тульской области, г. Тула" // msk prints «ОКЦ №7 ГУ БАНКА РОССИИ ПО ЦФО»
	ours.KBK = "182 1 08 01000 01 1050 110"
	if !SameRequisites(ours, msk) {
		t.Fatal("spaces or case raised an alarm")
	}
	ours.OKTMO = "45378000"
	if SameRequisites(ours, msk) {
		t.Fatal("another OKTMO is the same")
	}
	if n := NormalizeRequisites(Requisites{KBK: " 182 1 08 ", Purpose: "  a \n b "}); n.KBK != "182108" || n.Purpose != "a b" {
		t.Fatalf("normalize: %+v", n)
	}
}

// Every KBK on the court's page is kept; the first is the default.
func TestParseInvoiceKeepsAllKBK(t *testing.T) {
	page := []byte(`<invoice recipient="X" kbk="18210801000011060110, 18210801000011050110" inn="1" kpp="2" bik="3" account="4" treasury="5" okato="6" bank="B" court="суд" documents="иска"></invoice>`)
	r, err := ParseInvoice(page)
	if err != nil {
		t.Fatal(err)
	}
	if r.KBK != "18210801000011060110" || len(r.KBKs) != 2 || r.KBKs[1] != "18210801000011050110" {
		t.Fatalf("%+v", r)
	}
}
