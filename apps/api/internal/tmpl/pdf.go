package tmpl

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// ErrPDFBusy is returned when every conversion slot stayed taken for the
// whole wait: the server is busy, try again later.
var ErrPDFBusy = errors.New("pdf export busy")

// Each conversion runs a LibreOffice process (about 150-250 MB), so only a
// few run at once; the rest wait up to pdfWait for a slot.
var (
	pdfSlots   = make(chan struct{}, 2)
	pdfWait    = 20 * time.Second
	pdfTimeout = 30 * time.Second // one conversion
)

// SetPDFConcurrency sets how many conversions run at once (PDF_CONCURRENCY).
// Call it at startup, before serving; n < 1 keeps the current value.
func SetPDFConcurrency(n int) {
	if n >= 1 {
		pdfSlots = make(chan struct{}, n)
	}
}

// setPDFLimits replaces the limits in tests and returns a restore function.
func setPDFLimits(n int, wait time.Duration) func() {
	slots, w := pdfSlots, pdfWait
	pdfSlots, pdfWait = make(chan struct{}, n), wait
	return func() { pdfSlots, pdfWait = slots, w }
}

// acquirePDF takes a conversion slot; the returned function frees it.
func acquirePDF(ctx context.Context) (func(), error) {
	slots := pdfSlots
	t := time.NewTimer(pdfWait)
	defer t.Stop()
	select {
	case slots <- struct{}{}:
		return func() { <-slots }, nil
	case <-t.C:
		return nil, ErrPDFBusy
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// ErrPDFUnavailable is returned when LibreOffice is not installed.
var ErrPDFUnavailable = errors.New("pdf export unavailable: libreoffice not installed")

// PDFAvailable reports whether LibreOffice is on PATH.
func PDFAvailable() bool {
	_, err := soffice()
	return err == nil
}

func soffice() (string, error) {
	for _, name := range []string{"soffice", "libreoffice"} {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
	}
	return "", ErrPDFUnavailable
}

// ConvertPDF converts DOCX bytes to PDF via headless LibreOffice in a
// throwaway directory with a hard timeout.
func ConvertPDF(ctx context.Context, docx []byte) ([]byte, error) {
	release, err := acquirePDF(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	bin, err := soffice()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "dogovor-pdf-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	in := filepath.Join(dir, "doc.docx")
	if err := os.WriteFile(in, docx, 0o600); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, pdfTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--headless", "--norestore", "-env:UserInstallation=file://"+dir+"/profile",
		"--convert-to", "pdf", "--outdir", dir, in)
	cmd.Args, cmd.Path = lowPriority(cmd.Args, cmd.Path)
	killTree(cmd)
	// After a kill, stop waiting for output pipes a stray process may hold.
	cmd.WaitDelay = 2 * time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, errors.New("pdf conversion failed")
	}
	return os.ReadFile(filepath.Join(dir, "doc.pdf"))
}

// lowPriority runs the converter through `nice -n 10` when nice is present:
// a conversion takes a whole core for a second or more, and under load the
// site and the API must get the CPU first (docs/load-test.md). nice replaces
// itself with the converter, so cancelling the context still kills it.
func lowPriority(args []string, path string) ([]string, string) {
	nice, err := exec.LookPath("nice")
	if err != nil {
		return args, path
	}
	return append([]string{nice, "-n", "10", path}, args[1:]...), nice
}
