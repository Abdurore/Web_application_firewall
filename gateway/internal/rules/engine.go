package rules

import (
	"github.com/abdurore/web_application_firewall/gateway/internal/normalize"
)

// Input is one piece of request data to inspect, tagged with where it came from.
type Input struct {
	Location string // path | query | body | header
	Value    string // raw value; normalisation happens inside Evaluate
}

// Verdict is the result of scoring a request.
type Verdict struct {
	Score   int
	Matches []string // ids of rules that matched
}

// Evaluate normalises each input and sums the scores of matching rules.
// A rule counts once per request, even if it matches several inputs.
func (rs *RuleSet) Evaluate(inputs []Input) Verdict {
	var v Verdict
	hit := map[string]bool{}
	for _, in := range inputs {
		text := normalize.Normalize(in.Value)
		if text == "" {
			continue
		}
		for _, r := range rs.Rules {
			if !r.Enabled || hit[r.ID] || !r.appliesTo(in.Location) {
				continue
			}
			if r.re.MatchString(text) {
				hit[r.ID] = true
				v.Score += r.Score
				v.Matches = append(v.Matches, r.ID)
			}
		}
	}
	return v
}
