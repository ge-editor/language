//go:build cgo

package spell

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	espell "github.com/ge-editor/editorleaf/spell"
)

// The engine that editorleaf/spell uses. Linking this package registers it
// (see ge/register_spell.go), like the tree-sitter parsers.
func init() {
	espell.Register(func(lang string) (espell.Engine, error) { return newEngine(lang) })
}

// cacheLimit is how many different words the engine remembers the answer for.
const cacheLimit = 50000

// The dictionaries are shared by the engines of the same language and mode
// (see pool.go); the rest is the engine's own.
type engine struct {
	main     *sharedDict   // the dictionary of the language, with the personal words
	aff      string        // the affix file of the language
	extras   []*sharedDict // the dictionaries of the language mode (LoadMode)
	lang     string
	personal string // the file of the personal dictionary

	ignored  map[string]bool // the words of Ignore: this engine only
	cache    map[string]bool
	cacheGen uint64 // the generations of the dictionaries the cache is for
}

func newEngine(lang string) (*engine, error) {
	aff, dic, err := findDictionary(lang)
	if err != nil {
		return nil, err
	}
	personal := personalDictionaryPath(lang)
	main, err := acquireDict(aff, dic, personal)
	if err != nil {
		return nil, err
	}
	e := &engine{
		main:     main,
		aff:      aff,
		lang:     lang,
		personal: personal,
		ignored:  map[string]bool{},
		cache:    map[string]bool{},
	}
	e.cacheGen = e.dictGen()
	return e, nil
}

// dictGen is the sum of the generations of the dictionaries of e: it changes
// when a word was added to one of them (by any engine).
func (e *engine) dictGen() uint64 {
	if e.main == nil {
		return 0
	}
	g := e.main.gen.Load()
	for _, x := range e.extras {
		g += x.gen.Load()
	}
	return g
}

// Misspelled implements editorleaf/spell.Engine: the words of a text.
func (e *engine) Misspelled(text []byte) []espell.Range {
	return e.check(tokens(text))
}

// MisspelledCode implements editorleaf/spell.CodeEngine: the words of the
// identifiers of a program.
func (e *engine) MisspelledCode(text []byte) []espell.Range {
	return e.check(codeTokens(text))
}

// check looks the words up.
func (e *engine) check(toks []token) []espell.Range {
	if g := e.dictGen(); g != e.cacheGen {
		// Another engine added a word to a shared dictionary.
		e.cache = map[string]bool{}
		e.cacheGen = g
	}
	var out []espell.Range
	for _, t := range toks {
		ok, known := e.cache[t.word]
		if !known {
			ok = e.spellWord(t.word)
			if len(e.cache) >= cacheLimit {
				e.cache = map[string]bool{}
			}
			e.cache[t.word] = ok
		}
		if !ok {
			out = append(out, espell.Range{Start: t.start, End: t.end})
		}
	}
	return out
}

// spellWord: the word is right in the dictionary of the language or in one of
// the language mode.
func (e *engine) spellWord(word string) bool {
	if e.main == nil || e.ignored[word] {
		return true // closed: do not flag anything
	}
	if e.main.hs.spell(word) {
		return true
	}
	for _, x := range e.extras {
		if x.hs.spell(word) {
			return true
		}
	}
	return false
}

// LoadMode implements editorleaf/spell.ModeEngine: it adds the dictionaries
// named after a language mode (see dict.go). A dictionary that cannot be
// opened is not an error of the whole check: it is reported in warnings.
func (e *engine) LoadMode(mode string) (loaded, warnings []string) {
	if e.main == nil {
		return nil, nil
	}
	for _, d := range modeDictionaries(mode, e.aff) {
		x, err := acquireDict(d.aff, d.dic, "")
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", d.name, err))
			continue
		}
		e.extras = append(e.extras, x)
		if len(loaded) == 0 || loaded[len(loaded)-1] != d.name {
			loaded = append(loaded, d.name)
		}
	}
	e.cache = map[string]bool{} // what was misspelled may be right now
	e.cacheGen = e.dictGen()
	return loaded, warnings
}

// Suggest implements editorleaf/spell.Engine. The suggestions come from the
// dictionary of the language only.
func (e *engine) Suggest(word string, n int) []string {
	if e.main == nil {
		return nil
	}
	s := e.main.hs.suggest(word)
	if n > 0 && len(s) > n {
		s = s[:n]
	}
	return s
}

// Add implements editorleaf/spell.Engine: the word is accepted now and
// appended to the personal dictionary file.
func (e *engine) Add(word string) error {
	word = strings.TrimSpace(word)
	if word == "" || strings.ContainsAny(word, "\r\n") {
		return fmt.Errorf("not a word: %q", word)
	}
	if e.personal != "" {
		if err := os.MkdirAll(filepath.Dir(e.personal), 0o700); err != nil {
			return err
		}
		f, err := os.OpenFile(e.personal, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, werr := f.WriteString(word + "\n")
		if cerr := f.Close(); werr == nil {
			werr = cerr
		}
		if werr != nil {
			return werr
		}
	}
	// The personal dictionary is for every buffer: the word goes into the
	// shared dictionary, and the other engines see it (dictGen).
	if e.main != nil {
		e.main.addWord(word)
	}
	e.cache = map[string]bool{} // what was misspelled may be right now
	return nil
}

// Ignore implements editorleaf/spell.Engine: the word is accepted by this
// engine (this buffer) until it is closed. It is not put in the shared
// dictionary, which the other buffers use.
func (e *engine) Ignore(word string) {
	e.ignored[word] = true
	e.cache = map[string]bool{} // what was misspelled may be right now
}

// Close implements editorleaf/spell.Engine. The dictionaries are closed when
// the last engine that uses them is closed. Calling it again does nothing.
func (e *engine) Close() {
	if e.main == nil {
		return
	}
	releaseDict(e.main)
	e.main = nil
	for _, x := range e.extras {
		releaseDict(x)
	}
	e.extras = nil
}
