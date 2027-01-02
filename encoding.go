package main

import (
	"bytes"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

var utf8BOM = []byte{0xef, 0xbb, 0xbf}
var xmlEncodingRx = regexp.MustCompile(`^<\?xml[^>]*?\sencoding\s*=\s*["']([^"']+)["']`)

func isWindows1251(name string) bool {
	return strings.EqualFold(name, "windows-1251") || strings.EqualFold(name, "cp1251")
}

// XML names its encoding. A table is Windows-1251 only when it is not valid
// UTF-8 and the remaining bytes make up Cyrillic words.
func detectEncoding(b []byte) string {
	b = bytes.TrimSpace(bytes.TrimPrefix(b, utf8BOM))
	valid := utf8.Valid(b)
	if len(b) > 0 && b[0] == '<' {
		declared := xmlEncodingRx.FindSubmatch(b[:min(len(b), 512)])
		if declared != nil && isWindows1251(string(declared[1])) && (!valid || isASCII(b)) {
			return "windows-1251"
		}
		return "utf-8"
	}
	if !valid && cyrillic1251(b) {
		return "windows-1251"
	}
	return "utf-8"
}

func isASCII(b []byte) bool {
	return !bytes.ContainsFunc(b, func(r rune) bool { return r >= utf8.RuneSelf })
}

// Damaged UTF-8 and western code pages also fail the UTF-8 check. The former
// turns into symbols between letters, the latter into lone letters in Latin words.
func cyrillic1251(b []byte) bool {
	letter := func(i int) bool {
		return i >= 0 && i < len(b) && b[i] >= utf8.RuneSelf && unicode.Is(unicode.Cyrillic, charmap.Windows1251.DecodeByte(b[i]))
	}
	letters, joined, symbols := 0, 0, 0
	for i, c := range b {
		switch {
		case c < utf8.RuneSelf:
		case letter(i):
			letters++
			if letter(i-1) || letter(i+1) {
				joined++
			}
		case !strings.ContainsRune("\u00a0«»„“”‘’–—…•·№°±×€™®©", charmap.Windows1251.DecodeByte(c)):
			symbols++
		}
	}
	return letters > 0 && joined*10 >= letters*7 && symbols*20 <= letters
}
