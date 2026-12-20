package analyze

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/unlicensedthought/llm-rewrite-cost-quality/internal/js"
)

// Dims holds the numeric dimension scores of one judge row.
type Dims map[string]float64

type candidate struct {
	segmentID, tier, requestedModel, modelVersion, rewritten any
	cacheRequested, ok, verifierPasses, hasUsage             bool
	cost, inTok, cachedTok, outTok                           float64
}

type unit struct{ segmentID, tier, requestedModel, rewritten any }

type score struct {
	uid     string
	judge   string
	dims    Dims
	hasDims bool
}

// Run is a loaded run directory.
type Run struct {
	candidates []*candidate
	unitOrder  []string
	units      map[string]unit
	scores     []score
}

func object(v any, what string) (*js.Object, error) {
	o, ok := v.(*js.Object)
	if !ok {
		return nil, fmt.Errorf("%s: expected a JSON object, got %s", what, js.Stringify(v, ""))
	}
	return o, nil
}

func readJSONL(file string, row func(*js.Object) error) error {
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	text := string(b)
	lead := strings.Count(text[:len(text)-len(strings.TrimLeftFunc(text, js.IsSpace))], "\n")
	for i, line := range strings.Split(js.Trim(text), "\n") {
		if line == "" {
			continue
		}
		at := fmt.Sprintf("%s:%d", file, lead+i+1)
		v, err := js.Parse([]byte(line))
		if err != nil {
			return fmt.Errorf("%s: %w", at, err)
		}
		o, err := object(v, at)
		if err != nil {
			return err
		}
		if err := row(o); err != nil {
			return fmt.Errorf("%s: %w", at, err)
		}
	}
	return nil
}

func parseCandidate(o *js.Object) (*candidate, error) {
	c := &candidate{
		segmentID: o.Get("segment_id"), tier: o.Get("tier"), requestedModel: o.Get("requested_model"),
		modelVersion: o.Get("model_version"), rewritten: o.Get("rewritten_text"),
		cacheRequested: js.Truthy(o.Get("cache_requested")), ok: js.Truthy(o.Get("ok")),
		verifierPasses: o.Get("verifier_passes") == true, hasUsage: js.Truthy(o.Get("usage")),
	}
	if !c.hasUsage {
		return c, nil
	}
	u, err := object(o.Get("usage"), "usage")
	if err != nil {
		return nil, err
	}
	for k, dst := range map[string]*float64{"estimatedCostUsd": &c.cost, "inputTokens": &c.inTok, "cachedTokens": &c.cachedTok, "outputTokens": &c.outTok} {
		v := u.Get(k)
		if !js.Truthy(v) {
			continue
		}
		f, ok := v.(float64)
		if !ok {
			return nil, fmt.Errorf("usage.%s is not a number: %s", k, js.Stringify(v, ""))
		}
		*dst = f
	}
	return c, nil
}

var scoreFile = regexp.MustCompile(`^scores-.*\.jsonl$`)

// LoadRun reads candidates.jsonl, judge-batches.json and every scores-*.jsonl in dir.
func LoadRun(dir string) (*Run, error) {
	run := &Run{units: map[string]unit{}}
	if err := readJSONL(filepath.Join(dir, "candidates.jsonl"), func(o *js.Object) error {
		c, err := parseCandidate(o)
		run.candidates = append(run.candidates, c)
		return err
	}); err != nil {
		return nil, err
	}
	batchFile := filepath.Join(dir, "judge-batches.json")
	b, err := os.ReadFile(batchFile)
	if err != nil {
		return nil, err
	}
	doc, err := js.Parse(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", batchFile, err)
	}
	o, err := object(doc, batchFile)
	if err != nil {
		return nil, err
	}
	batches, ok := o.Get("batches").([]any)
	if !ok {
		return nil, fmt.Errorf("%s: batches is not an array", batchFile)
	}
	for _, batch := range batches {
		list, ok := batch.([]any)
		if !ok {
			return nil, fmt.Errorf("%s: batches holds a non-array", batchFile)
		}
		for _, e := range list {
			u, err := object(e, batchFile+": unit")
			if err != nil {
				return nil, err
			}
			k := js.Key(u.Get("uid"))
			if _, seen := run.units[k]; !seen {
				run.unitOrder = append(run.unitOrder, k)
			}
			run.units[k] = unit{u.Get("segment_id"), u.Get("tier"), u.Get("requested_model"), u.Get("rewritten_text")}
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		if scoreFile.MatchString(e.Name()) {
			files = append(files, e.Name())
		}
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no scores-*.jsonl in %s", dir)
	}
	js.Sort(files)
	for _, f := range files {
		if err := readJSONL(filepath.Join(dir, f), func(o *js.Object) error {
			judge, ok := o.Get("judge").(string)
			if !ok {
				return fmt.Errorf("judge is not a string")
			}
			s := score{uid: js.Key(o.Get("uid")), judge: judge, dims: Dims{}}
			if d, ok := o.Get("dims").(*js.Object); ok {
				s.hasDims = true
				for _, k := range d.Keys() {
					if f, ok := d.Get(k).(float64); ok {
						s.dims[k] = f
					}
				}
			}
			run.scores = append(run.scores, s)
			return nil
		}); err != nil {
			return nil, err
		}
	}
	return run, nil
}
