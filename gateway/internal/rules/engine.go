package rules

import (
	"github.com/abdurore/web_application_firewall/gateway/internal/normalize"
)

// Input is one piece of request data to inspect, tagged with where it came from.
type Input struct {
	Location string // path | query | body | header
	Field    string // query param name, header name, or "cookie:<name>"; "" for path/body
	Value    string // raw value; normalisation happens inside Evaluate
}

// Verdict is the result of scoring a request.
type Verdict struct {
	Score      int
	Matches    []string // ids of rules that matched, in rule-file order of first match
	Categories []string // unique categories of the matched rules
	Top        *Input   // the input that triggered the highest-scoring rule (nil if no match)
}

// Evaluate normalises each input and sums the scores of matching rules.
// A rule counts once per request, even if it matches several inputs.
func (rs *RuleSet) Evaluate(inputs []Input) Verdict {
	var v Verdict
	hit := map[string]bool{}
	seenCat := map[string]bool{}
	topScore := 0
	for i := range inputs {
		in := &inputs[i]
		text := normalize.Normalize(in.Value)
		if text == "" {
			continue
		}
		for _, r := range rs.Rules {
			if !r.Enabled || hit[r.ID] || !r.appliesTo(in.Location) {
				continue
			}
			if !r.re.MatchString(text) {
				continue
			}
			hit[r.ID] = true
			v.Score += r.Score
			v.Matches = append(v.Matches, r.ID)
			if !seenCat[r.Category] {
				seenCat[r.Category] = true
				v.Categories = append(v.Categories, r.Category)
			}
			// Strictly greater: on a tie the first input found stays the "top" one.
			if r.Score > topScore {
				topScore = r.Score
				v.Top = in
			}
		}
	}
	return v
}
