package cells

import "math"

type point struct{ x, y float64 }

// curve is a quadratic curve; a straight line has line set.
type curve struct {
	a, c, b point
	line    bool
}

type contour []curve

func mid(a, b point) point { return point{(a.x + b.x) / 2, (a.y + b.y) / 2} }

func straight(a, b point) curve { return curve{a, mid(a, b), b, true} }

// cubic replaces one cubic curve (OpenType CFF fonts) with quadratic ones.
func cubic(p0, p1, p2, p3 point) []curve {
	const parts = 4
	at := func(t float64) (p, d point) {
		u := 1 - t
		p = point{u*u*u*p0.x + 3*u*u*t*p1.x + 3*u*t*t*p2.x + t*t*t*p3.x, u*u*u*p0.y + 3*u*u*t*p1.y + 3*u*t*t*p2.y + t*t*t*p3.y}
		d = point{3*u*u*(p1.x-p0.x) + 6*u*t*(p2.x-p1.x) + 3*t*t*(p3.x-p2.x), 3*u*u*(p1.y-p0.y) + 6*u*t*(p2.y-p1.y) + 3*t*t*(p3.y-p2.y)}
		return
	}
	var out []curve
	from, slope := at(0)
	for i := 1; i <= parts; i++ {
		to, next := at(float64(i) / parts)
		const h = 1.0 / parts / 4
		c := point{(from.x+to.x)/2 + (slope.x-next.x)*h, (from.y+to.y)/2 + (slope.y-next.y)*h}
		out = append(out, curve{from, c, to, false})
		from, slope = to, next
	}
	return out
}

func (c curve) split(t float64) (curve, curve) {
	lerp := func(a, b point) point { return point{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t} }
	p, q := lerp(c.a, c.c), lerp(c.c, c.b)
	m := lerp(p, q)
	return curve{c.a, p, m, c.line}, curve{m, q, c.b, c.line}
}

// crossings returns where the curve meets the vertical line at x, in order.
func (c curve) crossings(x float64) []float64 {
	var ts []float64
	add := func(t float64) {
		if t > 1e-6 && t < 1-1e-6 {
			ts = append(ts, t)
		}
	}
	if c.line {
		if c.a.x != c.b.x {
			add((x - c.a.x) / (c.b.x - c.a.x))
		}
		return ts
	}
	a, b, k := c.a.x-2*c.c.x+c.b.x, 2*(c.c.x-c.a.x), c.a.x-x
	if math.Abs(a) < 1e-9 {
		if b != 0 {
			add(-k / b)
		}
		return ts
	}
	d := b*b - 4*a*k
	if d <= 0 {
		return ts
	}
	r := math.Sqrt(d)
	t1, t2 := (-b-r)/(2*a), (-b+r)/(2*a)
	add(math.Min(t1, t2))
	add(math.Max(t1, t2))
	return ts
}

// clip keeps the part of a shape on one side of a vertical line. Parts outside are
// pressed flat onto the line, which leaves the filled area inside unchanged.
func clip(shape []contour, x float64, keepRight bool) []contour {
	outside := func(v float64) bool { return keepRight && v < x || !keepRight && v > x }
	var out []contour
	for _, c := range shape {
		var next contour
		inside := false
		for _, s := range c {
			rest, done := s, 0.0
			pieces := make([]curve, 0, 3)
			for _, t := range s.crossings(x) {
				var first curve
				first, rest = rest.split((t - done) / (1 - done))
				done = t
				pieces = append(pieces, first)
			}
			for _, p := range append(pieces, rest) {
				if l, _ := p.split(0.5); outside(l.b.x) {
					flat := straight(point{x, p.a.y}, point{x, p.b.y})
					if n := len(next); n > 0 && next[n-1].line && next[n-1].a.x == x && next[n-1].b.x == x {
						next[n-1] = straight(next[n-1].a, flat.b)
					} else {
						next = append(next, flat)
					}
				} else {
					inside = true
					next = append(next, p)
				}
			}
		}
		if inside {
			out = append(out, next)
		}
	}
	return out
}

type box struct{ x0, y0, x1, y1 float64 }

func bounds(shape []contour) (b box, ok bool) {
	b = box{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	add := func(p point) {
		b.x0, b.y0 = math.Min(b.x0, p.x), math.Min(b.y0, p.y)
		b.x1, b.y1 = math.Max(b.x1, p.x), math.Max(b.y1, p.y)
	}
	for _, c := range shape {
		for _, s := range c {
			add(s.a)
			if !s.line {
				m, _ := s.split(0.5)
				add(m.b)
			}
			ok = true
		}
	}
	return b, ok
}

func transform(shape []contour, f func(point) point) []contour {
	out := make([]contour, len(shape))
	for i, c := range shape {
		out[i] = make(contour, len(c))
		for j, s := range c {
			out[i][j] = curve{f(s.a), f(s.c), f(s.b), s.line}
		}
	}
	return out
}
