package cmd

import (
	"fmt"
	"strings"

	"github.com/gorodulin/prj/internal/project"
)

// query is the parsed form of the words given to "prj find": a list of
// alternatives joined by OR. A project matches the query when it matches
// every word of at least one alternative. The zero query has no
// alternatives and matches every project.
type query struct {
	alternatives [][]string // lower-cased words; no alternative is empty
}

// parseQuery turns command-line arguments into a query. Each argument is one
// token: a word, a phrase (an argument containing spaces), or an operator.
// "or" separates alternatives and "and" is accepted between words and
// ignored, both in any letter case. Adjacent words are joined by an implied
// "and", which binds tighter than "or".
func parseQuery(args []string) (query, error) {
	var q query
	var current []string
	closeAlternative := func() error {
		if len(current) == 0 {
			return fmt.Errorf("OR needs words on both sides (e.g. prj find moto OR bike)")
		}
		q.alternatives = append(q.alternatives, current)
		current = nil
		return nil
	}

	for _, arg := range args {
		token := strings.ToLower(arg)
		switch {
		case strings.TrimSpace(token) == "":
			return query{}, fmt.Errorf("empty search word")
		case token == "and":
			continue
		case token == "or":
			if err := closeAlternative(); err != nil {
				return query{}, err
			}
		default:
			current = append(current, token)
		}
	}

	if len(q.alternatives) == 0 && len(current) == 0 {
		// No words at all: either no arguments, or nothing but "and".
		if len(args) > 0 {
			return query{}, fmt.Errorf("no search words given, only AND; the word itself can only be searched as part of a longer quoted phrase")
		}
		return query{}, nil
	}
	if err := closeAlternative(); err != nil {
		return query{}, err
	}
	return q, nil
}

// isEmpty reports whether the query has no words.
func (q query) isEmpty() bool {
	return len(q.alternatives) == 0
}

// matches reports whether p matches every word of some alternative. An
// empty query matches every project.
func (q query) matches(p project.Project) bool {
	if q.isEmpty() {
		return true
	}
	h := newHaystack(p)
	for _, words := range q.alternatives {
		if h.containsAll(words) {
			return true
		}
	}
	return false
}

// joinsWords reports whether some alternative holds two or more words, so
// that joining them with OR instead could match more projects.
func (q query) joinsWords() bool {
	for _, words := range q.alternatives {
		if len(words) > 1 {
			return true
		}
	}
	return false
}

// anyWord returns the query with every word made its own alternative: what
// the user gets by writing OR between all the words.
func (q query) anyWord() query {
	var widened query
	for _, words := range q.alternatives {
		for _, w := range words {
			widened.alternatives = append(widened.alternatives, []string{w})
		}
	}
	return widened
}

// haystack is the lower-cased text of one project that query words are
// searched in: its ID, title and tags.
type haystack struct {
	fields []string
}

func newHaystack(p project.Project) haystack {
	fields := make([]string, 0, len(p.Tags)+2)
	fields = append(fields, strings.ToLower(p.ID), strings.ToLower(p.Title))
	for _, t := range p.Tags {
		fields = append(fields, strings.ToLower(t))
	}
	return haystack{fields: fields}
}

// contains reports whether word is a substring of any single field. A
// phrase therefore has to sit inside one field; it never spans two.
func (h haystack) contains(word string) bool {
	for _, f := range h.fields {
		if strings.Contains(f, word) {
			return true
		}
	}
	return false
}

func (h haystack) containsAll(words []string) bool {
	for _, w := range words {
		if !h.contains(w) {
			return false
		}
	}
	return true
}
