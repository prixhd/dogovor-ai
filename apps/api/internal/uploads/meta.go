package uploads

import (
	"bytes"
	"encoding/binary"
	"errors"
)

// ErrBroken means the image structure could not be parsed.
var ErrBroken = errors.New("broken image")

// StripMetadata removes metadata that can reveal where, when and by whom a
// picture was taken (EXIF with GPS, XMP, comments, text chunks) without
// re-encoding the pixels. GIF has no such metadata and is returned as is.
func StripMetadata(data []byte) ([]byte, error) {
	switch ext, _, _ := Detect(data); ext {
	case ".jpg":
		return stripJPEG(data)
	case ".png":
		return stripPNG(data)
	case ".webp":
		return stripWebP(data)
	case ".gif":
		return data, nil
	}
	return nil, ErrType
}

// stripJPEG drops APP1 and APP3–APP15 segments (EXIF, XMP, maker data) and
// comments. APP0 (JFIF), APP2 (ICC colour profile) and APP14 (Adobe colour
// transform) stay: without them colours change.
func stripJPEG(d []byte) ([]byte, error) {
	out := bytes.NewBuffer(make([]byte, 0, len(d)))
	out.Write(d[:2]) // SOI
	i := 2
	for {
		for i < len(d) && d[i] == 0xFF && i+1 < len(d) && d[i+1] == 0xFF {
			i++ // fill bytes
		}
		if i+4 > len(d) || d[i] != 0xFF {
			return nil, ErrBroken
		}
		marker := d[i+1]
		if marker == 0xD9 { // EOI without a scan
			out.Write(d[i:])
			return out.Bytes(), nil
		}
		n := int(binary.BigEndian.Uint16(d[i+2:]))
		if n < 2 || i+2+n > len(d) {
			return nil, ErrBroken
		}
		if marker == 0xDA { // start of scan: the rest is image data
			out.Write(d[i:])
			return out.Bytes(), nil
		}
		drop := marker == 0xFE || marker == 0xE1 || (marker >= 0xE3 && marker <= 0xEF && marker != 0xEE)
		if !drop {
			out.Write(d[i : i+2+n])
		}
		i += 2 + n
	}
}

var pngDrop = map[string]bool{"tEXt": true, "iTXt": true, "zTXt": true, "eXIf": true, "tIME": true}

func stripPNG(d []byte) ([]byte, error) {
	out := bytes.NewBuffer(make([]byte, 0, len(d)))
	out.Write(d[:8])
	for i := 8; i < len(d); {
		if i+12 > len(d) {
			return nil, ErrBroken
		}
		n := int(binary.BigEndian.Uint32(d[i:]))
		end := i + 12 + n
		if n < 0 || end > len(d) {
			return nil, ErrBroken
		}
		if !pngDrop[string(d[i+4:i+8])] {
			out.Write(d[i:end])
		}
		i = end
	}
	return out.Bytes(), nil
}

// stripWebP drops EXIF and XMP chunks and clears their flags in VP8X.
func stripWebP(d []byte) ([]byte, error) {
	out := bytes.NewBuffer(make([]byte, 0, len(d)))
	out.Write(d[:12]) // RIFF, size (fixed below), WEBP
	for i := 12; i < len(d); {
		if i+8 > len(d) {
			return nil, ErrBroken
		}
		typ := string(d[i : i+4])
		n := int(binary.LittleEndian.Uint32(d[i+4:]))
		end := i + 8 + n + n%2
		if n < 0 || end > len(d) {
			return nil, ErrBroken
		}
		switch typ {
		case "EXIF", "XMP ":
		case "VP8X":
			c := append([]byte(nil), d[i:end]...)
			if n > 0 {
				c[8] &^= 0x08 | 0x04
			}
			out.Write(c)
		default:
			out.Write(d[i:end])
		}
		i = end
	}
	b := out.Bytes()
	binary.LittleEndian.PutUint32(b[4:8], uint32(len(b)-8)) //nolint:gosec // bounded by MaxSize
	return b, nil
}
