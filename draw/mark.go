package draw

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
	"os"
)

/* Every picture says in itself that an AI made it, in the form other programs read (XMP, IPTC's digital source type).
   Other text the runner left in the file is taken out, so that a picture passed on does not carry the words asked for. */

const xmp = `<?xpacket begin="` + "\ufeff" + `" id="W5M0MpCehiHzreSzNTczkc9d"?><x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><rdf:Description rdf:about="" xmlns:Iptc4xmpExt="http://iptc.org/std/Iptc4xmpExt/2008-02-29/" Iptc4xmpExt:DigitalSourceType="http://cv.iptc.org/newscodes/digitalsourcetype/trainedAlgorithmicMedia"/></rdf:RDF></x:xmpmeta><?xpacket end="w"?>`

const pngStart = "\x89PNG\r\n\x1a\n"

var errNotPNG = errors.New("not a PNG picture")

// Mark writes that note into the PNG at path, in place of any text it held.
func Mark(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(b) < len(pngStart) || string(b[:len(pngStart)]) != pngStart {
		return errNotPNG
	}
	out := []byte(pngStart)
	ended := false
	for at := len(pngStart); at < len(b) && !ended; {
		if at+12 > len(b) {
			return errNotPNG
		}
		n := int(binary.BigEndian.Uint32(b[at:]))
		if n < 0 || n > len(b)-at-12 {
			return errNotPNG
		}
		kind := string(b[at+4 : at+8])
		switch kind {
		case "tEXt", "zTXt", "iTXt", "eXIf":
		default:
			out = append(out, b[at:at+12+n]...)
		}
		if kind == "IHDR" {
			// keyword, then no compression, no language and no translated keyword
			out = append(out, chunk("iTXt", "XML:com.adobe.xmp\x00\x00\x00\x00\x00"+xmp)...)
		}
		ended = kind == "IEND"
		at += 12 + n
	}
	if !ended {
		return errNotPNG
	}
	return os.WriteFile(path, out, 0o644)
}

func chunk(kind, data string) []byte {
	c := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	c = append(c, kind+data...)
	return binary.BigEndian.AppendUint32(c, crc32.ChecksumIEEE(c[4:]))
}
