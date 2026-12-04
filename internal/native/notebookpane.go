package native

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"slime/internal/native/slimeclient"
)

// A notebook pane: the pane bar, the review banner of an agent edit, the title, the meta line, a rule and the document.
// The document is one editor that reads as rendered and is typed into in place (notebookpreview.go). The text is stored
// as typed: it never passes through a rich text model (docs/native.md "Read and edit").

const nbFenceBar = sizeControlSm // the bar over a code block

// tileNotebook is the tile of a notebook pane, in the place tileBody has for a terminal.
func (w *workspace) tileNotebook(c *ui.Context, t *tab, p *pane, multi bool, fit func(ui.Element) ui.Element) {
	n := p.nb
	w.nbFrame(c, p)
	focused := t.focused == p.id
	tl := fit(ui.Column(c)).Label("pane " + p.id).Key(p.id)
	if multi {
		tl.Radius(radiusMd).Clip()
		w.tileRing(c, tl, focused)
	}
	tl.Children(func() {
		barGround, titleCol := w.ground(surface), inkMuted
		if focused {
			titleCol = ink
		}
		if !multi && !focused {
			barGround = w.ground(chrome)
		}
		bar := ui.Row(c).FillWidth().Height(sizePanebar).Shrink(0).Padding(0, space1, 0, space3).Gap(space2).Background(barGround).Label("pane bar " + p.id)
		bar.PopoverMenu(w.paneMenu(t, p))
		if bar.Clicked() {
			w.act(func() { p.handle.Focus(c); t.focused = p.id; w.revealPanes(t) })
		}
		bar.Children(func() {
			dot(c, inkFaint)
			bodyStrong(c, strings.TrimSpace(n.title), titleCol).Shrink(2).MinWidth(0)
			mono(c, "Notebook", inkMuted).Shrink(8).MinWidth(0)
			ui.Spacer(c)
			ui.Row(c).Gap(space0_5).Shrink(0).Children(func() {
				// A private notebook does not exist for the agent (§6 rule 12), so this tool is not offered.
				if rec, saved := w.notebook(n.id); !(saved && rec.Private) && iconBtn(c, "ai-magic", "Ask the agent about this notebook", sizeControlSm, false) {
					w.act(func() { w.askAboutNotebookPane(p) })
				}
				w.paneTools(c, t, p, focused)
			})
		})
		pane := ui.Column(c).Grow(1).FillWidth().Background(w.ground(surface)).Focusable().Label("notebook " + strings.TrimSpace(n.title)).Bind(&p.handle)
		pane.ObserveInput(func(ev ui.InputEvent) {
			if ev.Kind == ui.InputPointerDown {
				w.act(func() { w.revealPanes(t) })
			}
		})
		if multi && !focused {
			pane.Opacity(dimAlpha)
		}
		pane.Children(func() { w.notebookBody(c, t, p) })
	})
}

// nbFrame follows the pane's edits for the autosave and saves when it is due.
func (w *workspace) nbFrame(c *ui.Context, p *pane) {
	n := p.nb
	now := c.Now()
	n.edSync()
	if n.title != n.titleSeen || n.md != n.mdSeen {
		n.titleSeen, n.mdSeen = n.title, n.md
		n.auto.edit(now)
	}
	if n.auto.due(now) {
		w.act(func() { w.nbPump(p) })
	} else if d := n.auto.wake(now); d > 0 {
		c.After(d)
	}
	if rec, ok := w.notebook(n.id); ok && n.id != "" && rec.Rev > n.rev && !n.dirty() {
		w.act(w.followNotebooks)
	}
}

// notebookBody is the reading surface: the banner, the title, the meta line, a rule and the document.
func (w *workspace) notebookBody(c *ui.Context, t *tab, p *pane) {
	n := p.nb
	rec, saved := w.notebook(n.id)
	ui.Column(c).Grow(1).FillWidth().MinHeight(0).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).FillWidth().MaxWidth(sizeReading+2*space8).MinHeight(0).Padding(space6+space1, space8, 0).Children(func() {
			if saved && rec.AgentUnreviewed {
				w.notebookReview(c, rec)
			}
			// The title is the notebook's name: an editable field.
			ui.TextInputBase(c, &n.title).Label("Rename notebook").TextColor(ink).FontSize(displaySize).FontWeight(weightSemibold).FillWidth().Bind(&n.titleH)
			w.notebookMeta(c, t, rec, saved)
			ui.Box(c).FillWidth().Height(1).Background(line).Shrink(0).Margin(space4, 0, space1)
			w.notebookEditor(c, t, p)
		})
	})
}

// notebookReview is the banner on a notebook the agent edited that the user has not reviewed (syncNotebookReview): View
// changes, Undo and Mark reviewed. Only Mark reviewed clears the mark.
func (w *workspace) notebookReview(c *ui.Context, rec slimeclient.Notebook) {
	head := "Edited by the agent"
	if rec.Source == byAgent && rec.LastBy == byAgent {
		head = "Written by the agent"
	}
	if when := agentWhen(rec); when != "" {
		head += " · " + when
	}
	// Wraps (the words' basis is six controls wide), so a narrow
	// pane puts the three buttons under the words instead of squeezing them to a letter a line.
	ui.Row(c).FillWidth().Padding(space2, space3).Gap(space2).Wrap().Radius(radiusMd).Background(hoverGround).AlignItems(ui.Center).Margin(0, 0, space4).
		Label("Agent edit to review").Children(func() {
		iconSized(c, "ai-magic", haze, iconSize)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(sizeControlLg * 6).Children(func() {
			text(c, head, ink, captionSize, weightSemibold).MinWidth(0)
			ui.Text(c, agentEditReview).TextColor(inkMuted).FontSize(captionSize).MaxLines(0)
		})
		id := rec.ID
		// View changes opens History on the version before the agent's edit; Undo restores it.
		if textBtn(c, "View changes", btnGhost) {
			w.act(func() { w.openNotebookHistoryAt(id, "before-agent-edit") })
		}
		if textBtnAs(c, "Undo agent edit", "Undo", btnGhost) {
			w.act(func() { w.undoAgentEdit(id) })
		}
		if textBtn(c, "Mark reviewed", btnPrimary) {
			w.act(func() { w.markNotebookReviewed(id) })
		}
	})
}

func agentWhen(rec slimeclient.Notebook) string {
	if rec.AgentEditedAt == nil {
		return ""
	}
	return whenText(*rec.AgentEditedAt, time.Now())
}

// notebookMeta is the line under the title: Notebook · Updated Mon D · the terminal fences type into (or "No terminal in
// this tab") · Private · History · the Edited by agent badge.
func (w *workspace) notebookMeta(c *ui.Context, t *tab, rec slimeclient.Notebook, saved bool) {
	sep := func() { text(c, "·", inkFaint, captionSize, weightRegular) }
	ui.Row(c).FillWidth().Gap(space2).Wrap().AlignItems(ui.Center).Margin(space2, 0, 0).Label("notebook meta").Children(func() {
		caption(c, "Notebook", inkMuted)
		if saved && !rec.UpdatedAt.IsZero() {
			sep()
			caption(c, "Updated "+clockMD(rec.UpdatedAt), inkMuted)
		}
		sep()
		if term := t.firstTerm(); term != nil {
			ui.Row(c).Height(space4+space1).Padding(0, space1_5).Gap(space1).Radius(radiusXs).AlignItems(ui.Center).Background(hoverGround).
				Tooltip("Shell blocks type into this pane").Label("target " + term.title()).Children(func() {
				dot(c, hostTint(term.host.Color)).Size(space1_5, space1_5)
				text(c, term.title(), ink, kbdSize+space0_5, weightRegular)
			})
		} else {
			caption(c, "No terminal in this tab", inkMuted)
		}
		if saved {
			sep()
			w.metaButton(c, "lock", privateLabel(rec), rec.Private, "Private: the agent cannot see, read or change it. Click to let the agent read it.", "The agent may read and change this notebook. Click to make it private.", func() {
				id := rec.ID
				w.act(func() { w.toggleNotebookPrivate(id) })
			})
			sep()
			w.metaButton(c, "agent-history", "History", false, "", "", func() {
				id := rec.ID
				w.act(func() { w.openNotebookHistory(id) })
			})
			if rec.AgentUnreviewed {
				tag(c, "Edited by agent", signalSoft, signal)
			}
		}
	})
}

// metaButton is .notebook-meta-btn: a quiet text button with an icon. on shows it pressed (Private).
func (w *workspace) metaButton(c *ui.Context, glyph, name string, on bool, tipOn, tipOff string, click func()) {
	b := ui.Row(c).Height(sizeControlSm).Padding(0, space1).Gap(space1).Radius(radiusXs).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(name).Shrink(0)
	col := inkMuted
	switch {
	case on:
		b.Background(accentSoft)
		col = accentInk
	case b.Hovered():
		b.Background(hoverGround)
		col = ink
	}
	tip := tipOff
	if on {
		tip = tipOn
	}
	if tip != "" {
		b.Tooltip(tip)
	}
	b.Children(func() {
		iconSized(c, glyph, col, iconSizeSm)
		text(c, name, col, captionSize, weightRegular)
	})
	if b.Clicked() {
		click()
	}
}

// notebookEditor is the document: MyGo's code editor on the stored Markdown with the live preview over it, in the
// interface font, filling the pane. Lists, tasks and quotes continue on Enter, / at the start of a line offers blocks,
// ⌘F finds, and it lays out only the lines in view, so a long notebook types as fast as a short one.
func (w *workspace) notebookEditor(c *ui.Context, t *tab, p *pane) {
	n := p.nb
	if n.ed == nil {
		b := editor.NewBuffer(n.md)
		b.SetLanguage(editor.LanguageFor("notebook.md"))
		n.ed = &editor.State{Buffer: b, SoftWrap: true, LineNumbers: editor.LineNumbersOff, NoFolding: true, NoActiveLine: true,
			Label: "Markdown document", Placeholder: "Write, or type / for a heading, a to-do or a shell block",
			Font: ui.Font{Family: "system-ui", Size: uiFontSize}}
		n.edMD, n.edVer = n.md, b.Version()
		n.pvVer = b.Version() + 1 // not read yet: any version but this one
	}
	n.ed.Theme = w.notebookEditorTheme(c)
	w.nbPreview(t, p)
	editor.View(c, n.ed).Grow(1).FillWidth().MinHeight(0).Margin(space3, 0, 0).Bind(&n.editH)
	if n.focusEdit {
		n.editH.Focus(c)
		n.focusEdit = false
	}
}

// nbPreview sets the live preview on the editor: read again when the text changed, shown again when the carets moved
// to other lines. A / just typed at the start of a line opens the block menu.
func (w *workspace) nbPreview(t *tab, p *pane) {
	n, st := p.nb, p.nb.ed
	if v := st.Buffer.Version(); v != n.pvVer {
		n.pvVer, n.pv, n.pvShown = v, nbPreviewOf(n.md), false
		n.diagrams = nbDiagrams(n.diagrams, n.pv.fences)
		st.SetLineStyles(n.pv.styles)
		st.SetBlocks(w.fenceBars(t, p, n.pv))
		w.nbSlash(st)
	} else if carets := caretLines(st); slices.Equal(carets, n.pvCarets) && n.pvShown {
		return
	}
	n.pvCarets, n.pvShown = caretLines(st), true
	var rs []editor.Replacement
	for _, m := range n.pv.marks {
		if m.shown(n.pvCarets) {
			continue
		}
		switch m.kind {
		case markHide:
			rs = append(rs, editor.Replacement{Start: m.start, End: m.end})
		case markBullet:
			rs = append(rs, editor.Replacement{Start: m.start, End: m.end, Text: "•", Color: inkMuted})
		case markQuote:
			rs = append(rs, editor.Replacement{Start: m.start, End: m.end, Text: "▎", Color: lineStrong})
		case markTask:
			rs = append(rs, nbTaskBox(st, m))
		}
	}
	st.SetReplacements(rs)
}

// nbTaskBox shows a task's "- [ ]" as a check box; a click puts x or a space in the brackets of the text itself.
func nbTaskBox(st *editor.State, m nbMark) editor.Replacement {
	label, state := "To-do", checkOff
	if m.done {
		label, state = "Done", checkOn
	}
	return editor.Replacement{Start: m.start, End: m.end, Label: label, Interactive: true,
		Content: func(c *ui.Context, e ui.Element, r editor.Replacement) {
			e.Center().Children(func() {
				if checkBox(c, label, state, false) {
					mark := "x"
					if m.done {
						mark = " "
					}
					st.Buffer.Edit(editor.Edit{Start: r.End - 2, End: r.End - 1, Text: mark})
				}
			})
		}}
}

// fenceBars puts a bar above each code block: its language, Copy code, and for a shell block Type into <pane>. A Mermaid
// block's diagram goes under its bar; a press on the diagram goes to the text, so a click puts the caret in the source.
func (w *workspace) fenceBars(t *tab, p *pane, pv nbPreview) []editor.Block {
	out := make([]editor.Block, 0, len(pv.fences))
	for i, f := range pv.fences {
		out = append(out, editor.Block{Line: pv.lines[i], Above: true, Height: nbFenceBar, Interactive: true, Label: "fence " + f.Lang,
			Content: func(c *ui.Context, e ui.Element, _ editor.Block) {
				e.Children(func() { w.fenceBar(c, t, p, f) })
			}})
		if d, ok := p.nb.diagrams[f.Code]; ok && isDiagram(f) {
			out = append(out, editor.Block{Line: pv.lines[i], Above: true, Label: "diagram " + strconv.Itoa(f.Index),
				Content: func(c *ui.Context, e ui.Element, _ editor.Block) { w.nbDiagramView(c, e, d) }})
		}
	}
	return out
}

// nbSlash opens the block menu when the text before the caret is a / alone on its line.
func (w *workspace) nbSlash(st *editor.State) {
	sel := st.Selections()
	if len(sel) != 1 || sel[0].Start() != sel[0].End() {
		return
	}
	at := sel[0].Head
	b := st.Buffer
	pos := b.Pos(at)
	if before := b.Line(pos.Line)[:pos.Col]; strings.TrimSpace(before) == "/" && strings.HasSuffix(before, "/") {
		st.ShowCompletions(at-1, nbSlashItems)
	}
}

// nbSlashItems are the blocks / offers. Each replaces the / and what was typed after it with the block's Markdown.
var nbSlashItems = func() []editor.Completion {
	sh, err := editor.ParseSnippet("```sh\n$0\n```")
	if err != nil {
		panic(err)
	}
	item := func(label, detail, insert string) editor.Completion {
		return editor.Completion{Label: label, Detail: detail, Insert: insert, FilterText: "/" + strings.ToLower(label)}
	}
	return []editor.Completion{
		item("Heading", "##", "## "),
		item("Subheading", "###", "### "),
		item("To-do", "- [ ]", "- [ ] "),
		item("Bulleted list", "-", "- "),
		item("Numbered list", "1.", "1. "),
		item("Quote", ">", "> "),
		{Label: "Shell block", Detail: "```sh", Snippet: sh, FilterText: "/shell block"},
		item("Divider", "---", "---\n"),
	}
}()

// notebookEditorTheme is the editor's look in Slime's tokens: the text in ink on the pane's ground, headings in bold,
// links in haze, code and Markdown marks muted. MyGo's own syntax palette is not ours, so every token kind is set here.
func (w *workspace) notebookEditorTheme(c *ui.Context) *editor.Theme {
	th := editor.DefaultTheme(c.Theme())
	th.Background, th.Text = w.ground(surface), ink
	th.LineNumber, th.ActiveLineNumber = inkFaint, inkMuted
	for i := range th.Tokens {
		th.Tokens[i] = editor.TokenStyle{Color: ink}
	}
	th.Tokens[editor.TokenHeading] = editor.TokenStyle{Color: ink, Bold: true}
	th.Tokens[editor.TokenStrong] = editor.TokenStyle{Color: ink, Bold: true}
	th.Tokens[editor.TokenEmphasis] = editor.TokenStyle{Color: ink, Italic: true}
	th.Tokens[editor.TokenLink] = editor.TokenStyle{Color: haze}
	for _, k := range []editor.TokenKind{editor.TokenCode, editor.TokenComment, editor.TokenMeta, editor.TokenPunctuation} {
		th.Tokens[k] = editor.TokenStyle{Color: inkMuted}
	}
	return th
}

// fenceBar is one code block's bar: the language, Copy code, and for a shell block Type into <pane>. The fence comes from
// the stored Markdown parsed by fences, as slime serve will compare it.
func (w *workspace) fenceBar(c *ui.Context, t *tab, p *pane, f fence) {
	idx := f.Index
	ui.Row(c).FillWidth().Height(nbFenceBar).Padding(0, space1, 0, space3).Gap(space1).AlignItems(ui.Center).
		Background(stage).Radius(radiusSm).Children(func() {
		text(c, f.Lang, inkMuted, captionSize, weightRegular).Font(monoStack)
		ui.Spacer(c)
		copyName := "Copy code"
		if textBtnAs(c, fenceName(copyName, idx), copyName, btnGhost) {
			code := f.Code
			w.act(func() { w.copy(code, "") })
		}
		if f.Shell {
			// The bar always has it: "Type into <pane>", or "Type into pane" with no terminal beside the notebook,
			// and pressing it then says "Split a terminal beside this notebook first".
			name, tip := "Type into pane", "Split a terminal beside this notebook first."
			if term := t.firstTerm(); term != nil {
				name, tip = "Type into "+term.title(), "Shows the command for "+term.title()+" first. Nothing is typed until you confirm."
			}
			ui.Row(c).Shrink(0).Tooltip(tip).Children(func() {
				if textBtnAs(c, fenceName(name, idx), name, btnGhost) {
					w.act(func() { w.typeNotebookFence(p, f) })
				}
			})
		}
	})
}

// fenceName tells one fence's button from another's for assistive technology and the tester: "Copy code" for the first
// block, "Copy code 2" for the one after it, by the block's index.
func fenceName(name string, index int) string { return name + " " + strconv.Itoa(index) }
