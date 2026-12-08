package imaging

import "encoding/binary"

// maxJPEGSegments acota el recorrido de segmentos ante ficheros manipulados.
const maxJPEGSegments = 64

// JPEGOrientation devuelve la orientación EXIF (1..8) de un JPEG, o 1 si no
// la tiene o el EXIF está corrupto. Solo lee cabeceras, con comprobación de
// límites en cada acceso (es objetivo de fuzzing).
func JPEGOrientation(b []byte) int {
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return 1
	}
	pos := 2
	for range maxJPEGSegments {
		if pos+4 > len(b) || b[pos] != 0xFF {
			return 1
		}
		marker := b[pos+1]
		if marker == 0xDA || marker == 0xD9 { // inicio de datos o fin de imagen
			return 1
		}
		size := int(binary.BigEndian.Uint16(b[pos+2:]))
		if size < 2 || pos+2+size > len(b) {
			return 1
		}
		seg := b[pos+4 : pos+2+size]
		if marker == 0xE1 && len(seg) > 6 && string(seg[:6]) == "Exif\x00\x00" {
			return tiffOrientation(seg[6:])
		}
		pos += 2 + size
	}
	return 1
}

// tiffOrientation lee la etiqueta 0x0112 del IFD0 de una cabecera TIFF.
func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	if bo.Uint16(t[2:]) != 42 {
		return 1
	}
	ifd := int(bo.Uint32(t[4:]))
	if ifd < 8 || ifd+2 > len(t) {
		return 1
	}
	n := int(bo.Uint16(t[ifd:]))
	for i := range n {
		e := ifd + 2 + i*12
		if e+12 > len(t) {
			return 1
		}
		if bo.Uint16(t[e:]) != 0x0112 {
			continue
		}
		if bo.Uint16(t[e+2:]) != 3 { // SHORT
			return 1
		}
		if o := int(bo.Uint16(t[e+8:])); o >= 1 && o <= 8 {
			return o
		}
		return 1
	}
	return 1
}
