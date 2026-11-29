package uploads

import (
	"bytes"
	"encoding/binary"
	"errors"
)

// ErrBroken means the image structure could not be parsed.
var ErrBroken = errors.New("broken image")

// StripMetadata removes metadata that can reveal where, when and by whom a
// picture was taken (EXIF with GPS, XMP, comments, text, embedded extra
// images and anything after the end of the image) without re-encoding the
// pixels. Each format keeps only the parts needed to show the picture.
func StripMetadata(data []byte) ([]byte, error) {
	switch ext, _, _ := Detect(data); ext {
	case ".jpg":
		return stripJPEG(data)
	case ".png":
		return stripPNG(data)
	case ".webp":
		return stripWebP(data)
	case ".gif":
		return stripGIF(data)
	}
	return nil, ErrType
}

// keepJPEGApp reports whether an APPn/COM segment is needed for display:
// JFIF (APP0), the ICC colour profile (APP2) and the Adobe colour transform
// (APP14). EXIF/XMP (APP1), MPF extra images (APP2), maker data and
// comments go.
func keepJPEGApp(marker byte, payload []byte) bool {
	switch marker {
	case 0xE0:
		return bytes.HasPrefix(payload, []byte("JFIF\x00"))
	case 0xE2:
		return bytes.HasPrefix(payload, []byte("ICC_PROFILE\x00"))
	case 0xEE:
		return bytes.HasPrefix(payload, []byte("Adobe"))
	}
	return false
}

func stripJPEG(d []byte) ([]byte, error) {
	out := bytes.NewBuffer(make([]byte, 0, len(d)))
	out.Write(d[:2]) // SOI
	i := 2
	for i < len(d) {
		if d[i] != 0xFF || i+1 >= len(d) {
			return nil, ErrBroken
		}
		marker := d[i+1]
		switch {
		case marker == 0xFF: // fill byte
			i++
			continue
		case marker == 0xD9: // EOI: anything after it (motion photos, extra JPEGs) is dropped
			out.Write(d[i : i+2])
			return out.Bytes(), nil
		case marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7): // TEM, RSTn: no length
			out.Write(d[i : i+2])
			i += 2
			continue
		}
		if i+4 > len(d) {
			return nil, ErrBroken
		}
		n := int(binary.BigEndian.Uint16(d[i+2:]))
		if n < 2 || i+2+n > len(d) {
			return nil, ErrBroken
		}
		end := i + 2 + n
		if marker == 0xFE || (marker >= 0xE0 && marker <= 0xEF) {
			if keepJPEGApp(marker, d[i+4:end]) {
				out.Write(d[i:end])
			}
			i = end
			continue
		}
		out.Write(d[i:end])
		i = end
		if marker == 0xDA { // start of scan: entropy-coded data up to the next real marker
			j := i
			for j+1 < len(d) && (d[j] != 0xFF || d[j+1] == 0x00 || (d[j+1] >= 0xD0 && d[j+1] <= 0xD7)) {
				j++
			}
			if j+1 >= len(d) {
				return nil, ErrBroken
			}
			out.Write(d[i:j])
			i = j
		}
	}
	return nil, ErrBroken // no EOI
}

// pngKeep lists the chunks needed to show a PNG (including colour and APNG
// animation); text, time, EXIF and unknown private chunks are dropped.
var pngKeep = map[string]bool{
	"IHDR": true, "PLTE": true, "IDAT": true, "IEND": true, "tRNS": true,
	"cHRM": true, "gAMA": true, "iCCP": true, "sBIT": true, "sRGB": true, "cICP": true,
	"bKGD": true, "pHYs": true, "acTL": true, "fcTL": true, "fdAT": true,
}

func stripPNG(d []byte) ([]byte, error) {
	out := bytes.NewBuffer(make([]byte, 0, len(d)))
	out.Write(d[:8])
	for i := 8; i < len(d); {
		if i+12 > len(d) {
			return nil, ErrBroken
		}
		n := uint64(binary.BigEndian.Uint32(d[i:]))
		if uint64(i)+12+n > uint64(len(d)) {
			return nil, ErrBroken
		}
		end := i + 12 + int(n)
		typ := string(d[i+4 : i+8])
		if pngKeep[typ] {
			out.Write(d[i:end])
		}
		if typ == "IEND" { // nothing after the end
			return out.Bytes(), nil
		}
		i = end
	}
	return nil, ErrBroken // no IEND
}

// webpKeep lists the chunks needed to show a WebP (still or animated).
var webpKeep = map[string]bool{"VP8 ": true, "VP8L": true, "VP8X": true, "ALPH": true, "ANIM": true, "ANMF": true, "ICCP": true}

// stripWebP keeps the image chunks, clears the EXIF/XMP flags in VP8X and
// drops anything past the RIFF size.
func stripWebP(d []byte) ([]byte, error) {
	size := uint64(binary.LittleEndian.Uint32(d[4:8])) + 8
	if size > uint64(len(d)) {
		return nil, ErrBroken
	}
	d = d[:size]
	out := bytes.NewBuffer(make([]byte, 0, len(d)))
	out.Write(d[:12]) // RIFF, size (fixed below), WEBP
	for i := 12; i < len(d); {
		if i+8 > len(d) {
			return nil, ErrBroken
		}
		typ := string(d[i : i+4])
		n := uint64(binary.LittleEndian.Uint32(d[i+4:]))
		if uint64(i)+8+n+n%2 > uint64(len(d)) {
			return nil, ErrBroken
		}
		end := i + 8 + int(n+n%2)
		if webpKeep[typ] {
			c := append([]byte(nil), d[i:end]...)
			if typ == "VP8X" && n > 0 {
				c[8] &^= 0x08 | 0x04 // EXIF and XMP present
			}
			out.Write(c)
		}
		i = end
	}
	b := out.Bytes()
	binary.LittleEndian.PutUint32(b[4:8], uint32(len(b)-8)) //nolint:gosec // bounded by MaxSize
	return b, nil
}

// stripGIF drops comment and plain-text extensions and application
// extensions other than animation looping (XMP lives there), and anything
// after the trailer.
func stripGIF(d []byte) ([]byte, error) {
	if len(d) < 13 {
		return nil, ErrBroken
	}
	out := bytes.NewBuffer(make([]byte, 0, len(d)))
	i := 13
	if d[10]&0x80 != 0 { // global colour table
		i += 3 << (d[10]&0x07 + 1)
	}
	if i > len(d) {
		return nil, ErrBroken
	}
	out.Write(d[:i])
	// subBlocks returns the end of a chain of data sub-blocks starting at j.
	subBlocks := func(j int) (int, error) {
		for {
			if j >= len(d) {
				return 0, ErrBroken
			}
			n := int(d[j])
			j++
			if n == 0 {
				return j, nil
			}
			j += n
		}
	}
	for i < len(d) {
		switch d[i] {
		case 0x3B: // trailer
			out.WriteByte(0x3B)
			return out.Bytes(), nil
		case 0x2C: // image descriptor
			if i+10 > len(d) {
				return nil, ErrBroken
			}
			j := i + 10
			if d[i+9]&0x80 != 0 { // local colour table
				j += 3 << (d[i+9]&0x07 + 1)
			}
			j++ // LZW minimum code size
			end, err := subBlocks(j)
			if err != nil {
				return nil, err
			}
			out.Write(d[i:end])
			i = end
		case 0x21: // extension
			if i+2 > len(d) {
				return nil, ErrBroken
			}
			label := d[i+1]
			end, err := subBlocks(i + 2)
			if err != nil {
				return nil, err
			}
			keep := label == 0xF9 // graphic control (frame timing, transparency)
			if label == 0xFF && i+14 <= len(d) && d[i+2] == 11 {
				app := string(d[i+3 : i+14])
				keep = app == "NETSCAPE2.0" || app == "ANIMEXTS1.0"
			}
			if keep {
				out.Write(d[i:end])
			}
			i = end
		default:
			return nil, ErrBroken
		}
	}
	return nil, ErrBroken // no trailer
}
