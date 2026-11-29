package uploads

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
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

func TestStripGIF(t *testing.T) {
	var gb bytes.Buffer
	pal := image.NewPaletted(image.Rect(0, 0, 4, 4), color.Palette{color.Black, color.White})
	if err := gif.Encode(&gb, pal, nil); err != nil {
		t.Fatal(err)
	}
	g := gb.Bytes()
	comment := append([]byte{0x21, 0xFE, 10}, "GPS 55.75N"...)
	comment = append(comment, 0)
	xmp := append([]byte{0x21, 0xFF, 11}, "XMP DataXMP"...)
	xmp = append(append(xmp, 6), "Ivanov"...)
	xmp = append(xmp, 0)
	loop := []byte{0x21, 0xFF, 11, 'N', 'E', 'T', 'S', 'C', 'A', 'P', 'E', '2', '.', '0', 3, 1, 0, 0, 0}
	// Header, screen descriptor and global colour table, then our extensions.
	head := 13 + 3<<(g[10]&0x07+1)
	img := append(append(append(append(append([]byte{}, g[:head]...), comment...), xmp...), loop...), g[head:]...)
	img = append(img, "trailing secret"...)
	out, err := StripMetadata(img)
	if err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{"GPS", "Ivanov", "XMP DataXMP", "trailing secret"} {
		if bytes.Contains(out, []byte(gone)) {
			t.Errorf("%q left in GIF", gone)
		}
	}
	if !bytes.Contains(out, []byte("NETSCAPE2.0")) {
		t.Error("animation looping lost")
	}
	if _, err := gif.Decode(bytes.NewReader(out)); err != nil {
		t.Fatalf("GIF no longer decodes: %v", err)
	}
}

func TestStripJPEGAfterScans(t *testing.T) {
	img := []byte{0xFF, 0xD8}
	img = append(img, seg(0xE2, "MPF\x00secondary image index")...) // APP2 MPF: dropped
	img = append(img, seg(0xEE, "Adobe\x00\x64")...)                // APP14 Adobe: kept
	img = append(img, 0xFF, 0xDA, 0x00, 0x04, 0x01, 0x02)
	img = append(img, []byte("scan1\xFF\xD0more")...)                // RST inside scan data
	img = append(img, seg(0xE1, "Exif\x00\x00GPS between scans")...) // metadata between progressive scans
	img = append(img, seg(0xC4, "huffman")...)
	img = append(img, 0xFF, 0xDA, 0x00, 0x04, 0x01, 0x02)
	img = append(img, []byte("scan2")...)
	img = append(img, 0xFF, 0xD9)
	img = append(img, []byte("\xFF\xD8 second JPEG with GPS, motion photo mp4")...)
	out, err := StripMetadata(img)
	if err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{"MPF", "GPS", "motion photo"} {
		if bytes.Contains(out, []byte(gone)) {
			t.Errorf("%q left in JPEG", gone)
		}
	}
	for _, kept := range []string{"Adobe", "scan1\xFF\xD0more", "huffman", "scan2"} {
		if !bytes.Contains(out, []byte(kept)) {
			t.Errorf("%q lost", kept)
		}
	}
	if !bytes.HasSuffix(out, []byte{0xFF, 0xD9}) {
		t.Error("output must end at EOI")
	}
	if _, err := StripMetadata([]byte{0xFF, 0xD8, 0xFF, 0xDA, 0x00, 0x04, 1, 2, 'x'}); err == nil {
		t.Error("JPEG without EOI accepted")
	}
}

func TestStripPNGTailAndPrivateChunks(t *testing.T) {
	img := []byte("\x89PNG\r\n\x1a\n")
	img = append(img, chunk("IHDR", "0123456789abc")...)
	img = append(img, chunk("prVt", "Ivanov private")...)
	img = append(img, chunk("IDAT", "pixels")...)
	img = append(img, chunk("IEND", "")...)
	img = append(img, "appended zip with GPS"...)
	out, err := StripMetadata(img)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out, []byte("Ivanov")) || bytes.Contains(out, []byte("GPS")) {
		t.Fatalf("private chunk or tail left: %q", out)
	}
	if !bytes.HasSuffix(out, chunk("IEND", "")) {
		t.Fatal("output must end at IEND")
	}
}

func TestStripWebPTail(t *testing.T) {
	body := append([]byte("WEBP"), riffChunk("VP8 ", "frame")...)
	img := append([]byte("RIFF"), binary.LittleEndian.AppendUint32(nil, uint32(len(body)))...)
	img = append(append(img, body...), "tail GPS"...)
	out, err := StripMetadata(img)
	if err != nil || bytes.Contains(out, []byte("GPS")) {
		t.Fatalf("tail left: %q %v", out, err)
	}
}

func FuzzStripMetadata(f *testing.F) {
	f.Add([]byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x04, 'a', 'b', 0xFF, 0xD9})
	f.Add([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x00IEND\x00\x00\x00\x00"))
	f.Add([]byte("RIFF\x0c\x00\x00\x00WEBPVP8 \x00\x00\x00\x00"))
	f.Add([]byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;"))
	f.Fuzz(func(t *testing.T, data []byte) {
		out, err := StripMetadata(data)
		if err == nil && len(out) > len(data) {
			t.Fatalf("output grew: %d > %d", len(out), len(data))
		}
	})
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
