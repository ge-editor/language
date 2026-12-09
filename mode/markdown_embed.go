package mode

import "github.com/ge-editor/editorleaf/embed"

// The images of Markdown ("![alt](path)" alone on a row) are shown in the
// editor (see editorleaf/embed).
func init() {
	embed.RegisterDetector("markdown", embed.MarkdownImage)
}
