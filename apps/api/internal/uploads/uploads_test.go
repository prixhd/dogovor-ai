package uploads

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

var png = append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0}, 32)...)

func TestDetect(t *testing.T) {
	if ext, ct, ok := Detect(png); !ok || ext != ".png" || ct != "image/png" {
		t.Fatalf("png: %s %s %v", ext, ct, ok)
	}
	if ext, _, ok := Detect([]byte("\xff\xd8\xff\xe0rest")); !ok || ext != ".jpg" {
		t.Fatalf("jpeg: %s", ext)
	}
	if _, _, ok := Detect([]byte("<svg onload=alert(1)>")); ok {
		t.Fatal("svg/text must not pass")
	}
}

func TestLocalSaveOpen(t *testing.T) {
	ctx := context.Background()
	l := Local{Dir: t.TempDir()}
	name, err := l.Save(ctx, png)
	if err != nil || !strings.HasSuffix(name, ".png") || strings.ContainsAny(name, "/\\") {
		t.Fatalf("save: %q %v", name, err)
	}
	f, ct, err := l.Open(ctx, name)
	if err != nil || ct != "image/png" {
		t.Fatalf("open: %v %s", err, ct)
	}
	b, _ := io.ReadAll(f)
	_ = f.Close()
	if !bytes.Equal(b, png) {
		t.Fatal("content differs")
	}
	if _, err := l.Save(ctx, []byte("just text")); !errors.Is(err, ErrType) {
		t.Fatalf("text: %v", err)
	}
	if _, err := l.Save(ctx, append(append([]byte{}, png...), make([]byte, MaxSize)...)); !errors.Is(err, ErrTooBig) {
		t.Fatalf("big: %v", err)
	}
	for _, bad := range []string{"../etc/passwd", "a/b.png", "x.svg", ""} {
		if _, _, err := l.Open(ctx, bad); !errors.Is(err, ErrName) {
			t.Errorf("open %q: %v", bad, err)
		}
	}
}
