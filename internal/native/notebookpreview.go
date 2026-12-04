package native

import (
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// The notebook's live preview (docs/native.md "Read and edit"): one editor on the stored Markdown that reads like the
// rendered document. Marks hide (#, **, *, `, a link's brackets and address), a bullet shows as a dot, a task as a check
// box, a quote's > as a bar, headings are larger and code is mono under a bar with Copy and Type; on the lines with a
// caret every mark shows as typed, to edit. Only how the text looks changes: the buffer, and so what is saved and typed,
// is the text as typed.

var (
	nbHeading  = regexp.MustCompile(`^(#{1,6}) `)
	nbTask     = regexp.MustCompile(`^\s*([-*+] \[([ xX])\]) `)
	nbBullet   = regexp.MustCompile(`^\s*([-*+]) `)
	nbQuote    = regexp.MustCompile(`^\s*(> ?)`)
	nbEmphasis = regexp.MustCompile("(\\*\\*|\\*|`)([^*`]+)(\\*\\*|\\*|`)")
	nbLink     = regexp.MustCompile(`(\[)[^\]]+(\]\([^)\s]*\))`)
)

type nbMarkKind uint8

const (
	markHide   nbMarkKind = iota // shows nothing
	markBullet                   // shows a dot
	markQuote                    // shows a bar
	markTask                     // shows a check box that a click toggles
)

// nbMark is a range of the text the preview shows otherwise while no caret is on its lines first to last.
type nbMark struct {
	start, end  int
	first, last int
	kind        nbMarkKind
	done        bool
}

// nbPreview is what the preview found in one version of the text.
type nbPreview struct {
	marks  []nbMark
	styles []editor.LineStyle
	fences []fence
	lines  []int // the first line of each fence, by fences' order
}

// nbPreviewOf reads md: fences with MyGo's Markdown parser (as fences does for Type), the rest a line at a time.
func nbPreviewOf(md string) (pv nbPreview) {
	starts := []int{0}
	for i := 0; i < len(md); i++ {
		if md[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	lineOf := func(off int) int { return sort.SearchInts(starts, off+1) - 1 }
	lineEnd := func(l int) int { // the start of the next line: hiding to there takes the line's row away
		if l+1 < len(starts) {
			return starts[l+1]
		}
		return len(md)
	}
	text := func(l int) string { return strings.TrimSuffix(md[starts[l]:lineEnd(l)], "\n") }
	code := map[int]bool{}
	pv.fences = fences(md)
	for _, f := range pv.fences {
		first, last := lineOf(f.Start), lineOf(max(f.Start, f.End-1))
		pv.lines = append(pv.lines, first)
		for l := first; l <= last; l++ {
			code[l] = true
			pv.styles = append(pv.styles, editor.LineStyle{Line: l, Font: ui.Font{Family: monoStack, Size: captionSize}})
		}
		closed := false
		for _, l := range []int{first, last} {
			if t := strings.TrimSpace(text(l)); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
				pv.marks = append(pv.marks, nbMark{start: starts[l], end: lineEnd(l), first: first, last: last})
				closed = l == last && last > first
			}
			if first == last {
				break
			}
		}
		// A diagram reads as its picture: its source hides too, while no caret is in it. A diagram still being typed
		// (no closing fence) keeps its source.
		if isDiagram(f) && closed && last > first+1 {
			pv.marks = append(pv.marks, nbMark{start: starts[first+1], end: starts[last], first: first, last: last})
		}
	}
	for l := range starts {
		if code[l] {
			continue
		}
		s, at := text(l), starts[l]
		hide := func(a, b int) { pv.marks = append(pv.marks, nbMark{start: at + a, end: at + b, first: l, last: l}) }
		if m := nbHeading.FindStringSubmatchIndex(s); m != nil {
			hide(0, m[1])
			size := uiFontSize
			if m[3]-m[2] <= 2 { // # and ## read as the body's H2, under the title (§18 "One title")
				size = titleSize
			}
			pv.styles = append(pv.styles, editor.LineStyle{Line: l, Font: ui.Font{Size: size, Weight: weightSemibold}})
		}
		if m := nbQuote.FindStringSubmatchIndex(s); m != nil {
			pv.marks = append(pv.marks, nbMark{start: at + m[2], end: at + m[3], first: l, last: l, kind: markQuote})
		}
		if m := nbTask.FindStringSubmatchIndex(s); m != nil {
			pv.marks = append(pv.marks, nbMark{start: at + m[2], end: at + m[3], first: l, last: l, kind: markTask, done: s[m[4]] != ' '})
		} else if m := nbBullet.FindStringSubmatchIndex(s); m != nil {
			pv.marks = append(pv.marks, nbMark{start: at + m[2], end: at + m[3], first: l, last: l, kind: markBullet})
		}
		for _, m := range nbEmphasis.FindAllStringSubmatchIndex(s, -1) {
			if s[m[2]:m[3]] == s[m[6]:m[7]] {
				hide(m[2], m[3])
				hide(m[6], m[7])
			}
		}
		for _, m := range nbLink.FindAllStringSubmatchIndex(s, -1) {
			if m[2] > 0 && s[m[2]-1] == '!' { // an image keeps its source: the window fetches nothing
				continue
			}
			hide(m[2], m[3])
			hide(m[4], m[5])
		}
	}
	slices.SortStableFunc(pv.marks, func(a, b nbMark) int { return a.start - b.start })
	return pv
}

// caretLines are the lines a selection of st touches, as first and last pairs; none while the editor has not the
// keyboard, so an unfocused notebook reads fully previewed.
func caretLines(st *editor.State) (out [][2]int) {
	if !st.Focused() {
		return nil
	}
	b := st.Buffer
	for _, s := range st.Selections() {
		out = append(out, [2]int{b.Pos(s.Start()).Line, b.Pos(s.End()).Line})
	}
	return out
}

// shown reports whether mark m shows as typed: a caret is on its lines.
func (m nbMark) shown(carets [][2]int) bool {
	for _, c := range carets {
		if c[0] <= m.last && m.first <= c[1] {
			return true
		}
	}
	return false
}
