package g726

import "math/bits"

// The predictor has six delayed difference terms (zeros) and two
// reconstructed samples (poles). Each weight stays at its own tap while
// the delayed sample moves. The sign of a zero difference is significant.
type tap struct {
	weight  int
	delayed history
}

type history struct {
	mantissa, exponent int
	negative           bool
}

// ITU-T G.726 §4.2.6 uses a six-bit significand including the leading bit.
// The special representation of zero is also the initial history value.
func normalized(v int, negative bool) history {
	exp := bits.Len(uint(v))
	return history{mantissa: max(32, (v<<6)>>exp), exponent: exp, negative: negative}
}

func (t tap) product() int {
	q := t.weight >> 2
	c := normalized(magnitude(q)&8191, q < 0)
	x := t.delayed
	rounded := (c.mantissa*x.mantissa + 48) >> 4
	value := int((uint64(rounded)<<uint(c.exponent+x.exponent))>>19) & 32767
	if c.negative != x.negative {
		return -value
	}
	return value
}

type prediction struct {
	zeros [6]tap
	poles [2]tap
	signs [2]bool
	tone  bool
}

func (p *prediction) estimate() (partial, full int) {
	sum := 0
	for i := range p.zeros {
		sum += p.zeros[i].product()
	}
	// Each accumulator is 16 bits before the final divide by two.
	partial = int(int16(sum)) >> 1
	sum += p.poles[0].product() + p.poles[1].product()
	return partial, int(int16(sum)) >> 1
}

func correlation(a, b bool) int {
	if a != b {
		return -1
	}
	return 1
}

// update advances the pole and zero predictors with the reconstructed
// difference. A transition resets coefficients but retains the delays.
func (p *prediction) update(sr, partial int, delta history, nonzero, reset bool, leak uint) {
	first, second := p.poles[0].weight, p.poles[1].weight
	negative := partial < 0
	if reset {
		first, second = 0, 0
	} else {
		next := first - (first >> 8)
		second -= second >> 7
		if partial != 0 {
			match := correlation(negative, p.signs[0])
			next += 192 * match
			feedback := max(-8191, min(first, 8191))
			second += 128*correlation(negative, p.signs[1]) + ((-match * feedback) >> 5)
		}
		second = max(-12288, min(12288, second))
		bound := 15360 - second
		first = max(-bound, min(bound, next))
	}
	p.signs = [2]bool{negative, p.signs[0]}
	p.tone = second < -11776
	p.poles[1] = tap{second, p.poles[0].delayed}
	p.poles[0] = tap{first, normalized(magnitude(sr)&32767, sr < 0)}

	sign := delta.negative
	for i := range p.zeros {
		t := &p.zeros[i]
		if reset {
			t.weight = 0
		} else {
			w := t.weight - (t.weight >> leak)
			if nonzero {
				w += 128 * correlation(sign, t.delayed.negative)
			}
			t.weight = int(int16(w))
		}
		t.delayed, delta = delta, t.delayed
	}
}
