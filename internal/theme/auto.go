package theme

import (
	"fmt"
	"math"
)

// auto is the night of a colour the table has never met, worked out
// from the colour and the job it does, so that an app's own colours
// follow the desk's without a table of their own. The rules are the
// table's, said as arithmetic: text and glyphs turn light, grounds turn
// dark, a bevel's white edge turns to a mid grey and its shadow to near
// black, and a colour with a hue keeps the hue — lightened as text,
// dimmed as a pale ground, left alone as a button or a mark. A word in
// a light grey is a dim word and stays one; a line in a dark hue is
// lifted as text is, and one in a pale tint stays the fainter of the two.
func auto(kd, lit string) string {
	r, g, b, a, ok := rgba(lit)
	if !ok {
		return lit
	}
	h, s, l := hsl(r, g, b)
	grey := s < 0.15
	switch kd {
	case "t":
		switch {
		case grey && l < 0.62:
			l = 0.90 - l*0.55
		case grey && l < 0.82: // #aaa to #ccc: dim on a light ground, and dim on a dark one
			l = 0.44
		case !grey && l < 0.62:
			l, s = 0.72+l*0.1, math.Min(s, 0.9)
		}
	case "b", "g":
		switch {
		case a < 0.999 && grey && l < 0.2: // a veil of black: deeper
			a = math.Min(0.6, a*3)
		case kd == "b" && a >= 0.6 && a < 0.999 && grey && l > 0.8: // all but white: a ground, seen through a little
			l = 0.11
		case a < 0.999 && grey && l > 0.8: // a wash of white: fainter
			a = a / 4
		case grey && l >= 0.5:
			l = 0.11 + (1-l)*0.42
		case !grey && l > 0.72: // a pale tint: the same hue, dark
			l, s = 0.2, s*0.55
		}
	case "l":
		switch {
		case a < 0.999:
		case grey && l > 0.93:
			l = 0.42
		case grey && l >= 0.35:
			l = 0.5 - 0.35*l
		case grey:
			l = 0
		case l < 0.5:
			l = 0.72
		}
	case "s":
		switch {
		case a < 0.999 && grey && l > 0.8:
			a = a / 4
		case a < 0.999 && grey && l < 0.2:
			a = math.Min(0.9, a*2)
		case a < 0.999:
		case grey && l > 0.93:
			l = 0.42
		case grey && l >= 0.75:
			l = l - 0.58
		case grey && l >= 0.4:
			l = 0.08 + (l-0.4)*0.33
		case grey:
			l = 0.03
		case l < 0.45:
			l = 0.7
		}
	case "f":
		switch {
		case grey && l < 0.3:
			l = 0.89
		case grey && l > 0.9:
			l = 0.11
		case grey:
			l = math.Max(0.2, math.Min(0.8, 1-l))
		case lum(r, g, b) < 0.135: // a hue too dark to see on the night's frame (under 3:1): lifted and softened, as ink is
			l, s = 0.6+l*0.15, s*0.6
		case l > 0.66: // a pale tint: fainter than the full colour by day, and by night
			l, s = 0.45, s*0.4
		}
	}
	r, g, b = rgb(h, s, l)
	if a < 0.999 {
		return fmt.Sprintf("rgba(%d,%d,%d,%.2g)", r, g, b, a)
	}
	return fmt.Sprintf("#%02x%02x%02x", r, g, b)
}

// lum is a colour's relative luminance, 0 for black to 1 for white.
func lum(r, g, b uint8) float64 {
	ch := func(v uint8) float64 {
		c := float64(v) / 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(r) + 0.7152*ch(g) + 0.0722*ch(b)
}

// hsl and rgb turn a colour to hue, saturation and lightness and back.
func hsl(r8, g8, b8 uint8) (h, s, l float64) {
	r, g, b := float64(r8)/255, float64(g8)/255, float64(b8)/255
	mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	l = (mx + mn) / 2
	if mx == mn {
		return 0, 0, l
	}
	d := mx - mn
	if l > 0.5 {
		s = d / (2 - mx - mn)
	} else {
		s = d / (mx + mn)
	}
	switch mx {
	case r:
		h = math.Mod((g-b)/d+6, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h / 6, s, l
}

func rgb(h, s, l float64) (uint8, uint8, uint8) {
	l = math.Max(0, math.Min(1, l))
	if s == 0 {
		v := uint8(math.Round(l * 255))
		return v, v, v
	}
	q := l + s - l*s
	if l < 0.5 {
		q = l * (1 + s)
	}
	p := 2*l - q
	ch := func(t float64) uint8 {
		t = math.Mod(t+1, 1)
		var v float64
		switch {
		case t < 1.0/6:
			v = p + (q-p)*6*t
		case t < 0.5:
			v = q
		case t < 2.0/3:
			v = p + (q-p)*(2.0/3-t)*6
		default:
			v = p
		}
		return uint8(math.Round(v * 255))
	}
	return ch(h + 1.0/3), ch(h), ch(h - 1.0/3)
}
