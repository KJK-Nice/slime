package native

import (
	"strings"
	"testing"
)

// A Mermaid block reads as its diagram under its bar, and as its source with the caret in it; a broken one says why. The
// text is never changed by showing it.
func TestAMermaidBlockShowsItsDiagram(t *testing.T) {
	md := "Plan\n\n```mermaid\nflowchart LR\n  A[Drain] --> B[Deploy]\n```\n\n```mermaid\nflowchart LR\n  A -->\n```\n"
	r := nbRig(t, md)
	np := r.openNB(t, "nb1")
	r.frames(3)
	if _, ok := r.tt.Find("Mermaid diagram"); !ok {
		t.Fatalf("no diagram: %q", r.tt.Texts())
	}
	if !strings.Contains(strings.Join(r.tt.Texts(), "\n"), "Diagram not drawn: ") {
		t.Fatalf("the broken diagram says nothing: %q", r.tt.Texts())
	}
	at := strings.Index(md, "A[Drain]")
	if !hiddenAt(np, at) {
		t.Fatal("the source shows with no caret in it")
	}
	r.nbFocus(t)
	np.nb.ed.Select(at, at)
	r.frames(2)
	if hiddenAt(np, at) {
		t.Fatal("the source is hidden with the caret in it")
	}
	if np.nb.md != md {
		t.Fatalf("md changed: %q", np.nb.md)
	}
}
