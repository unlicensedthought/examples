// Package analyze computes the cost-vs-quality report for a rewrite pipeline run.
//
// A run directory holds:
//
//	candidates.jsonl    one row per generated candidate (config, usage, texts, model_version)
//	judge-batches.json  { batches: [[unit, ...], ...] } - the units that were sent to the judges
//	scores-*.jsonl      one row per (uid, judge): { uid, judge, dims: { ... } }
package analyze

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/unlicensedthought/llm-rewrite-cost-quality/internal/js"
)

var dimWeights = []struct {
	name   string
	weight float64
}{
	{"faithfulness", 0.35}, {"causal_preservation", 0.25}, {"style_adherence", 0.15}, {"fluency", 0.15}, {"conciseness", 0.1},
}

func weightsJSON() string {
	o := js.NewObject()
	for _, d := range dimWeights {
		o.Set(d.name, d.weight)
	}
	return js.Stringify(o, "")
}

// Composite is the weighted score, renormalized over the dimensions present, or nil with none.
func Composite(d Dims) *float64 {
	var s, w float64
	for _, k := range dimWeights {
		if v, ok := d[k.name]; ok {
			s += float64(k.weight * v)
			w += k.weight
		}
	}
	if w == 0 {
		return nil
	}
	c := s / w
	return &c
}

// servedBy is the backend that served the call: the prefix of model_version, or "none" when the call failed.
func servedBy(c *candidate) string {
	if !js.Truthy(c.modelVersion) {
		return "none"
	}
	be, _, _ := strings.Cut(js.String(c.modelVersion), ":")
	return be
}

// Quality is keyed by (segment, tier, model). Cache setting is not part of the key:
// one candidate per key is judged, so cache-on and cache-off cells share a Q by construction.
func qKey(segment, tier, model any) string {
	return js.String(segment) + "|" + js.String(tier) + "|" + js.String(model)
}

func textKey(key string, text any) string { return key + "|" + js.String(text) }

func shortModel(m any) string { return strings.TrimSuffix(js.String(m), "-latest") }

type Agreement struct {
	A, B   string
	R, MAD *float64
}

type Overlap struct {
	Judge      string
	SelfJudged int
}

// Row is one config cell.
type Row struct {
	Tier, Model, Cache, Backend              string
	N, OK, NQ                                int
	Vpass, Cost, InTok, CachedTok, OutTok, Q *float64
	Dims                                     map[string]*float64
	Pareto                                   bool
}

type BackendQuality struct {
	Tier, Model, Backend string
	NQ                   int
	Q                    *float64
}

type Analysis struct {
	NCandidates, NOK, NKeys, NJudgeRows int
	TotalCost                           float64
	Judges                              []string
	Agreement                           []Agreement
	Overlap                             []Overlap
	JudgeMeans                          map[string]*float64
	Rows, BySplit                       []*Row
	QualityByBackend                    []BackendQuality
}

type judged struct {
	unit unit
	rows []score
}

type ordered[T any] struct {
	keys []string
	m    map[string]T
}

func (o *ordered[T]) get(k string, make func() T) T {
	if v, ok := o.m[k]; ok {
		return v
	}
	if o.m == nil {
		o.m = map[string]T{}
	}
	v := make()
	o.m[k] = v
	o.keys = append(o.keys, k)
	return v
}

func composites(rows []score, judge *string) []float64 {
	var out []float64
	for _, r := range rows {
		if judge != nil && r.judge != *judge {
			continue
		}
		if c := Composite(r.dims); c != nil {
			out = append(out, *c)
		}
	}
	return out
}

type acc struct {
	n, ok, vpass                    int
	costs, inTok, cached, outTok, q []float64
	dims                            map[string][]float64
}

// Analyze computes every table of the report.
func Analyze(run *Run) (*Analysis, error) {
	var byKey ordered[*judged]
	for _, s := range run.scores {
		u, ok := run.units[s.uid]
		if !ok {
			continue
		}
		if !s.hasDims {
			return nil, errors.New("score row for a judged unit has no dims object")
		}
		e := byKey.get(qKey(u.segmentID, u.tier, u.requestedModel), func() *judged { return &judged{unit: u} })
		e.rows = append(e.rows, s)
	}

	a := &Analysis{NCandidates: len(run.candidates), NKeys: len(byKey.keys), NJudgeRows: len(run.scores), JudgeMeans: map[string]*float64{}}
	for _, s := range run.scores {
		if !slices.Contains(a.Judges, s.judge) {
			a.Judges = append(a.Judges, s.judge)
		}
	}
	js.Sort(a.Judges)
	perJudge := map[string][]*float64{}
	for _, k := range byKey.keys {
		for _, j := range a.Judges {
			perJudge[j] = append(perJudge[j], mean(composites(byKey.m[k].rows, &j)))
		}
	}
	for i := range a.Judges {
		for _, b := range a.Judges[i+1:] {
			x, y := perJudge[a.Judges[i]], perJudge[b]
			a.Agreement = append(a.Agreement, Agreement{a.Judges[i], b, Pearson(x, y), MeanAbsDiff(x, y)})
		}
	}
	for _, j := range a.Judges {
		var present []float64
		for _, v := range perJudge[j] {
			if v != nil {
				present = append(present, *v)
			}
		}
		a.JudgeMeans[j] = mean(present)
	}

	// Which backend served the judged unit? Match unit to candidate on key + exact rewritten text.
	byText := map[string]*candidate{}
	for _, c := range run.candidates {
		if c.ok {
			byText[textKey(qKey(c.segmentID, c.tier, c.requestedModel), c.rewritten)] = c
		}
	}
	unitBackend := map[string]string{}
	for _, uid := range run.unitOrder {
		u := run.units[uid]
		unitBackend[uid] = "unmatched"
		if c := byText[textKey(qKey(u.segmentID, u.tier, u.requestedModel), u.rewritten)]; c != nil {
			unitBackend[uid] = servedBy(c)
		}
	}
	for _, j := range a.Judges {
		needle := strings.ToLower(j)
		hits := map[string]bool{}
		for _, k := range byKey.keys {
			for _, r := range byKey.m[k].rows {
				be := unitBackend[r.uid]
				if r.judge == j && be != "" && be != "none" && be != "unmatched" && strings.Contains(needle, strings.ToLower(be)) {
					hits[r.uid] = true
				}
			}
		}
		a.Overlap = append(a.Overlap, Overlap{j, len(hits)})
	}

	cells := func(split bool) []*Row {
		var m ordered[*acc]
		for _, c := range run.candidates {
			cache := "cacheOFF"
			if c.cacheRequested {
				cache = "cacheON"
			}
			id := js.String(c.tier) + "|" + shortModel(c.requestedModel) + "|" + cache
			if split {
				id += "|" + servedBy(c)
			}
			o := m.get(id, func() *acc { return &acc{dims: map[string][]float64{}} })
			o.n++
			if c.ok {
				o.ok++
			}
			if c.verifierPasses {
				o.vpass++
			}
			if c.hasUsage {
				o.costs = append(o.costs, c.cost)
				o.inTok = append(o.inTok, c.inTok)
				o.cached = append(o.cached, c.cachedTok)
				o.outTok = append(o.outTok, c.outTok)
			}
			key := qKey(c.segmentID, c.tier, c.requestedModel)
			e := byKey.m[key]
			if e == nil {
				continue
			}
			// Without the split, every cell in a key shares its Q. With the split, only the judged candidate counts.
			if split && byText[textKey(key, e.unit.rewritten)] != c {
				continue
			}
			if v := mean(composites(e.rows, nil)); v != nil {
				o.q = append(o.q, *v)
			}
			for _, d := range dimWeights {
				var vs []float64
				for _, r := range e.rows {
					if v, ok := r.dims[d.name]; ok {
						vs = append(vs, v)
					}
				}
				if v := mean(vs); v != nil {
					o.dims[d.name] = append(o.dims[d.name], *v)
				}
			}
		}
		var rows []*Row
		for _, id := range m.keys {
			o := m.m[id]
			p := append(strings.Split(id, "|"), "", "", "")
			vpass := float64(o.vpass) / float64(o.n)
			r := &Row{Tier: p[0], Model: p[1], Cache: p[2], N: o.n, OK: o.ok, Vpass: &vpass,
				Cost: mean(o.costs), InTok: mean(o.inTok), CachedTok: mean(o.cached), OutTok: mean(o.outTok),
				Q: mean(o.q), NQ: len(o.q), Dims: map[string]*float64{}}
			if split {
				r.Backend = p[3]
			}
			for _, d := range dimWeights {
				r.Dims[d.name] = mean(o.dims[d.name])
			}
			rows = append(rows, r)
		}
		return rows
	}

	var qBy ordered[*[]float64]
	for _, k := range byKey.keys {
		e := byKey.m[k]
		id := js.String(e.unit.tier) + "|" + shortModel(e.unit.requestedModel) + "|" + unitBackend[e.rows[0].uid]
		if v := mean(composites(e.rows, nil)); v != nil {
			list := qBy.get(id, func() *[]float64 { return new([]float64) })
			*list = append(*list, *v)
		}
	}
	for _, id := range qBy.keys {
		p := append(strings.Split(id, "|"), "", "")
		v := *qBy.m[id]
		a.QualityByBackend = append(a.QualityByBackend, BackendQuality{p[0], p[1], p[2], len(v), mean(v)})
	}
	a.Rows = cells(false)
	MarkPareto(a.Rows)
	a.BySplit = cells(true)
	for _, c := range run.candidates {
		if c.ok {
			a.NOK++
		}
		a.TotalCost += c.cost
	}
	return a, nil
}

func fixed(x *float64, digits int) string {
	if x == nil {
		return "-"
	}
	return js.ToFixed(*x, digits)
}

func whole(x *float64) string {
	if x == nil {
		return "-"
	}
	return js.NumberString(js.Round(*x))
}

func orElse(x *float64, d float64) float64 {
	if x == nil {
		return d
	}
	return *x
}

func sorted[T any](s []T, cmp func(a, b T) int) []T {
	out := slices.Clone(s)
	slices.SortStableFunc(out, cmp)
	return out
}

func byNumber(a, b float64) int {
	switch {
	case b < a:
		return -1
	case b > a:
		return 1
	}
	return 0
}

// Render writes the markdown report.
func Render(a *Analysis) string {
	var md strings.Builder
	p := func(format string, args ...any) { fmt.Fprintf(&md, format, args...) }
	p("# Cost-vs-quality frontier\n\n")
	p("- Candidates: %d (ok %d)\n", a.NCandidates, a.NOK)
	p("- Quality keys scored: %d | judges: %s | judge rows: %d\n", a.NKeys, strings.Join(a.Judges, ", "), a.NJudgeRows)
	p("- Total generation cost: $%s\n", js.ToFixed(a.TotalCost, 5))
	p("- Composite weights: %s\n\n", weightsJSON())
	p("## Judge agreement\n\n| Judge A | Judge B | Pearson r | mean abs diff |\n|---|---|---|---|\n")
	for _, x := range a.Agreement {
		p("| %s | %s | %s | %s |\n", x.A, x.B, fixed(x.R, 2), fixed(x.MAD, 2))
	}
	var means []string
	for _, j := range a.Judges {
		means = append(means, j+"="+fixed(a.JudgeMeans[j], 2))
	}
	p("\nPer-judge mean composite: %s\n\n", strings.Join(means, ", "))
	p("## Judge/candidate overlap\n\nJudged units whose serving backend matches the judge:\n\n")
	for _, o := range a.Overlap {
		p("- %s: %d\n", o.Judge, o.SelfJudged)
	}
	p("\n## Config cells (backends pooled)\n\n")
	p("| tier / model / cache | n | $/call | inTok | cachedTok | outTok | verifier%% | Q | Pareto |\n|---|---|---|---|---|---|---|---|---|\n")
	for _, r := range sorted(a.Rows, func(x, y *Row) int { return byNumber(orElse(x.Q, -1), orElse(y.Q, -1)) }) {
		vpass, mark := "-", ""
		if r.Vpass != nil {
			vpass = js.ToFixed(*r.Vpass*100, 0) + "%"
		}
		if r.Pareto {
			mark = "yes"
		}
		p("| %s %s %s | %d | %s | %s | %s | %s | %s | %s | %s |\n", r.Tier, r.Model, r.Cache, r.N, fixed(r.Cost, 5), whole(r.InTok), whole(r.CachedTok), whole(r.OutTok), vpass, fixed(r.Q, 2), mark)
	}
	p("\n## Config cells split by serving backend\n\n")
	p("| tier / model / cache | served by | n | $/call | judged n | Q |\n|---|---|---|---|---|---|\n")
	for _, r := range sorted(a.BySplit, func(x, y *Row) int {
		return js.LocaleCompare(x.Tier+x.Model+x.Cache+x.Backend, y.Tier+y.Model+y.Cache+y.Backend)
	}) {
		p("| %s %s %s | %s | %d | %s | %d | %s |\n", r.Tier, r.Model, r.Cache, r.Backend, r.N, fixed(r.Cost, 5), r.NQ, fixed(r.Q, 2))
	}
	p("\n## Quality by serving backend (cache settings pooled)\n\n| tier / model | served by | judged n | Q |\n|---|---|---|---|\n")
	for _, r := range sorted(a.QualityByBackend, func(x, y BackendQuality) int {
		return js.LocaleCompare(x.Tier+x.Model+x.Backend, y.Tier+y.Model+y.Backend)
	}) {
		p("| %s %s | %s | %d | %s |\n", r.Tier, r.Model, r.Backend, r.NQ, fixed(r.Q, 2))
	}
	p("\n## Pareto-optimal cells (maximize Q, minimize $/call)\n\n")
	var front []*Row
	for _, r := range a.Rows {
		if r.Pareto {
			front = append(front, r)
		}
	}
	for _, r := range sorted(front, func(x, y *Row) int { return byNumber(*x.Q, *y.Q) }) {
		per := *r.Q / orElse(r.Cost, 1e-9)
		if *r.Cost == 0 {
			per = *r.Q / 1e-9
		}
		p("- %s %s %s: Q=%s, $%s/call, Q per dollar=%s\n", r.Tier, r.Model, r.Cache, fixed(r.Q, 2), fixed(r.Cost, 5), whole(&per))
	}
	return md.String()
}
