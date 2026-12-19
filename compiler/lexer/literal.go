package lexer

import (
	"strings"
	"unicode/utf8"
)

// DecodeString returns the value of a string literal token's text
// (including quotes). Invalid escapes, already reported by Lex, decode to
// U+FFFD.
func DecodeString(text string) string {
	text = strings.TrimPrefix(text, "\"")
	text = strings.TrimSuffix(text, "\"")
	return decode(text)
}

// DecodeChar returns the value of a character literal token's text. Invalid
// literals, already reported by Lex, decode to U+FFFD.
func DecodeChar(text string) rune {
	text = strings.TrimPrefix(text, "'")
	text = strings.TrimSuffix(text, "'")
	s := decode(text)
	r, size := utf8.DecodeRuneInString(s)
	if size == 0 || size != len(s) {
		return utf8.RuneError
	}
	return r
}

func decode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] != '\\' || i+1 >= len(s) {
			r, size := utf8.DecodeRuneInString(s[i:])
			b.WriteRune(r)
			i += size
			continue
		}
		i++
		switch s[i] {
		case 'n':
			b.WriteByte('\n')
			i++
		case 'r':
			b.WriteByte('\r')
			i++
		case 't':
			b.WriteByte('\t')
			i++
		case '\\', '"', '\'':
			b.WriteByte(s[i])
			i++
		case '0':
			b.WriteByte(0)
			i++
		case 'x':
			if i+2 < len(s) && isDigit(s[i+1], 16) && isDigit(s[i+2], 16) {
				v := hexVal(s[i+1])*16 + hexVal(s[i+2])
				if v <= 0x7F {
					b.WriteByte(v)
				} else {
					b.WriteRune(utf8.RuneError)
				}
				i += 3
			} else {
				b.WriteRune(utf8.RuneError)
				i++
			}
		case 'u':
			end := strings.IndexByte(s[i:], '}')
			if i+1 < len(s) && s[i+1] == '{' && end > 0 {
				v := 0
				valid := end > 2 && end <= 8
				for _, c := range []byte(s[i+2 : i+end]) {
					if !isDigit(c, 16) {
						valid = false
						break
					}
					v = v*16 + int(hexVal(c))
				}
				if valid && utf8.ValidRune(rune(v)) {
					b.WriteRune(rune(v))
				} else {
					b.WriteRune(utf8.RuneError)
				}
				i += end + 1
			} else {
				b.WriteRune(utf8.RuneError)
				i++
			}
		default:
			r, size := utf8.DecodeRuneInString(s[i:])
			_ = r
			b.WriteRune(utf8.RuneError)
			i += size
		}
	}
	return b.String()
}

// SplitNumber splits a numeric literal into its digits (with `_` removed and
// the base prefix kept, e.g. "0xFF", "1.5e3") and its type suffix ("" if
// none).
func SplitNumber(text string) (digits, suffix string) {
	for _, s := range NumericSuffixes {
		if strings.HasSuffix(text, s) {
			// In a hex literal, "f32" and "f64" are hex digits, not a suffix.
			if (strings.HasPrefix(text, "0x") || strings.HasPrefix(text, "0X")) && s[0] == 'f' {
				continue
			}
			text, suffix = strings.TrimSuffix(text, s), s
			break
		}
	}
	return strings.ReplaceAll(text, "_", ""), suffix
}
