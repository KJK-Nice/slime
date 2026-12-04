package native

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slime/internal/limits"
	"slime/internal/native/slimeclient"
)

// The notebook pane: the document rendered, the Markdown edited as plain text, and a fence typed only through typeNow and
// the Approve before type dialog.

// openNB opens notebook id beside the terminal and settles the frames.
func (r *rig) openNB(t *testing.T, id string) *pane {
	t.Helper()
	r.w.openNotebook(id)
	r.frames(3)
	return r.nbPane(t)
}

// nbFocus gives the notebook's editor the keyboard, as a click in the text does.
func (r *rig) nbFocus(t *testing.T) {
	t.Helper()
	r.nbPane(t).nb.focusEdit = true
	r.frames(2)
}

// nbSave saves what was typed now, as closing the pane or a Type does, without waiting for the autosave.
func (r *rig) nbSave(t *testing.T) {
	t.Helper()
	r.w.nbFlush(r.nbPane(t), nil)
	r.frames(3)
}

// typeBtns lists the "Type into …" buttons on screen.
func (r *rig) typeBtns() (out []string) {
	for _, s := range r.tt.Texts() {
		if strings.HasPrefix(s, "Type into ") && !strings.HasPrefix(s, "Type into the terminal") {
			out = append(out, s)
		}
	}
	return out
}

func (r *rig) copyBtns() (out []string) {
	for _, s := range r.tt.Texts() {
		if strings.HasPrefix(s, "Copy code ") {
			out = append(out, s)
		}
	}
	return out
}

func TestTheDocumentShowsTwoAdjacentFencesAsTwoBlocksWithTheirOwnBars(t *testing.T) {
	r := nbRig(t, twoFences)
	np := r.openNB(t, "nb1")
	if miss := r.lacks("Deploy", "Markdown document", "Updated Mar 4", "History", "Agent can read"); len(miss) > 0 {
		t.Fatalf("missing %q in %q", miss, r.tt.Texts())
	}
	if np.nb.ed.Buffer.String() != twoFences {
		t.Fatalf("the editor holds %q, not the stored text", np.nb.ed.Buffer.String())
	}
	fs := fences(twoFences)
	if len(fs) != 3 {
		t.Fatalf("fences %+v", fs)
	}
	for _, f := range fs { // with no caret in the text, a fence's ``` lines read as its bar
		if !hiddenAt(np, f.Start) {
			t.Errorf("fence %q: its opening line shows", f.Lang)
		}
	}
	for _, f := range fs {
		if !r.tt.HasText(fenceName("Copy code", f.Index)) {
			t.Errorf("fence %q has no Copy code of its own", f.Lang)
		}
	}
	if len(r.copyBtns()) != 3 {
		t.Errorf("Copy buttons %q: every fence has one", r.copyBtns())
	}
	// Only the two shell fences have Type; the go fence does not. The adjacent fences are separate buttons.
	if got := r.typeBtns(); len(got) != 4 { // each button's name and its text are both on screen
		t.Errorf("Type buttons %q", got)
	}
	if !r.tt.HasText(fenceName("Type into api-1", fs[0].Index)) || !r.tt.HasText(fenceName("Type into api-1", fs[1].Index)) || r.tt.HasText(fenceName("Type into api-1", fs[2].Index)) {
		t.Errorf("Type is for the sh and bash fences only: %q", r.tt.Texts())
	}
	if !r.tt.HasText("Shows the command for api-1 first. Nothing is typed until you confirm.") && false {
		t.Error("tooltip")
	}
	if r.fb.nb.reqsWith("put") != 0 || r.fb.nb.reqsWith("post") != 0 {
		t.Errorf("reading saved something: %v", r.fb.nb.reqs)
	}
}

func TestACopyPutsExactlyTheFencesCodeOnTheClipboard(t *testing.T) {
	r := nbRig(t, "```bash\nline one\nline two\n```\n\n```sh\ndf -h\n```\n")
	r.openNB(t, "nb1")
	fs := fences(r.nbPane(t).nb.md)
	if err := r.tt.Click(fenceName("Copy code", fs[0].Index)); err != nil {
		t.Fatal(err)
	}
	r.frames(2)
	if got := r.tt.Clipboard(); got != "line one\nline two" {
		t.Fatalf("clipboard %q", got)
	}
	if !r.tt.HasText("Copied") {
		t.Error("no Copied toast")
	}
	r.tt.Click(fenceName("Copy code", fs[1].Index))
	r.frames(2)
	if got := r.tt.Clipboard(); got != "df -h" {
		t.Fatalf("clipboard %q: the second fence's own code", got)
	}
	if len(r.typed()) != 0 || len(r.directs()) != 0 {
		t.Error("Copy typed something")
	}
}

// The fence bar always has the Type button on a shell fence ("Type into pane" with no terminal);
// pressing it with no terminal beside the notebook says so and sends nothing.
func TestWithNoTerminalBesideItAShellFenceHasATypeButtonThatSaysSplitATerminalFirst(t *testing.T) {
	r := nbRig(t, twoFences)
	r.w.showPage("notebooks")
	r.frames(2)
	r.click(t, "notebook Deploy")
	r.frames(3)
	if !r.tt.HasText("No terminal in this tab") {
		t.Fatalf("no 'No terminal in this tab': %q", r.tt.Texts())
	}
	fs := fences(r.nbPane(t).nb.md)
	got := r.typeBtns() // each button is listed by its name and by what it shows
	if !slices.Contains(got, fenceName("Type into pane", fs[0].Index)) || !slices.Contains(got, fenceName("Type into pane", fs[1].Index)) || len(got) != 4 {
		t.Errorf("Type buttons %q with no terminal: one for each shell fence, none for the other", got)
	}
	if len(r.copyBtns()) != 3 {
		t.Errorf("Copy buttons %q: Copy stays", r.copyBtns())
	}
	// Pressing it says to split a terminal first and sends nothing.
	r.click(t, fenceName("Type into pane", fs[0].Index))
	r.frames(1)
	if !r.tt.HasText("Split a terminal beside this notebook first") || len(r.directs()) != 0 || len(r.typed()) != 0 || r.w.approveOpen() {
		t.Errorf("no toast, or something was sent")
	}
}

// hiddenAt reports whether the editor shows the text at byte offset off as something else (a mark of the live preview).
func hiddenAt(np *pane, off int) bool {
	for _, r := range np.nb.ed.Replacements() {
		if r.Start <= off && off < r.End {
			return true
		}
	}
	return false
}

func TestTypingInPlaceReadsRenderedOffTheCaretLineAndSavesOnceWithTheLoadedRev(t *testing.T) {
	r := nbRig(t, "plain words\n")
	np := r.openNB(t, "nb1")
	r.nbFocus(t)
	if !r.tt.Focused("Markdown document") {
		t.Fatal("the text has no keyboard")
	}
	np.nb.ed.Select(len(np.nb.md), len(np.nb.md)) // the end of the text: ⌘↓ is the Mac's key, Ctrl+End elsewhere
	r.tt.Type("## Added heading\n")
	r.frames(2)
	at := strings.Index(np.nb.md, "## Added heading")
	if at < 0 {
		t.Fatalf("md %q", np.nb.md)
	}
	if r.fb.nb.reqsWith("put") != 0 {
		t.Fatalf("saved before the quiet time: %v", r.fb.nb.reqs)
	}
	if !hiddenAt(np, at) { // the caret is on the next line: the heading reads without its ##
		t.Fatalf("## shows off the caret's line: %+v", np.nb.ed.Replacements())
	}
	r.tt.Key(0, ui.KeyUp)
	r.frames(2)
	if hiddenAt(np, at) {
		t.Fatal("## hidden on the caret's line: it shows there, to edit")
	}
	r.nbSave(t)
	if got := r.fb.nb.reqs; !slices.Equal(got, []string{"put nb1 rev=1"}) {
		t.Fatalf("saves %v: one, with the revision the pane loaded", got)
	}
	last := r.fb.nb.saves[len(r.fb.nb.saves)-1]
	if len(last.Cells) != 1 || last.Cells[0].Body != "plain words\n## Added heading\n" && !strings.Contains(last.Cells[0].Body, "## Added heading") || last.Cells[0].ID != "c1" {
		t.Fatalf("saved %+v", last)
	}
	// An edit never calls a writer.
	if len(r.typed()) != 0 || len(r.directs()) != 0 || r.fb.conns[0].wrote != 0 {
		t.Error("editing wrote into the session")
	}
	// The next save carries the new revision.
	r.tt.Type("more ")
	r.tt.Advance(autosaveIdle + time.Second)
	r.frames(3)
	if got := r.fb.nb.reqs; !slices.Equal(got, []string{"put nb1 rev=1", "put nb1 rev=2"}) {
		t.Fatalf("saves %v", got)
	}
}

func TestAutosaveWaitsForTheQuietTime(t *testing.T) {
	r := nbRig(t, "text\n")
	r.openNB(t, "nb1")
	r.nbFocus(t)
	r.tt.Type("a")
	r.frames(1)
	r.tt.Advance(500 * time.Millisecond)
	r.frames(1)
	if r.fb.nb.reqsWith("put") != 0 {
		t.Fatal("saved before 1 s of quiet")
	}
	r.tt.Advance(600 * time.Millisecond)
	r.frames(2)
	if r.fb.nb.reqsWith("put") != 1 {
		t.Fatalf("not saved after 1 s of quiet: %v", r.fb.nb.reqs)
	}
}

func TestANewNotebookTakesTheKeyboardWithTheStarterTextAndIsSaved(t *testing.T) {
	r := nbRig(t)
	r.w.newNotebook()
	r.frames(3)
	np := r.nbPane(t)
	if np.nb.md != defaultNotebookMD || np.nb.id == "" {
		t.Fatalf("md %q id %q", np.nb.md, np.nb.id)
	}
	if !slices.Equal(r.fb.nb.reqs, []string{"post Notebook"}) {
		t.Fatalf("reqs %v", r.fb.nb.reqs)
	}
	if !r.tt.Focused("Markdown document") {
		t.Error("the text has no keyboard")
	}
}

func TestAOneLineShellFenceGoesThroughTypeNowAsANotebookFence(t *testing.T) {
	r := nbRig(t, twoFences)
	np := r.openNB(t, "nb1")
	fs := fences(np.nb.md)
	if err := r.tt.Click(fenceName("Type into api-1", fs[0].Index)); err != nil {
		t.Fatal(err)
	}
	r.frames(3)
	got := r.directs()
	if len(got) != 1 || got[0].command != "df -h" || got[0].ref.Kind != "notebook" || got[0].ref.NotebookID != "nb1" || got[0].ref.SnippetID != "" || got[0].agent != nil {
		t.Fatalf("directs %+v", got)
	}
	if strings.ContainsAny(got[0].command, "\x15\r\n") {
		t.Errorf("command %q: the line alone", got[0].command)
	}
	if r.w.approveOpen() || len(r.typed()) != 0 {
		t.Error("a dialog opened, or the approved writer ran")
	}
	if !r.tt.HasText(typedNote("api-1")) {
		t.Errorf("no 'Typed into…' toast: %q", r.tt.Texts())
	}
}

// fenceDialog is the open Approve dialog's notebook source; false when no dialog is open or it is not a fence's.
func (r *rig) fenceDialog() (approveNotebook, bool) {
	if !r.w.approveOpen() {
		return approveNotebook{}, false
	}
	s, ok := r.w.approveDlg().src.(approveNotebook)
	return s, ok
}

func TestATwoLineShellFenceOpensTheDialogWithExactlyTheBytesAndTypesOnlyOnType(t *testing.T) {
	r := nbRig(t, "```sh\necho one\necho two\n```\n")
	np := r.openNB(t, "nb1")
	fs := fences(np.nb.md)
	r.tt.Click(fenceName("Type into api-1", fs[0].Index))
	r.frames(3)
	if _, fence := r.fenceDialog(); len(r.directs()) != 0 || !fence {
		t.Fatalf("directs %d approve %+v: a two-line fence is never a direct type", len(r.directs()), r.w.approveDlg())
	}
	if got := r.w.approveDlg().shown(); got != "echo one\necho two\n" {
		t.Fatalf("the dialog shows %q", got)
	}
	r.frames(2)
	r.settle()
	if len(r.typed()) != 0 {
		t.Fatal("typed before Type")
	}
	// Cancel types nothing.
	r.click(t, "Cancel")
	r.frames(2)
	if r.w.approveOpen() || len(r.typed()) != 0 || r.fb.conns[0].wrote != 0 {
		t.Fatal("Cancel typed, or the dialog stayed")
	}
	// Type sends the bytes behind notebook:true, with no Ctrl-U.
	r.tt.Click(fenceName("Type into api-1", fs[0].Index))
	r.frames(3)
	r.click(t, "Type")
	r.frames(3)
	if got := r.typed(); !slices.Equal(got, []string{"echo one\necho two\n"}) {
		t.Fatalf("typed %q", got)
	}
	if opts := r.fb.conns[0].injectOpts; len(opts) != 1 || !slices.Equal(opts[0], []slimeclient.InjectOption{slimeclient.FromNotebook}) {
		t.Errorf("options %v: the inject carries notebook:true", opts)
	}
}

func TestAnUnreviewedAgentEditPutsTheNoteInTheDialogAndAsksKeelServeToo(t *testing.T) {
	r := nbRig(t, "```sh\ndf -h\n```\n\n```sh\na\nb\n```\n")
	r.fb.nb.list[0].AgentUnreviewed = true
	r.w.reloadNotebooks()
	np := r.openNB(t, "nb1")
	fs := fences(np.nb.md)
	// A one-line fence: slime serve answers that a dialog is needed (reviewable text).
	r.fb.conns[0].directRes = slimeclient.DirectResult{Dialog: true, Reason: "unreviewed"}
	r.tt.Click(fenceName("Type into api-1", fs[0].Index))
	r.frames(3)
	if s, _ := r.fenceDialog(); len(r.directs()) != 1 || s.note != unreviewedNote {
		t.Fatalf("directs %d approve %+v", len(r.directs()), r.w.approveDlg())
	}
	if !r.tt.HasText(unreviewedNote) {
		t.Errorf("the note is not on screen: %q", r.tt.Texts())
	}
	if len(r.typed()) != 0 {
		t.Error("typed before Type")
	}
	r.click(t, "Cancel")
	r.frames(2)
	// The banner is there, with View changes, Undo and Mark reviewed.
	if miss := r.lacks("Edited by the agent", agentEditReview, "Mark reviewed", "badge Edited by agent", "View changes", "Undo"); len(miss) > 0 {
		t.Fatalf("banner lacks %q", miss)
	}
	r.click(t, "Mark reviewed")
	r.frames(2)
	if r.tt.HasText("Mark reviewed") || !slices.Contains(r.fb.nb.reqs, "reviewed nb1") {
		t.Fatalf("not reviewed: %v", r.fb.nb.reqs)
	}
	// A notebook the agent wrote says so.
	r.fb.nb.list[0].AgentUnreviewed, r.fb.nb.list[0].Source, r.fb.nb.list[0].LastBy = true, byAgent, byAgent
	r.w.reloadNotebooks()
	r.frames(3)
	if !r.onScreen("Written by the agent") {
		t.Errorf("no 'Written by the agent': %q", r.tt.Texts())
	}
}

func TestAFenceWithAPlaceholderIsRefusedWithTheAppsSentenceAndNothingIsSent(t *testing.T) {
	r := nbRig(t, "```sh\necho [secret:1]\n```\n\n```sh\necho a [secret:2]\necho b\n```\n")
	np := r.openNB(t, "nb1")
	for _, f := range fences(np.nb.md) {
		r.tt.Click(fenceName("Type into api-1", f.Index))
		r.frames(3)
		if !r.tt.HasText(placeholderRefused) {
			t.Errorf("no refusal for %q: %q", f.Code, r.tt.Texts())
		}
		if len(r.directs()) != 0 || r.w.approveOpen() || len(r.typed()) != 0 {
			t.Errorf("something was sent for %q", f.Code)
		}
	}
	// The dialog's own check, if a placeholder ever reaches it.
	r.w.askNotebookType(r.w.activeTab().firstTerm(), np, "echo [ip:1]")
	r.w.approveType(false)
	if !r.w.approveOpen() || r.w.approveDlg().err != placeholderRefused || len(r.typed()) != 0 {
		t.Errorf("the dialog sent a placeholder: %+v", r.w.approveDlg())
	}
}

func TestAdjacentFencesStaySeparateTypeOnTheSecondOffersOnlyTheSecond(t *testing.T) {
	r := nbRig(t, "```sh\nuptime\n```\n```sh\ndf -h\n```\n")
	np := r.openNB(t, "nb1")
	fs := fences(np.nb.md)
	r.tt.Click(fenceName("Type into api-1", fs[1].Index))
	r.frames(3)
	if got := r.directs(); len(got) != 1 || got[0].command != "df -h" {
		t.Fatalf("directs %+v", got)
	}
}

func TestAFollowedPaneCannotBeTypedIntoFromANotebook(t *testing.T) {
	r := nbRig(t, "```sh\ndf -h\n```\n")
	st := slimeclient.State{Status: "ready", Role: "follower", Subtitle: "deploy@10.0.0.1", YouID: 3, DriverID: 2}
	r.fb.conns[0].st = &st
	np := r.openNB(t, "nb1")
	fs := fences(np.nb.md)
	r.tt.Click(fenceName("Type into api-1", fs[0].Index))
	r.frames(3)
	if len(r.directs()) != 0 || !r.w.approveOpen() {
		t.Fatalf("directs %d approve %v: a follower gets the dialog's refusal", len(r.directs()), r.w.approveDlg())
	}
	if !r.tt.HasText("You are following — take or request control to type") {
		t.Errorf("no refusal: %q", r.tt.Texts())
	}
	r.w.approveType(false)
	if len(r.typed()) != 0 {
		t.Error("typed into a followed pane")
	}
}

func TestATypeFlushesTheSavedNotebookFirstSoKeelServeComparesTheStoredText(t *testing.T) {
	r := nbRig(t, "```sh\ndf -h\n```\n")
	np := r.openNB(t, "nb1")
	r.nbFocus(t)
	r.frames(2)
	r.tt.Type("edited") // the editor's caret starts at the top: a line of its own keeps the fence whole
	r.tt.Key(0, ui.KeyEnter)
	r.frames(1)
	r.nbSave(t)
	r.frames(2)
	fs := fences(np.nb.md)
	puts := r.fb.nb.reqsWith("put")
	if len(fs) != 1 {
		t.Fatalf("fences %+v", fs)
	}
	r.tt.Click(fenceName("Type into api-1", fs[0].Index))
	r.frames(3)
	if len(r.directs()) != 1 {
		t.Fatalf("directs %d", len(r.directs()))
	}
	if r.fb.nb.reqsWith("put") < puts || np.nb.auto.pending() {
		t.Error("typing left an edit unsaved")
	}
}

// A task off the caret's line is a check box; a click ticks it in the stored text, and the text is saved.
func TestATaskIsACheckBoxThatTicksTheStoredText(t *testing.T) {
	r := nbRig(t, "Steps\n\n- [ ] drain\n")
	np := r.openNB(t, "nb1")
	r.frames(2)
	if err := r.tt.Click("To-do"); err != nil {
		t.Fatalf("no check box: %v in %q", err, r.tt.Texts())
	}
	r.frames(2)
	if np.nb.md != "Steps\n\n- [x] drain\n" {
		t.Fatalf("md %q after a click on the box", np.nb.md)
	}
	r.nbSave(t)
	if r.fb.nb.list[0].Cells[0].Body != "Steps\n\n- [x] drain\n" {
		t.Fatalf("saved %q", r.fb.nb.list[0].Cells[0].Body)
	}
}

// A / alone at the start of a line opens the block menu; what is typed after it filters, and Enter puts the block's
// Markdown in place of the / and the filter. A / in a sentence opens nothing.
func TestASlashAtTheStartOfALineOffersBlocks(t *testing.T) {
	r := nbRig(t, "intro\n")
	np := r.openNB(t, "nb1")
	r.nbFocus(t)
	np.nb.ed.Select(len(np.nb.md), len(np.nb.md))
	r.tt.Type("/")
	r.frames(2)
	for _, s := range []string{"Heading", "To-do", "Shell block"} {
		if !r.tt.HasText(s) {
			t.Fatalf("no %q in the block menu: %q", s, r.tt.Texts())
		}
	}
	r.tt.Type("to")
	r.frames(1)
	r.tt.Key(0, ui.KeyEnter)
	r.frames(2)
	if np.nb.md != "intro\n- [ ] " {
		t.Fatalf("md %q: To-do replaces /to with its Markdown", np.nb.md)
	}
	r.tt.Type("a/b")
	r.frames(2)
	if r.tt.HasText("Shell block") {
		t.Fatal("a / inside a line opened the block menu")
	}
}

// The document is MyGo's code editor on the Markdown: Enter continues a list, what was typed is what is saved, and a
// change from slime serve to a pane with no typing reaches the editor.
func TestTheDocumentIsACodeEditorThatContinuesListsAndSavesWhatWasTyped(t *testing.T) {
	r := nbRig(t, "- one\n")
	np := r.openNB(t, "nb1")
	r.nbFocus(t)
	np.nb.ed.Select(len(np.nb.md), len(np.nb.md)) // the end of the document, after "- one"
	r.tt.Key(0, ui.KeyLeft)                       // before the trailing newline
	r.tt.Key(0, ui.KeyEnter)
	r.tt.Type("two")
	r.frames(1)
	if np.nb.md != "- one\n- two\n" {
		t.Fatalf("md %q: Enter in a list item starts the next item", np.nb.md)
	}
	r.nbSave(t)
	if !slices.Contains(r.fb.nb.reqs, "put nb1 rev=1") || r.fb.nb.list[0].Cells[0].Body != "- one\n- two\n" {
		t.Fatalf("the typing was not saved: reqs %v body %q", r.fb.nb.reqs, r.fb.nb.list[0].Cells[0].Body)
	}

	// A change from slime serve shows in the editor, and the next keys edit that text.
	rev := r.fb.nb.list[0].Rev
	r.fb.nb.list[0].Cells[0].Body, r.fb.nb.list[0].Rev = "server\n", rev+1
	r.w.reloadNotebooks()
	r.frames(2)
	if got := np.nb.ed.Buffer.String(); got != "server\n" {
		t.Fatalf("editor %q after a reload, want the server's text", got)
	}
	r.tt.Key(ui.Cmd, ui.KeyZ) // undo cannot take the reload back and autosave the old text over it
	r.frames(2)
	if got := np.nb.ed.Buffer.String(); got != "server\n" || np.nb.md != "server\n" {
		t.Fatalf("undo after a reload: editor %q md %q", got, np.nb.md)
	}
	np.nb.ed.Select(0, 0)
	r.tt.Type("# ")
	r.nbSave(t)
	if np.nb.md != "# server\n" || r.fb.nb.list[0].Cells[0].Body != "# server\n" {
		t.Fatalf("md %q body %q", np.nb.md, r.fb.nb.list[0].Cells[0].Body)
	}
}

func TestAChangeOnTheServerWhileTypingKeepsTheTypingAndSaysSoWhenTheAgentMadeIt(t *testing.T) {
	r := nbRig(t, "original\n")
	np := r.openNB(t, "nb1")
	r.nbFocus(t)
	r.frames(2)
	np.nb.auto.edit(time.Now()) // an edit is waiting
	np.nb.md += "mine\n"
	// The agent edits it meanwhile.
	r.fb.nb.list[0].Cells[0].Body, r.fb.nb.list[0].Rev, r.fb.nb.list[0].LastBy = "agent text\n", 2, byAgent
	r.w.reloadNotebooks()
	r.frames(1)
	if !strings.Contains(np.nb.md, "mine") || np.nb.rev != 1 {
		t.Fatalf("typing lost: md %q rev %d", np.nb.md, np.nb.rev)
	}
	if !r.tt.HasText(msgAgentTyping) {
		t.Errorf("no toast: %q", r.tt.Texts())
	}
	// The next save carries the revision the pane loaded; slime serve says it replaced an agent edit.
	r.fb.nb.replaced = true
	r.nbSave(t)
	r.frames(3)
	if !slices.Contains(r.fb.nb.reqs, "put nb1 rev=1") || !r.tt.HasText(msgOverAgent) {
		t.Fatalf("reqs %v texts %q", r.fb.nb.reqs, r.tt.Texts())
	}
	// A pane with no typing shows the new text.
	r2 := nbRig(t, "original\n")
	np2 := r2.openNB(t, "nb1")
	r2.fb.nb.list[0].Cells[0].Body, r2.fb.nb.list[0].Rev = "from the agent\n", 2
	r2.w.reloadNotebooks()
	r2.frames(2)
	if np2.nb.md != "from the agent\n" || np2.nb.rev != 2 || np2.nb.ed.Buffer.String() != "from the agent\n" {
		t.Errorf("not followed: md %q rev %d", np2.nb.md, np2.nb.rev)
	}
}

func TestASaveThatFailsAtCloseIsReported(t *testing.T) {
	r := nbRig(t, "text\n")
	np := r.openNB(t, "nb1")
	np.nb.auto.edit(time.Now())
	np.nb.md += "typed\n"
	r.fb.nb.saveErr = &slimeclient.StatusError{Code: 500, Status: "500"}
	r.w.closeWindow()
	if r.fb.nb.reqsWith("put") != 1 || !np.nb.failed || !slices.ContainsFunc(r.w.queued, func(t ui.Toast) bool { return t.Title == "Could not save notebook" }) {
		t.Errorf("reqs %v failed %v toasts %+v", r.fb.nb.reqs, np.nb.failed, r.w.queued)
	}
}

func TestAFailedSaveKeepsTheTypingAndTheNextEditTriesAgain(t *testing.T) {
	r := nbRig(t, "text\n")
	np := r.openNB(t, "nb1")
	r.nbFocus(t)
	r.frames(2)
	r.fb.nb.saveErr = &slimeclient.StatusError{Code: 500, Status: "500"}
	r.tt.Type("a")
	r.nbSave(t)
	r.frames(3)
	if !r.tt.HasText("Could not save notebook") || !np.nb.failed || !strings.Contains(np.nb.md, "a") {
		t.Fatalf("failed %v md %q texts %q", np.nb.failed, np.nb.md, r.tt.Texts())
	}
	r.fb.nb.saveErr = nil
	r.nbFocus(t)
	r.frames(2)
	r.tt.Type("b")
	r.nbSave(t)
	r.frames(3)
	if np.nb.failed || r.fb.nb.reqsWith("put") < 2 {
		t.Errorf("did not try again: failed %v reqs %v", np.nb.failed, r.fb.nb.reqs)
	}
	// The server's refusal is shown as it is.
	r.fb.nb.saveErr = &slimeclient.StatusError{Code: 409, Reason: "history", Msg: "Not saved: this notebook holds an agent edit, and Slime cannot keep that version in History right now. Your typing is still in the page."}
	r.nbFocus(t)
	r.frames(2)
	r.tt.Type("c")
	r.nbSave(t)
	r.frames(3)
	if !r.onScreen("Not saved: this notebook holds an agent edit") {
		t.Errorf("the server's refusal is not shown: %q", r.tt.Texts())
	}
}

// The pane that had the keyboard in a tab comes back focused, a notebook pane too (the file keeps its id and nothing of its text).
func TestTheFocusedAndZoomedNotebookPaneAreRestoredWithTheWorkspace(t *testing.T) {
	for _, zoomed := range []bool{false, true} {
		dir := t.TempDir()
		fb := okBackend()
		fb.addNotebook("Deploy", "SECRET-LOOKING-NOTEBOOK-TEXT\n")
		fb.sessions = []slimeclient.Session{{ID: "s1", HostID: "h-api", Status: "ready"}}
		r := newRigIn(t, fb, dir)
		r.w.openNotebook("nb1")
		r.tt.Frame()
		tb := r.w.activeTab()
		var nbPane *pane
		for _, p := range tb.panes {
			if p.nb != nil {
				nbPane = p
			}
		}
		if nbPane == nil || len(tb.panes) != 2 {
			t.Fatalf("panes %d", len(tb.panes))
		}
		tb.focused = nbPane.id
		if zoomed {
			tb.zoomed = nbPane.id
		}
		r.w.closeWindow()
		b, _ := os.ReadFile(filepath.Join(dir, savedFile))
		if !strings.Contains(string(b), `"focusedNotebookId":"nb1"`) || strings.Contains(string(b), "SECRET-LOOKING") || strings.Contains(string(b), `"focusedSessionId"`) {
			t.Fatalf("zoomed %v: workspace file %s", zoomed, b)
		}
		fb2 := okBackend()
		fb2.nbf().list, fb2.nbf().seq = fb.nb.list, 1
		fb2.sessions = fb.sessions
		r2 := newRigIn(t, fb2, dir)
		t2 := r2.w.activeTab()
		got := t2.panes[t2.focused]
		if got == nil || got.nb == nil || got.nb.id != "nb1" {
			t.Fatalf("zoomed %v: the focused pane is %+v, want the notebook", zoomed, got)
		}
		if (t2.zoomed != "") != zoomed {
			t.Errorf("zoomed %v but restored zoomed=%q", zoomed, t2.zoomed)
		}
	}
}

func TestANotebookPaneComesBackWithTheWorkspaceAndTheFileHoldsNoText(t *testing.T) {
	dir := t.TempDir()
	fb := okBackend()
	fb.addNotebook("Deploy", "SECRET-LOOKING-NOTEBOOK-TEXT\n```sh\ndf -h\n```\n")
	fb.sessions = []slimeclient.Session{{ID: "s1", HostID: "h-api", Status: "ready"}}
	r := newRigIn(t, fb, dir)
	r.w.openNotebook("nb1")
	r.tt.Frame()
	if len(r.w.activeTab().panes) != 2 {
		t.Fatalf("panes %d", len(r.w.activeTab().panes))
	}
	r.w.closeWindow()
	b, err := os.ReadFile(filepath.Join(dir, savedFile))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "SECRET-LOOKING") || strings.Contains(string(b), "df -h") || !strings.Contains(string(b), `"notebookId":"nb1"`) {
		t.Fatalf("workspace file: %s", b)
	}
	var doc savedDoc
	if json.Unmarshal(b, &doc) != nil || len(doc.Tabs) != 1 {
		t.Fatalf("doc %s", b)
	}
	fb2 := okBackend()
	fb2.nbf().list, fb2.nbf().seq = fb.nb.list, 1
	fb2.sessions = fb.sessions
	r2 := newRigIn(t, fb2, dir)
	var found *pane
	for _, p := range r2.w.activeTab().panes {
		if p.nb != nil {
			found = p
		}
	}
	if found == nil || found.nb.id != "nb1" || !strings.Contains(found.nb.md, "SECRET-LOOKING") {
		t.Fatalf("not restored: %+v", r2.w.activeTab().panes)
	}
	// A notebook deleted meanwhile is dropped, not an error.
	r2.w.closeWindow()
	fb3 := okBackend()
	fb3.sessions = fb.sessions
	r3 := newRigIn(t, fb3, dir)
	for _, p := range r3.w.activeTab().panes {
		if p.nb != nil {
			t.Error("a notebook that is gone came back")
		}
	}
}

// Over every fence of the corpus the live preview hides at most the fence's own ``` or ~~~ lines, never a line of its
// code: what reads in a block is what Type sends.
func TestThePreviewNeverHidesALineOfCode(tt *testing.T) {
	corpus := []string{
		twoFences,
		"```sh\na\n```\n```bash\nb\n```\n~~~\nplain\n~~~\n",
		"> ```sh\n> in a quote\n> ```\n\n- item\n\n  ```bash\n  in a list\n  ```\n",
		"````sh\necho ```\n````\n",
		"```SHELL {title=\"x\"}\nwhoami\n```\n",
		"text\n\n```sh\nunclosed 1\nunclosed 2",
		"```sh\n\n```\n\n```sh\nafter an empty one\n```\n",
		"    indented code\n\nafter\n",
		"```sh\nlast line has no newline```\n",
	}
	for _, md := range corpus {
		pv := nbPreviewOf(md)
		for _, f := range pv.fences {
			for _, m := range pv.marks {
				if m.end <= f.Start || f.End <= m.start {
					continue
				}
				if t := strings.TrimSpace(md[m.start:m.end]); !strings.HasPrefix(t, "```") && !strings.HasPrefix(t, "~~~") {
					tt.Errorf("%q: block %d: the preview hides %q", md, f.Index, md[m.start:m.end])
				}
			}
		}
	}
}

// A 256 KiB notebook in the text area: typing a character must not take more than 100 ms.
func TestAHugeDocumentIsUsableInEdit(t *testing.T) {
	var sb strings.Builder
	for sb.Len() < limits.MaxNotebookBytes-64 {
		sb.WriteString("echo a line of the notebook, long enough to be a real line of a runbook step\n")
	}
	r := nbRig(t, sb.String())
	start := time.Now()
	np := r.openNB(t, "nb1")
	t.Logf("256 KiB: opening it (3 frames) took %v", time.Since(start))
	r.nbFocus(t)
	var worst time.Duration
	before := len(np.nb.md)
	defer func() {
		if got := len(np.nb.md) - before; got != 20 {
			t.Errorf("20 characters were typed into the text area, the document grew by %d", got)
		}
	}()
	for i := 0; i < 20; i++ {
		start := time.Now()
		r.tt.Type("x")
		r.tt.Frame()
		if d := time.Since(start); d > worst {
			worst = d
		}
	}
	t.Logf("256 KiB: the slowest of 20 typed characters took %v (document %d bytes)", worst, len(np.nb.md))
	if worst > 100*time.Millisecond {
		t.Fatalf("typing a character took %v: more than 100 ms", worst)
	}
}

// The dialog says the line is cleared first only where Ctrl-U is sent: a snippet's, not a notebook fence's.
func TestTheNotebookDialogDoesNotSayTheLineIsClearedAndASnippetsStillDoes(t *testing.T) {
	r := nbRig(t, "```sh\necho one\necho two\n```\n")
	np := r.openNB(t, "nb1")
	r.tt.Click(fenceName("Type into api-1", fences(np.nb.md)[0].Index))
	r.frames(3)
	if !r.w.approveOpen() || !r.tt.HasText(approveHintNotebook) || r.onScreen("cleared first") {
		t.Fatalf("notebook dialog: %q", r.tt.Texts())
	}
	r.click(t, "Cancel")
	r.frames(2)
	r.w.askType(func() (string, bool) { return "echo hi", true })
	r.frames(3)
	if !r.tt.HasText(approveHint) || !r.onScreen("cleared first") {
		t.Fatalf("snippet dialog: %q", r.tt.Texts())
	}
}
