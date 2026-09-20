package canonical

import "unicode/utf8"

const hexDigits = "0123456789abcdef"

// decode turns the inside of a JSON string, escapes and all, into the text it
// stands for. The input has been checked by the parser: every escape is well
// formed and every surrogate escape is in a pair.
func decode(raw string) string {
	b := make([]byte, 0, len(raw))
	for i := 0; i < len(raw); {
		c := raw[i]
		if c != '\\' {
			b = append(b, c) // the bytes of a character pass through as they are
			i++
			continue
		}
		i++
		switch raw[i] {
		case '"', '\\', '/':
			b = append(b, raw[i])
			i++
		case 'b':
			b = append(b, '\b')
			i++
		case 'f':
			b = append(b, '\f')
			i++
		case 'n':
			b = append(b, '\n')
			i++
		case 'r':
			b = append(b, '\r')
			i++
		case 't':
			b = append(b, '\t')
			i++
		case 'u':
			r, _ := hex4(raw, i+1)
			i += 5
			if r >= 0xD800 && r <= 0xDBFF { // a pair: the low half follows as \uXXXX
				low, _ := hex4(raw, i+2)
				r = 0x10000 + (r-0xD800)<<10 + (low - 0xDC00)
				i += 6
			}
			b = utf8.AppendRune(b, r)
		}
	}
	return string(b)
}

// appendEncoded writes text as a canonical JSON string: the fewest escapes. A
// quote and a backslash are escaped; backspace, form feed, newline, carriage
// return and tab get their short forms; any other control character is \u00xx
// in lower case; U+2028 and U+2029 are escaped too, because they are line
// breaks to some readers and to JavaScript used to be a syntax error, and a
// canonical form is read by many things. Everything else, including every
// character outside ASCII, is written as itself, and "/" is never escaped.
func appendEncoded(dst []byte, s string) []byte {
	dst = append(dst, '"')
	for _, r := range s {
		switch {
		case r == '"':
			dst = append(dst, '\\', '"')
		case r == '\\':
			dst = append(dst, '\\', '\\')
		case r == '\b':
			dst = append(dst, '\\', 'b')
		case r == '\f':
			dst = append(dst, '\\', 'f')
		case r == '\n':
			dst = append(dst, '\\', 'n')
		case r == '\r':
			dst = append(dst, '\\', 'r')
		case r == '\t':
			dst = append(dst, '\\', 't')
		case r < 0x20 || r == 0x2028 || r == 0x2029:
			dst = append(dst, '\\', 'u',
				hexDigits[(r>>12)&15], hexDigits[(r>>8)&15], hexDigits[(r>>4)&15], hexDigits[r&15])
		default:
			dst = utf8.AppendRune(dst, r)
		}
	}
	return append(dst, '"')
}
