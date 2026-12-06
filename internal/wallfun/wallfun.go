// Package wallfun holds the bundled words, jokes and riddles the wall page
// falls back on when AI is off or a request fails.
package wallfun

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed fallback.json
var raw []byte

// Word, Joke and Riddle are the entries of the bundled list.
type Word struct{ Word, Part, Meaning, Example string }
type Joke struct{ Text string }
type Riddle struct{ Question, Answer string }

// Lists is the whole bundled list.
type Lists struct {
	Words   []Word
	Jokes   []Joke
	Riddles []Riddle
}

// Load reads the bundled list.
func Load() (*Lists, error) {
	var l Lists
	if err := json.Unmarshal(raw, &l); err != nil {
		return nil, fmt.Errorf("reading bundled wall list: %w", err)
	}
	return &l, nil
}

// Key is how an item is recorded in the history of what was shown.
func Key(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
