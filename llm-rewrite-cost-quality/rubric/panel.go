package rubric

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/unlicensedthought/llm-rewrite-cost-quality/internal/js"
)

// CallJudge sends one prompt to a model and returns the JSON object the prompt asks for.
// An empty or null result means the call produced nothing usable; an error aborts the run.
type CallJudge func(ctx context.Context, system, user string) (json.RawMessage, error)

// Unit is one candidate to judge. Nil fields are left out of the model payload.
type Unit struct {
	UID           string
	Tier          *string
	EdgeSet       json.RawMessage
	OriginalText  *string
	RewrittenText *string
}

// Row is one scored candidate.
type Row struct {
	UID               *string
	Judge, Tier       string
	Scores            Scores
	Reasoning         json.RawMessage
	Overall           float64
	Pass, P0          bool
	HardFailDimension string
	FlaggedClaims     []json.RawMessage
}

func value(raw json.RawMessage) (any, error) {
	if len(raw) == 0 {
		return js.Undefined, nil
	}
	return js.Parse(raw)
}

func optional(s *string) any {
	if s == nil {
		return js.Undefined
	}
	return *s
}

func scoresObject(s Scores) *js.Object {
	o := js.NewObject()
	for i, v := range s {
		if v == nil {
			o.Set(Dims[i], nil)
		} else {
			o.Set(Dims[i], *v)
		}
	}
	return o
}

func (r Row) object() (*js.Object, error) {
	reasoning, err := value(r.Reasoning)
	if err != nil {
		return nil, fmt.Errorf("reasoning: %w", err)
	}
	claims := []any{}
	for _, c := range r.FlaggedClaims {
		v, err := value(c)
		if err != nil {
			return nil, fmt.Errorf("flagged claim: %w", err)
		}
		claims = append(claims, v)
	}
	var dim any
	if r.HardFailDimension != "" {
		dim = r.HardFailDimension
	}
	o := js.NewObject()
	o.Set("uid", optional(r.UID))
	o.Set("judge", r.Judge)
	o.Set("tier", r.Tier)
	o.Set("scores", scoresObject(r.Scores))
	o.Set("reasoning", js.Coalesce(reasoning, js.NewObject()))
	o.Set("overall", r.Overall)
	o.Set("pass", r.Pass)
	o.Set("hard_fail_dimension", dim)
	o.Set("flagged_claims", claims)
	o.Set("p0", r.P0)
	return o, nil
}

func userContent(units []Unit) (string, error) {
	payload := []any{}
	for _, u := range units {
		edges, err := value(u.EdgeSet)
		if err != nil {
			return "", fmt.Errorf("unit %s edge_set: %w", u.UID, err)
		}
		o := js.NewObject()
		o.Set("uid", u.UID)
		o.Set("tier", optional(u.Tier))
		o.Set("edge_set", edges)
		o.Set("original_text", optional(u.OriginalText))
		o.Set("rewritten_text", optional(u.RewrittenText))
		payload = append(payload, o)
	}
	return fmt.Sprintf("CANDIDATES (%d):\n%s", len(units), js.Stringify(payload, "")), nil
}

// candidates returns the response's candidate list, or an error saying why it is unusable.
func candidates(raw json.RawMessage) ([]*js.Object, error) {
	v, err := value(raw)
	if err != nil {
		return nil, err
	}
	o, _ := v.(*js.Object)
	list, ok := o.Get("candidates").([]any)
	if !ok {
		return nil, errors.New("no candidates array")
	}
	out := make([]*js.Object, len(list))
	for i, e := range list {
		if out[i], ok = e.(*js.Object); !ok {
			return nil, fmt.Errorf("candidate %d is not an object", i)
		}
	}
	return out, nil
}

func uidOf(c *js.Object) (*string, error) {
	switch v := c.Get("uid").(type) {
	case string:
		return &v, nil
	default:
		if v == js.Undefined {
			return nil, nil
		}
		return nil, fmt.Errorf("candidate uid is not a string: %s", js.Stringify(v, ""))
	}
}

// JudgeBatch scores one batch with the primary prompt, then caps D1 at 2 for any
// candidate the adversarial flagger found invented claims in.
func (l *Log) JudgeBatch(ctx context.Context, units []Unit, judgeID string, call CallJudge) ([]Row, error) {
	if call == nil {
		return nil, errors.New("no judge call given")
	}
	user, err := userContent(units)
	if err != nil {
		return nil, err
	}
	raw, err := call(ctx, PrimaryJudgePrompt, user)
	if err != nil {
		return nil, fmt.Errorf("primary judge call: %w", err)
	}
	primary, err := candidates(raw)
	if err != nil {
		l.err(fmt.Sprintf("[rubric-judge:%s] primary judge null/invalid response", judgeID))
		return nil, nil
	}
	raw, err = call(ctx, AdversarialFlaggerPrompt, user)
	if err != nil {
		return nil, fmt.Errorf("flagger call: %w", err)
	}
	flags := map[string][]json.RawMessage{}
	flagged, err := candidates(raw)
	if err != nil {
		l.err(fmt.Sprintf("[rubric-judge:%s] flagger null/invalid response; D1 not capped: %v", judgeID, err))
	}
	for _, c := range flagged {
		claims, ok := c.Get("flagged_claims").([]any)
		if !ok {
			l.err(fmt.Sprintf("[rubric-judge:%s] flagger entry uid=%s has no flagged_claims array; D1 not capped for it", judgeID, js.String(c.Get("uid"))))
			continue
		}
		if len(claims) == 0 {
			continue
		}
		var list []json.RawMessage
		for _, claim := range claims {
			list = append(list, json.RawMessage(js.Stringify(claim, "")))
		}
		flags[js.Key(c.Get("uid"))] = list
	}

	var rows []Row
	for _, c := range primary {
		uid, err := uidOf(c)
		if err != nil {
			return nil, err
		}
		name := js.String(c.Get("uid"))
		r := Row{UID: uid, Judge: judgeID, Tier: "T1", FlaggedClaims: flags[js.Key(c.Get("uid"))]}
		given, _ := c.Get("scores").(*js.Object)
		for i, d := range Dims {
			v := given.Get(d)
			if js.Nullish(v) {
				continue
			}
			f, ok := v.(float64)
			if !ok {
				return nil, fmt.Errorf("uid %s: score %s is not a number: %s", name, d, js.Stringify(v, ""))
			}
			r.Scores[i] = &f
		}
		if n := len(r.FlaggedClaims); n > 0 && r.Scores[0] != nil && *r.Scores[0] > 2 {
			l.err(fmt.Sprintf("[rubric-judge:%s] uid=%s: flagger found %d claim(s), capping D1 %s→2", judgeID, name, n, js.NumberString(*r.Scores[0])))
			two := 2.0
			r.Scores[0] = &two
		}
		if uid != nil {
			if i := slices.IndexFunc(units, func(u Unit) bool { return u.UID == *uid }); i >= 0 && units[i].Tier != nil {
				r.Tier = *units[i].Tier
			}
		}
		overall := WeightedOverall(r.Scores, r.Tier)
		v := PassFailRules(r.Scores, overall)
		r.Overall = js.Round(overall*1000) / 1000
		r.Pass, r.P0, r.HardFailDimension = v.Pass, v.P0, v.HardFailDimension
		if v.P0 {
			l.err(fmt.Sprintf("[rubric-judge:%s] P0 FAIL uid=%s tier=%s dim=%s", judgeID, name, r.Tier, v.HardFailDimension))
		}
		if reasoning := c.Get("reasoning"); !js.Nullish(reasoning) {
			r.Reasoning = json.RawMessage(js.Stringify(reasoning, ""))
		}
		rows = append(rows, r)
	}
	return rows, nil
}

// ParseUnits reads a batch file: a JSON array of units.
func ParseUnits(b []byte) ([]Unit, error) {
	v, err := js.Parse(b)
	if err != nil {
		return nil, err
	}
	list, ok := v.([]any)
	if !ok {
		return nil, errors.New("batch is not an array")
	}
	units := make([]Unit, len(list))
	for i, e := range list {
		o, ok := e.(*js.Object)
		if !ok {
			return nil, fmt.Errorf("unit %d is not an object", i)
		}
		if units[i].UID, ok = o.Get("uid").(string); !ok {
			return nil, fmt.Errorf("unit %d: uid is not a string", i)
		}
		for k, dst := range map[string]**string{"tier": &units[i].Tier, "original_text": &units[i].OriginalText, "rewritten_text": &units[i].RewrittenText} {
			if x := o.Get(k); x != js.Undefined {
				s, ok := x.(string)
				if !ok {
					return nil, fmt.Errorf("unit %d: %s is not a string", i, k)
				}
				*dst = &s
			}
		}
		if x := o.Get("edge_set"); x != js.Undefined {
			units[i].EdgeSet = json.RawMessage(js.Stringify(x, ""))
		}
	}
	return units, nil
}

// Panel configures a run over every batch-N.json in BatchesDir.
type Panel struct {
	BatchesDir, OutDir, JudgeID string
	Call                        CallJudge // must be safe for concurrent use when Concurrency > 1
	Concurrency                 int       // 0 means 4
}

var batchName = regexp.MustCompile(`^batch-(\d+)\.json$`)

// RunPanel scores every batch and writes OutDir/scores-rubric-<JudgeID>.jsonl, with
// z-normalized dims next to the raw ones. Rows are in batch order.
func (l *Log) RunPanel(ctx context.Context, p Panel) ([]Row, error) {
	entries, err := os.ReadDir(p.BatchesDir)
	if err != nil {
		return nil, fmt.Errorf("batchesDir: %w", err)
	}
	var files []string
	for _, e := range entries {
		if batchName.MatchString(e.Name()) {
			files = append(files, e.Name())
		}
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("No batch-*.json files in %s", p.BatchesDir)
	}
	number := func(f string) string { return strings.TrimLeft(batchName.FindStringSubmatch(f)[1], "0") }
	slices.SortStableFunc(files, func(a, b string) int {
		x, y := number(a), number(b)
		if len(x) != len(y) {
			return len(x) - len(y)
		}
		return strings.Compare(x, y)
	})
	workers := p.Concurrency
	if workers <= 0 {
		workers = 4
	}
	results := make([][]Row, len(files))
	errs := make([]error, len(files))
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(workers, len(files)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				path := filepath.Join(p.BatchesDir, files[i])
				b, err := os.ReadFile(path)
				if err == nil {
					var units []Unit
					if units, err = ParseUnits(b); err == nil {
						results[i], err = l.JudgeBatch(ctx, units, p.JudgeID, p.Call)
					}
				}
				if err != nil {
					errs[i] = fmt.Errorf("%s: %w", path, err)
				}
			}
		}()
	}
	for i := range files {
		next <- i
	}
	close(next)
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	rows := slices.Concat(results...)
	dims := make([]DimRow, len(rows))
	for i, r := range rows {
		dims[i] = DimRow{js.String(optional(r.UID)), r.Scores}
	}
	byUID := map[string]Scores{}
	for _, d := range ZNormalize(dims) {
		byUID[d.UID] = d.Dims
	}
	var out strings.Builder
	for i, r := range rows {
		o, err := r.object()
		if err != nil {
			return nil, err
		}
		o.Set("znorm_dims", scoresObject(byUID[dims[i].UID]))
		if i > 0 {
			out.WriteByte('\n')
		}
		out.WriteString(js.Stringify(o, ""))
	}
	out.WriteByte('\n')
	file := filepath.Join(p.OutDir, "scores-rubric-"+p.JudgeID+".jsonl")
	if err := os.WriteFile(file, []byte(out.String()), 0o644); err != nil {
		return nil, err
	}
	return rows, nil
}
