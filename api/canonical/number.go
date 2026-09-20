package canonical

import "strconv"

// appendNumber writes a JSON number in canonical form: its EXACT decimal value,
// in the shortest plain form.
//
//   - No plus sign, no leading or trailing zeros, no exponent where the number
//     is an ordinary size: 16086.0 is 16086, 1e2 is 100, 1.50 is 1.5, 0.5 is
//     0.5, and -0 is 0.
//   - Nothing is rounded. The digits are the digits that were written, so
//     9007199254740993 stays 9007199254740993, which a double cannot hold. This
//     is the one way it differs from the JSON Canonicalization Scheme (RFC 8785),
//     which formats a double and so changes such a number.
//   - The same thresholds as JavaScript write a number: a whole number up to 21
//     digits is written out, a fraction down to 1e-6 is written as 0.000001, and
//     anything outside that is d.ddde+N or d.ddde-N, so a number never grows
//     with its exponent.
//
// scratch holds the digits and is kept between calls.
func appendNumber(dst []byte, scratch *[]byte, lit string) []byte {
	neg := lit[0] == '-'
	body := lit
	if neg {
		body = lit[1:]
	}
	i := 0
	for i < len(body) && isDigit(body[i]) {
		i++
	}
	intPart := body[:i]

	// A whole number with no fraction or exponent is already canonical, apart
	// from "-0" and from one too long to be written out (more than 21 digits),
	// which takes the general path so that the same value always gets the same
	// spelling however it was written.
	if i == len(body) && len(intPart) <= 21 {
		if intPart == "0" {
			return append(dst, '0')
		}
		if neg {
			dst = append(dst, '-')
		}
		return append(dst, intPart...)
	}

	var frac string
	if i < len(body) && body[i] == '.' {
		j := i + 1
		for j < len(body) && isDigit(body[j]) {
			j++
		}
		frac = body[i+1 : j]
		i = j
	}
	var exp int64
	if i < len(body) { // e or E
		i++
		expNeg := false
		if body[i] == '+' || body[i] == '-' {
			expNeg = body[i] == '-'
			i++
		}
		for ; i < len(body); i++ {
			exp = exp*10 + int64(body[i]-'0')
		}
		if expNeg {
			exp = -exp
		}
	}

	// The value is D x 10^exp10, with D the digits with leading zeros dropped
	// and, below, trailing zeros moved into the exponent.
	d := append((*scratch)[:0], intPart...)
	d = append(d, frac...)
	*scratch = d
	lead := 0
	for lead < len(d) && d[lead] == '0' {
		lead++
	}
	d = d[lead:]
	exp10 := exp - int64(len(frac))
	for len(d) > 0 && d[len(d)-1] == '0' {
		d = d[:len(d)-1]
		exp10++
	}
	if len(d) == 0 { // every digit was zero: it is 0, whatever its sign or exponent
		return append(dst, '0')
	}
	if neg {
		dst = append(dst, '-')
	}
	n := int64(len(d))
	s := exp10 + n - 1 // the exponent in d.ddd x 10^s

	switch {
	case exp10 >= 0 && exp10+n <= 21: // a whole number, written out
		dst = append(dst, d...)
		for k := int64(0); k < exp10; k++ {
			dst = append(dst, '0')
		}
	case exp10 < 0 && s >= 0: // digits, a point, digits
		dst = append(dst, d[:s+1]...)
		dst = append(dst, '.')
		dst = append(dst, d[s+1:]...)
	case s < 0 && s >= -6: // 0.000ddd
		dst = append(dst, '0', '.')
		for k := int64(0); k < -s-1; k++ {
			dst = append(dst, '0')
		}
		dst = append(dst, d...)
	default: // d.ddde+N
		dst = append(dst, d[0])
		if n > 1 {
			dst = append(dst, '.')
			dst = append(dst, d[1:]...)
		}
		dst = append(dst, 'e')
		if s < 0 {
			dst = append(dst, '-')
			s = -s
		} else {
			dst = append(dst, '+')
		}
		dst = strconv.AppendInt(dst, s, 10)
	}
	return dst
}
