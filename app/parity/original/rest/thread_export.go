package thread

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"glitched-nova/internal/ui/blockedit"
	"glitched-nova/internal/ui/markdown"
	"glitched-nova/internal/ui/state"
	"glitched-nova/internal/ui/theme"
)

// ZZChatMarkdown gives the options of a chat's reply.
func ZZChatMarkdown(st *state.AppState, id string, p theme.Palette, c *ui.Context) *markdown.Options {
	return buildMarkdownOptions(st, id, p, c, true)
}

// ZZEditor is the composer's editor in its box, without the rest of the composer.
func ZZEditor(draft string) (ui.Element, *blockedit.Doc) {
	cs := newComposerState()
	doc := cs.editor.document(draft)
	c := ui.Current()
	pFn := func() theme.Palette { return theme.Current() }
	mdPalFn := func() composerMarkdownPalette { return composerMarkdownPaletteFor(pFn()) }
	box := ui.Column().Key("zz-editor-box").Style(style.Width(style.Fill), style.Padding(composerTextPadTop, composerTextPadX, theme.Space12, composerTextPadX))
	box.Children(func() {
		p := ui.Untrack(pFn)
		ed := blockedit.Editor(doc, blockedit.Options{
			Label: "Message", Placeholder: "Ask anything, or describe a task",
			FontSize: composerEditorFontSize, LineHeight: composerEditorLineHeight,
			Theme: composerEditorTheme(p.Text, p.TextMuted),
			Spans: func(i int, st richtext.ParagraphStyle, sp []ui.Span) []ui.Span {
				return ui.Untrack(func() []ui.Span {
					return composerSpans(doc, &cs.markdown, mdPalFn(), &cs.codeHL, cs.codeHL.themeFor(c.Theme()))(i, st, sp)
				})
			},
			SpansVersion: func() int {
				cs.markdown.rangesFor(doc.Markdown(), mdPalFn())
				cs.codeHL.sync(doc, cs.codeHL.themeFor(c.Theme()))
				return cs.markdown.gen + cs.codeHL.gen
			},
			Space: composerCodeSpace(doc),
		}).Key("zz-editor").Ref(&cs.Editor)
		ed.Style(style.Width(style.Fill), style.MinHeight(composerEditorMinHeight), style.MaxHeight(composerEditorMaxHeight))
		ed.Draw(func(pt *ui.Painter, r ui.Rect) {
			cards := composerCodeCardRects(doc.Blocks(), doc.Document().VisibleParagraphs(), r.X, r.W, r.Y, 1e4)
			paintComposerCodeCards(pt, cards, r, ui.Untrack(pFn))
			cs.codePicker.follow(c, cards, r)
		})
		renderComposerCodeHeaders(cs, doc, "zz", pFn)
	})
	return box, doc
}
