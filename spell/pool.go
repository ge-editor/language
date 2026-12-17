//go:build cgo

package spell

import (
	"bufio"
	"os"
	"strings"
	"sync"
	"sync/atomic"
)

// Shared dictionaries.
//
// A Hunspell dictionary takes several MB once loaded, and every buffer that
// has the spell check on has an engine (the minibuffer sessions too). The
// engines of the same language and language mode load the same files, so the
// loaded dictionaries are shared: one per (affix file, dictionary file,
// personal dictionary), counted by the engines that use it, and closed when
// the last one is closed.
//
// What an engine accepts for itself only (Ignore) is not put in the shared
// dictionary: the engine keeps it (engine.ignored). What is put in it (the
// words of the personal dictionary, Add) is meant for every buffer.

// sharedDict is a loaded dictionary and the engines that use it.
type sharedDict struct {
	key  string
	hs   *hunspell
	refs int // guarded by dictPool.mu

	// gen changes whenever a word is added (addWord), so that the engines
	// forget the answers they remembered (engine.cache).
	gen atomic.Uint64
}

var dictPool = struct {
	mu    sync.Mutex
	dicts map[string]*sharedDict
}{dicts: map[string]*sharedDict{}}

// acquireDict returns the dictionary of aff and dic, loading it the first
// time. The words of the personal dictionary file personal ("" for none) are
// added when it is loaded. Every acquireDict needs a releaseDict.
func acquireDict(aff, dic, personal string) (*sharedDict, error) {
	key := aff + "\x00" + dic + "\x00" + personal

	dictPool.mu.Lock()
	defer dictPool.mu.Unlock()

	if d := dictPool.dicts[key]; d != nil {
		d.refs++
		return d, nil
	}

	hs, err := openHunspell(aff, dic)
	if err != nil {
		return nil, err
	}
	loadPersonal(hs, personal)

	d := &sharedDict{key: key, hs: hs, refs: 1}
	dictPool.dicts[key] = d
	return d, nil
}

// releaseDict gives d back: the last engine that used it closes it.
func releaseDict(d *sharedDict) {
	if d == nil {
		return
	}
	dictPool.mu.Lock()
	defer dictPool.mu.Unlock()

	d.refs--
	if d.refs > 0 {
		return
	}
	if dictPool.dicts[d.key] == d {
		delete(dictPool.dicts, d.key)
	}
	d.hs.close()
}

// addWord makes word correct in d, for every engine that uses it.
func (d *sharedDict) addWord(word string) {
	d.hs.add(word)
	d.gen.Add(1)
}

// loadPersonal adds the words of the personal dictionary file path to hs (one
// per line; empty lines and lines that start with # are skipped).
func loadPersonal(hs *hunspell, path string) {
	if path == "" {
		return
	}
	f, err := os.Open(path)
	if err != nil {
		return // there is none yet
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		w := strings.TrimSpace(sc.Text())
		if w != "" && !strings.HasPrefix(w, "#") {
			hs.add(w)
		}
	}
}
