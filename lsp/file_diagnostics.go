package lsp

import (
	"bytes"
	"os"
	"path/filepath"
)

// Diagnostics of files that are not open.
//
// A server reports more than the open documents: gopls analyzes whole
// packages and publishes the diagnostics of every file of them, open in the
// editor or not. Those of an open document go to its session (and
// OnDiagnostics); the others have no mirror to convert their positions with,
// and used to be dropped. They are now converted against the file on disk,
// which is what the server analyzed for a file the editor has not opened,
// and handed to OnFileDiagnostics.
//
// The Manager remembers which server reported a file, so that the
// diagnostics are cleared when that server goes away, and when the file is
// opened (from then on its session is the source; see Manager.Open).

// FileDiagnostic is a diagnostic of a file that is not open, with its range
// in ge coordinates (row, byte column) of the file on disk.
type FileDiagnostic struct {
	Diagnostic
	// Text is the line of Start ("" if the file could not be read).
	Text string
}

// fileDiagOwner is the server that reported a file not open: its key, and
// the path handed to OnFileDiagnostics.
type fileDiagOwner struct {
	server string
	path   string
}

// fileDiagnostics handles a publishDiagnostics for a URI that has no
// session: it converts the diagnostics against the file on disk and hands
// them to OnFileDiagnostics. srv is the server that sent them (nil if not
// known). Called on the server's read goroutine.
func (m *Manager) fileDiagnostics(srv *server, p *publishDiagnosticsParams) {
	if m.opts.OnFileDiagnostics == nil || m.stopping.Load() {
		return
	}
	path, err := URIToPath(p.URI)
	if err != nil {
		return
	}
	path = filepath.Clean(path)

	srvKey := ""
	enc := PositionEncodingUTF16
	if srv != nil {
		srvKey = srv.key
		enc = srv.client.Capabilities().Encoding()
	}

	m.uriMu.Lock()
	if m.byURI[p.URI] != nil { // opened meanwhile: the session is the source
		m.uriMu.Unlock()
		return
	}
	_, known := m.fileDiags[p.URI]
	if len(p.Diagnostics) == 0 {
		delete(m.fileDiags, p.URI)
	} else {
		m.fileDiags[p.URI] = fileDiagOwner{server: srvKey, path: path}
	}
	m.uriMu.Unlock()

	if len(p.Diagnostics) == 0 {
		if known {
			m.dispatchFileDiagnostics(path, nil)
		}
		return
	}

	var lines [][]byte
	if data, err := os.ReadFile(path); err == nil {
		lines = bytes.Split(data, []byte{'\n'})
		for i, l := range lines {
			lines[i] = bytes.TrimSuffix(l, []byte{'\r'})
		}
	}
	m.dispatchFileDiagnostics(path, convertFileDiagnostics(p.Diagnostics, lines, enc))
}

// dispatchFileDiagnostics calls OnFileDiagnostics on the UI goroutine.
func (m *Manager) dispatchFileDiagnostics(path string, items []FileDiagnostic) {
	m.opts.Dispatch(func() {
		m.opts.OnFileDiagnostics(path, items)
	})
}

// forgetFileDiagnostics clears the diagnostics of the files not open that
// were reported by the server with key srvKey (every server if srvKey is
// ""). Any goroutine.
func (m *Manager) forgetFileDiagnostics(srvKey string) {
	if m.opts.OnFileDiagnostics == nil {
		return
	}
	var paths []string
	m.uriMu.Lock()
	for uri, o := range m.fileDiags {
		if srvKey == "" || o.server == srvKey {
			paths = append(paths, o.path)
			delete(m.fileDiags, uri)
		}
	}
	m.uriMu.Unlock()
	for _, p := range paths {
		m.dispatchFileDiagnostics(p, nil)
	}
}

// convertFileDiagnostics maps wire diagnostics to ge coordinates with the
// lines of the file (nil if it could not be read: the characters are then
// taken as byte columns, which is right for ASCII text).
func convertFileDiagnostics(list []wireDiagnostic, lines [][]byte, enc string) []FileDiagnostic {
	pos := func(p Position) Pos {
		row := int(p.Line)
		if row < len(lines) {
			return Pos{Row: row, Col: decodeColumn(lines[row], p.Character, enc)}
		}
		return Pos{Row: row, Col: int(p.Character)}
	}

	out := make([]FileDiagnostic, 0, len(list))
	for _, w := range list {
		sev := DiagnosticSeverity(w.Severity)
		if sev < SeverityError || sev > SeverityHint {
			sev = SeverityError // as convertDiagnostics
		}
		d := FileDiagnostic{
			Diagnostic: Diagnostic{
				Start:    pos(w.Range.Start),
				End:      pos(w.Range.End),
				Severity: sev,
				Code:     codeString(w.Code),
				Source:   w.Source,
				Message:  w.Message,
			},
		}
		if r := int(w.Range.Start.Line); r < len(lines) {
			d.Text = string(lines[r])
		}
		out = append(out, d)
	}
	return out
}
