package tmpl

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// With every conversion slot taken, a new request waits a bounded time and
// then reports ErrPDFBusy instead of starting another LibreOffice.
func TestConvertPDFBusyWhenSlotsTaken(t *testing.T) {
	restore := setPDFLimits(1, 50*time.Millisecond)
	defer restore()
	pdfSlots <- struct{}{} // a conversion in progress
	defer func() { <-pdfSlots }()

	start := time.Now()
	_, err := ConvertPDF(context.Background(), []byte("docx"))
	if !errors.Is(err, ErrPDFBusy) {
		t.Fatalf("err = %v, want ErrPDFBusy", err)
	}
	if d := time.Since(start); d < 40*time.Millisecond || d > time.Second {
		t.Fatalf("waited %v, want about the wait limit", d)
	}
}

// A cancelled request stops waiting at once.
func TestConvertPDFStopsWaitingOnCancel(t *testing.T) {
	restore := setPDFLimits(1, time.Minute)
	defer restore()
	pdfSlots <- struct{}{}
	defer func() { <-pdfSlots }()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, err := ConvertPDF(ctx, []byte("docx")); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context deadline", err)
	}
}

// A free slot is released after the conversion, whatever its result.
func TestConvertPDFReleasesSlot(t *testing.T) {
	restore := setPDFLimits(1, 50*time.Millisecond)
	defer restore()
	for i := 0; i < 3; i++ {
		if _, err := ConvertPDF(context.Background(), []byte("not a docx")); errors.Is(err, ErrPDFBusy) {
			t.Fatalf("run %d: slot was not released", i)
		}
	}
}

func TestSetPDFConcurrencyIgnoresNonPositive(t *testing.T) {
	restore := setPDFLimits(3, time.Second)
	defer restore()
	SetPDFConcurrency(0)
	if cap(pdfSlots) != 3 {
		t.Fatalf("cap = %d, want 3 kept", cap(pdfSlots))
	}
	SetPDFConcurrency(5)
	if cap(pdfSlots) != 5 {
		t.Fatalf("cap = %d, want 5", cap(pdfSlots))
	}
}

func TestLowPriorityWrapsWithNice(t *testing.T) {
	args, path := lowPriority([]string{"/usr/bin/soffice", "--headless", "x.docx"}, "/usr/bin/soffice")
	if !strings.HasSuffix(path, "nice") {
		t.Skip("nice is not installed here")
	}
	want := []string{path, "-n", "10", "/usr/bin/soffice", "--headless", "x.docx"}
	if strings.Join(args, " ") != strings.Join(want, " ") {
		t.Fatalf("args = %q, want %q", args, want)
	}
}
