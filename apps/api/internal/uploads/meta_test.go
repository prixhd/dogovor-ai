package uploads

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/jpeg"
	pngenc "image/png"
	"testing"
)

func seg(marker byte, payload string) []byte {
	b := []byte{0xFF, marker, 0, 0}
	binary.BigEndian.PutUint16(b[2:], uint16(len(payload)+2))
	return append(b, payload...)
}

func TestStripJPEG(t *testing.T) {
	img := []byte{0xFF, 0xD8}
	img = append(img, seg(0xE0, "JFIF\x00\x01\x01")...)                 // APP0 JFIF: kept
	img = append(img, seg(0xE1, "Exif\x00\x00GPS 55.75N 37.61E")...)    // APP1 EXIF: dropped
	img = append(img, seg(0xE1, "http://ns.adobe.com/xap/1.0/ xmp")...) // APP1 XMP: dropped
	img = append(img, seg(0xE2, "ICC_PROFILE\x00profile")...)           // APP2 ICC: kept
	img = append(img, seg(0xFE, "camera owner Ivanov")...)              // COM: dropped
	img = append(img, seg(0xDB, "quant")...)                            // DQT: kept
	img = append(img, 0xFF, 0xDA, 0x00, 0x04, 0x01, 0x02)               // SOS header
	img = append(img, []byte("scan\xFF\x00data")...)                    // entropy data
	img = append(img, 0xFF, 0xD9)
	out, err := StripMetadata(img)
	if err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{"GPS", "xap", "Ivanov"} {
		if bytes.Contains(out, []byte(gone)) {
			t.Errorf("%q left in JPEG", gone)
		}
	}
	for _, kept := range []string{"JFIF", "ICC_PROFILE", "quant", "scan\xFF\x00data"} {
		if !bytes.Contains(out, []byte(kept)) {
			t.Errorf("%q lost", kept)
		}
	}
	if !bytes.HasPrefix(out, []byte{0xFF, 0xD8}) || !bytes.HasSuffix(out, []byte{0xFF, 0xD9}) {
		t.Error("JPEG frame broken")
	}
	if _, err := StripMetadata([]byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x40, 'x'}); err == nil {
		t.Error("truncated JPEG accepted")
	}
}

func chunk(typ, data string) []byte {
	b := make([]byte, 8)
	binary.BigEndian.PutUint32(b, uint32(len(data)))
	copy(b[4:], typ)
	b = append(b, data...)
	crc := crc32.ChecksumIEEE(append([]byte(typ), data...))
	return binary.BigEndian.AppendUint32(b, crc)
}

func TestStripPNG(t *testing.T) {
	img := []byte("\x89PNG\r\n\x1a\n")
	img = append(img, chunk("IHDR", "0123456789abc")...)
	img = append(img, chunk("tEXt", "Author\x00Ivanov")...)
	img = append(img, chunk("eXIf", "GPS 55.75N")...)
	img = append(img, chunk("iTXt", "XML:com.adobe.xmp\x00\x00\x00\x00\x00xmp")...)
	img = append(img, chunk("tIME", "1234567")...)
	img = append(img, chunk("IDAT", "pixels")...)
	img = append(img, chunk("IEND", "")...)
	out, err := StripMetadata(img)
	if err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{"tEXt", "eXIf", "iTXt", "tIME", "Ivanov", "GPS"} {
		if bytes.Contains(out, []byte(gone)) {
			t.Errorf("%q left in PNG", gone)
		}
	}
	for _, kept := range []string{"IHDR", "IDAT", "pixels", "IEND"} {
		if !bytes.Contains(out, []byte(kept)) {
			t.Errorf("%q lost", kept)
		}
	}
	if _, err := StripMetadata(append([]byte("\x89PNG\r\n\x1a\n"), 0, 0, 1, 0, 'I', 'D')); err == nil {
		t.Error("truncated PNG accepted")
	}
}

func riffChunk(typ, data string) []byte {
	b := []byte(typ)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(data)))
	b = append(b, data...)
	if len(data)%2 == 1 {
		b = append(b, 0)
	}
	return b
}

func TestStripWebP(t *testing.T) {
	vp8x := string([]byte{0x0C, 0, 0, 0, 1, 0, 0, 1, 0, 0}) // flags: EXIF (0x08) and XMP (0x04)
	body := []byte("WEBP")
	body = append(body, riffChunk("VP8X", vp8x)...)
	body = append(body, riffChunk("VP8 ", "frame")...)
	body = append(body, riffChunk("EXIF", "GPS 55.75N")...)
	body = append(body, riffChunk("XMP ", "Ivanov")...)
	img := append([]byte("RIFF"), binary.LittleEndian.AppendUint32(nil, uint32(len(body)))...)
	img = append(img, body...)
	out, err := StripMetadata(img)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out, []byte("GPS")) || bytes.Contains(out, []byte("Ivanov")) || bytes.Contains(out, []byte("EXIF")) {
		t.Fatalf("metadata left in WebP: %q", out)
	}
	if !bytes.Contains(out, []byte("frame")) {
		t.Fatal("image data lost")
	}
	if size := binary.LittleEndian.Uint32(out[4:8]); int(size) != len(out)-8 {
		t.Fatalf("RIFF size %d, file %d", size, len(out))
	}
	if flags := out[20]; flags&0x0C != 0 {
		t.Fatalf("VP8X still announces metadata: %#x", flags)
	}
}

func TestStripLeavesGIF(t *testing.T) {
	gif := []byte("GIF89a......")
	out, err := StripMetadata(gif)
	if err != nil || !bytes.Equal(out, gif) {
		t.Fatalf("gif: %v", err)
	}
}

func TestStrippedRealImagesStillDecode(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 8, 8))
	var jb, pb bytes.Buffer
	if err := jpeg.Encode(&jb, src, nil); err != nil {
		t.Fatal(err)
	}
	if err := pngenc.Encode(&pb, src); err != nil {
		t.Fatal(err)
	}
	j := append(append([]byte{0xFF, 0xD8}, seg(0xE1, "Exif\x00\x00GPS")...), jb.Bytes()[2:]...)
	p := pb.Bytes()
	p = append(append(append([]byte{}, p[:33]...), chunk("tEXt", "GPS\x00here")...), p[33:]...) // after IHDR
	for name, img := range map[string][]byte{"jpeg": j, "png": p} {
		out, err := StripMetadata(img)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if bytes.Contains(out, []byte("GPS")) {
			t.Fatalf("%s: metadata left", name)
		}
		if _, _, err := image.Decode(bytes.NewReader(out)); err != nil {
			t.Fatalf("%s no longer decodes: %v", name, err)
		}
	}
}
