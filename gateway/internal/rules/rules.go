// Package rules loads detection rules from YAML, compiles them, and scores input against them.
package rules

import (
	"fmt"
	"os"
	"regexp"

	"gopkg.in/yaml.v3"
)

// Rule is one detection rule. The yaml tags map file keys to fields.
type Rule struct {
	ID       string   `yaml:"id"`
	Name     string   `yaml:"name"`
	Category string   `yaml:"category"`
	Pattern  string   `yaml:"pattern"`
	Score    int      `yaml:"score"`
	Enabled  bool     `yaml:"enabled"`
	Targets  []string `yaml:"targets"`

	re *regexp.Regexp // compiled once at load time (lowercase first letter = private)
}

// RuleSet is an immutable, validated list of rules.
type RuleSet struct {
	Rules []*Rule
}

type file struct {
	Rules []*Rule `yaml:"rules"`
}

var validTargets = map[string]bool{"path": true, "query": true, "body": true, "header": true}

// Parse validates and compiles rules from YAML bytes. Any problem returns an error,
// so a typo can never silently disable protection.
func Parse(data []byte) (*RuleSet, error) {
	var f file
	if err := yaml.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("parse yaml: %w", err)
	}
	// An empty or half-written file parses as "zero rules" without error. Accepting it
	// would silently switch protection off, so it is an error.
	if len(f.Rules) == 0 {
		return nil, fmt.Errorf("rules file defines no rules")
	}
	seen := map[string]bool{}
	for _, r := range f.Rules {
		if r.ID == "" || r.Pattern == "" {
			return nil, fmt.Errorf("rule %q: id and pattern are required", r.ID)
		}
		if seen[r.ID] {
			return nil, fmt.Errorf("duplicate rule id %q", r.ID)
		}
		seen[r.ID] = true
		if r.Score < 1 {
			return nil, fmt.Errorf("rule %s: score must be >= 1", r.ID)
		}
		for _, t := range r.Targets {
			if !validTargets[t] {
				return nil, fmt.Errorf("rule %s: unknown target %q", r.ID, t)
			}
		}
		re, err := regexp.Compile(r.Pattern)
		if err != nil {
			return nil, fmt.Errorf("rule %s: bad pattern: %w", r.ID, err)
		}
		r.re = re
	}
	return &RuleSet{Rules: f.Rules}, nil
}

// LoadFile reads and parses a rules file.
func LoadFile(path string) (*RuleSet, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

func (r *Rule) appliesTo(location string) bool {
	if len(r.Targets) == 0 {
		return true
	}
	for _, t := range r.Targets {
		if t == location {
			return true
		}
	}
	return false
}
