package tmpl

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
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

// LibreOffice's launcher starts soffice.bin as a child. When a conversion
// hangs, the timeout must kill the whole process tree and free the slot;
// otherwise the child keeps the output pipe open and the slot stays taken.
func TestConvertPDFTimeoutKillsChildProcesses(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "child.pid")
	// A launcher that starts a hanging child holding stderr, like oosplash.
	// The pid goes to a temporary file first: a timeout between creating the
	// file and writing it must not leave an empty pid file behind.
	script := "#!/bin/sh\nsleep 60 &\necho $! > " + pidFile + ".tmp && mv " + pidFile + ".tmp " + pidFile + "\nwait\n"
	if err := os.WriteFile(filepath.Join(dir, "soffice"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	restore := setPDFLimits(1, time.Second)
	defer restore()
	oldTimeout := pdfTimeout
	// Long enough for a loaded machine to start the launcher and write the
	// child's pid; a shorter one killed it before the pid existed.
	pdfTimeout = 1500 * time.Millisecond
	defer func() { pdfTimeout = oldTimeout }()

	start := time.Now()
	if _, err := ConvertPDF(context.Background(), []byte("docx")); err == nil {
		t.Fatal("want an error from the hanging conversion")
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("ConvertPDF returned after %v: the child kept it waiting", d)
	}
	// The slot is free again.
	release, err := acquirePDF(context.Background())
	if err != nil {
		t.Fatalf("slot still taken: %v", err)
	}
	release()
	// And the child is gone.
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 0 {
		// Kill(0, …) would signal this test's own process group.
		t.Fatalf("bad child pid %q", raw)
	}
	// The kill is asynchronous: give the child up to two seconds to go.
	deadline := time.Now().Add(2 * time.Second)
	for syscall.Kill(pid, 0) == nil && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if syscall.Kill(pid, 0) == nil {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		t.Fatalf("child %d survived the timeout", pid)
	}
}

func TestPDFSeedIsPrivatePerConversion(t *testing.T) {
	dir := t.TempDir()
	seed := t.TempDir()
	if err := os.WriteFile(filepath.Join(seed, "initial"), []byte("clean"), 0600); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
set -eu
for arg in "$@"; do
 case "$arg" in -env:UserInstallation=file://*) profile=${arg#*file://};; esac
done
test "$(cat "$profile/initial")" = clean
echo dirty > "$profile/initial"
echo %PDF-test > "$profile/../doc.pdf"
`
	if err := os.WriteFile(filepath.Join(dir, "soffice"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PDF_PROFILE_SEED", seed)
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	for i := 0; i < 2; i++ {
		pdf, wait, err := ConvertPDFTimed(context.Background(), []byte("test"))
		if err != nil || wait < 0 || string(pdf) != "%PDF-test\n" {
			t.Fatal(err, wait)
		}
	}
}
