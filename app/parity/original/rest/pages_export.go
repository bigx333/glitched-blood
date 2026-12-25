package pages

import (
	"glitched-nova/internal/ui/markdown"
	"glitched-nova/internal/ui/state"
)

// ZZMarkdown gives the options of a page's Markdown.
func ZZMarkdown(p *Pages, st *state.AppState) *markdown.Options {
	p.ensureMarkdownLinks(st)
	return &p.MarkdownOpts
}
