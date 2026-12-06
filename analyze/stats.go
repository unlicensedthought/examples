package analyze

import "math"

// The float64() conversions below forbid fused multiply-add, which would change
// the last bit of results on arm64.

func mean(a []float64) *float64 {
	if len(a) == 0 {
		return nil
	}
	s := 0.0
	for _, v := range a {
		s += v
	}
	m := s / float64(len(a))
	return &m
}

func paired(a, b []*float64) (xs, ys []float64) {
	for i := range a {
		if a[i] != nil && i < len(b) && b[i] != nil {
			xs = append(xs, *a[i])
			ys = append(ys, *b[i])
		}
	}
	return xs, ys
}

// Pearson is the correlation over positions where both sides are present, or nil
// with fewer than 3 such positions or zero variance.
func Pearson(a, b []*float64) *float64 {
	xs, ys := paired(a, b)
	if len(xs) < 3 {
		return nil
	}
	mx, my := *mean(xs), *mean(ys)
	var num, dx, dy float64
	for i := range xs {
		x, y := xs[i]-mx, ys[i]-my
		num += float64(x * y)
		dx += float64(x * x)
		dy += float64(y * y)
	}
	if dx == 0 || dy == 0 {
		return nil
	}
	r := num / math.Sqrt(float64(dx*dy))
	return &r
}

// MeanAbsDiff is the mean absolute difference over positions where both sides are present.
func MeanAbsDiff(a, b []*float64) *float64 {
	xs, ys := paired(a, b)
	ds := make([]float64, len(xs))
	for i := range xs {
		ds[i] = math.Abs(xs[i] - ys[i])
	}
	return mean(ds)
}

// MarkPareto flags each row that no other row matches or beats on both axes while beating it on one.
func MarkPareto(rows []*Row) {
	var with []*Row
	for _, r := range rows {
		if r.Q != nil && r.Cost != nil {
			with = append(with, r)
		}
	}
	for _, r := range with {
		r.Pareto = true
		for _, o := range with {
			if o != r && *o.Q >= *r.Q && *o.Cost <= *r.Cost && (*o.Q > *r.Q || *o.Cost < *r.Cost) {
				r.Pareto = false
				break
			}
		}
	}
}
