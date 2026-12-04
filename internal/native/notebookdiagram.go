package native

import (
	"errors"

	"github.com/egoist/mygo/ui"
	"github.com/firede/limu"
	"github.com/firede/limu/layout"
	"github.com/firede/limu/limumygo"
	"github.com/firede/limu/scene"
	"github.com/firede/limu/style"
)

// Mermaid diagrams in a notebook (docs/native.md "Read and edit"): a ```mermaid block shows as its diagram, laid out by
// limu (a Go port of Pele, the Mermaid renderer of Obsidian) and drawn by MyGo in Slime's tokens. The source stays the
// text, as every block's: only how it looks changes. Nothing is fetched and no link opens.

// nbDiagram is a diagram's source laid out, or why it could not be.
type nbDiagram struct {
	sc  *scene.Scene
	err error
}

// nbDiagramFonts measure a diagram's labels in the fonts it is drawn in, so text fills the room layout gave it.
var nbDiagramFonts = limumygo.NewFonts("", monoStack)

// isDiagram reports whether a fence is a Mermaid diagram.
func isDiagram(f fence) bool { return f.Lang == "mermaid" }

// nbDiagrams lays out the diagrams of fs, keeping the ones of old whose source has not changed: typing elsewhere lays
// nothing out again, and typing in a diagram lays out that one.
func nbDiagrams(old map[string]nbDiagram, fs []fence) map[string]nbDiagram {
	out := map[string]nbDiagram{}
	for _, f := range fs {
		if !isDiagram(f) {
			continue
		}
		if _, ok := out[f.Code]; ok {
			continue
		}
		if d, ok := old[f.Code]; ok {
			out[f.Code] = d
			continue
		}
		out[f.Code] = layDiagram(f.Code)
	}
	return out
}

// layDiagram lays out one source. limu is young and the source is anything typed, so a panic in it is the diagram's
// error, not the window's.
func layDiagram(src string) (d nbDiagram) {
	defer func() {
		if r := recover(); r != nil {
			d = nbDiagram{err: errors.New("slime could not lay out this diagram")}
		}
	}()
	sc, err := limu.Layout(src, &layout.Options{Measurer: nbDiagramFonts, FontSize: float64(uiFontSize), NoLinks: true, NoImages: true})
	return nbDiagram{sc: sc, err: err}
}

// nbDiagramView draws a diagram in a block of the editor, scaled down to the block's width when wider, or the error the
// source has.
func (w *workspace) nbDiagramView(c *ui.Context, e ui.Element, d nbDiagram) {
	if d.err != nil {
		e.Padding(space2, space3).Children(func() {
			text(c, "Diagram not drawn: "+d.err.Error(), inkMuted, captionSize, weightRegular).Font(monoStack)
		})
		return
	}
	scale := 1.0
	if bw := float64(e.Bounds().W); bw > 0 && bw < d.sc.Width { // the width of the last frame: 0 on the first
		scale = bw / d.sc.Width
	}
	look := w.diagramLook()
	e.Children(func() {
		limumygo.View(c, d.sc, &limumygo.Options{Look: look, Fonts: nbDiagramFonts, Scale: scale}).Label("Mermaid diagram")
	})
}

// diagramLook is a diagram's theme in Slime's tokens, read each frame as the theme in use is. ThemeOnly leaves out the
// colours a diagram's text sets (style, classDef), so a notebook cannot bring colours the tokens do not have.
func (w *workspace) diagramLook() style.Look {
	sc := func(c ui.Color) style.Color { return style.Color{R: c.R, G: c.G, B: c.B, A: c.A} }
	th := &style.Theme{Bg: sc(w.ground(surface)), Fg: sc(ink), Muted: sc(inkMuted), Line: sc(inkMuted), Surface: sc(stage),
		SurfaceAlt: sc(hoverGround), Border: sc(lineStrong), Accent: sc(accentInk), Critical: sc(flare),
		Radius: radiusSm, StrokeWidth: 1}
	for i, a := range []int{4, 2, 3, 1, 6, 5, 12, 10} { // the terminal's blue, green, yellow, red, cyan, magenta, then bright
		th.Series[i] = sc(ansi[a])
	}
	return style.Look{Theme: th, ThemeOnly: true}
}
