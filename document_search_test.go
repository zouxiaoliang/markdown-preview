package main

import (
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestDocumentSearchNavigationAndCancel(t *testing.T) {
	source := "# Needle\n\nAnother **NEEDLE** here.\n\n" + strings.Repeat("Spacer paragraph.\n\n", 12) + "Final needle."
	model := preview{theme: "notty", source: source}
	send := func(msg tea.Msg) {
		next, _ := model.Update(msg)
		model = next.(preview)
	}
	press := func(key tea.KeyType) { send(tea.KeyMsg{Type: key}) }
	input := func(text string) { send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text)}) }
	send(tea.WindowSizeMsg{Width: 80, Height: 12})
	input("/")
	input("search")
	if !strings.Contains(model.View(), "→ /search") {
		t.Fatal("the command bar should suggest /search")
	}
	press(tea.KeyEnter)
	input("nEeDlE")
	if view := model.View(); model.palette != paletteDocumentSearch || !strings.Contains(view, "1/3 matches") ||
		!strings.Contains(view, documentMarkCurrent+"Needle") || !strings.Contains(view, documentMarkOther+"NEEDLE") {
		t.Fatalf("expected case-insensitive live highlights, got:\n%s", view)
	}
	press(tea.KeyDown)
	if !strings.Contains(model.View(), "2/3 matches") {
		t.Fatal("Down should select the next match while editing")
	}
	press(tea.KeyEnter)
	if model.palette != paletteClosed || !strings.Contains(model.View(), "n/N next/prev") {
		t.Fatal("Enter should keep the search and return to the preview")
	}
	input("n")
	if !strings.Contains(model.View(), "3/3 matches") || !strings.Contains(ansi.Strip(model.View()), "Final needle.") {
		t.Fatal("n should reveal the next occurrence")
	}
	input("n")
	if !strings.Contains(model.View(), "1/3 matches") {
		t.Fatal("n should wrap to the first occurrence")
	}
	input("N")
	if !strings.Contains(model.View(), "3/3 matches") {
		t.Fatal("N should wrap to the last occurrence")
	}
	before := model.View()
	input("s")
	input("Spacer")
	press(tea.KeyUp)
	press(tea.KeyEsc)
	if model.View() != before {
		t.Fatal("Esc should restore the previous query, selection, and scroll position")
	}
	input("s")
	press(tea.KeyEnter)
	if len(model.search.matches) != 0 || strings.Contains(model.View(), documentMarkCurrent) {
		t.Fatal("confirming an empty search should clear highlights")
	}
}

func TestDocumentSearchAcrossANSIAndWrappedRows(t *testing.T) {
	first := "  \x1b[32m部署\x1b[0m \x1b[1mguide\x1b[0m   "
	second := "  [v2] and more"
	search := documentSearch{query: "部署 GUIDE [v2]"}
	search.refresh([]string{first, second, "totally unrelated"})
	if len(search.matches) != 1 || search.matches[0].first != (documentPosition{0, 2}) ||
		search.matches[0].last != (documentPosition{1, 6}) {
		t.Fatalf("wrong literal match positions across wrapped rows: %+v", search.matches)
	}
	marked := markDocumentLine(first, []documentMark{{2, len("  部署 guide"), true}})
	if ansi.Strip(marked) != ansi.Strip(first) || !strings.Contains(marked, documentMarkCurrent+"部署") ||
		!strings.Contains(marked, "\x1b[1m"+documentMarkCurrent+"guide") {
		t.Fatalf("highlight should preserve and survive inline styling: %q", marked)
	}
	search.index = nil
	search.refresh([]string{first, "   ", second})
	if len(search.matches) != 0 {
		t.Fatal("search should not join across a blank line")
	}
}

func TestDocumentSearchUpdatesAfterReflowAndReload(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "document.md")
	source := strings.Repeat("A paragraph with several words that wrap.\n\n", 10) + "The deployment guide.\n"
	writeExplorerTestFile(t, path, source)
	model, err := newPreview(path, "dark")
	if err != nil {
		t.Fatal(err)
	}
	send := func(msg tea.Msg) {
		next, _ := model.Update(msg)
		model = next.(preview)
	}
	input := func(text string) { send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text)}) }
	send(tea.WindowSizeMsg{Width: 80, Height: 8})
	input("s")
	input("deployment guide")
	send(tea.KeyMsg{Type: tea.KeyEnter})
	wide := model.search.matches[0].first.row
	send(tea.WindowSizeMsg{Width: 23, Height: 8})
	if len(model.search.matches) != 1 || model.search.matches[0].first.row <= wide ||
		model.search.matches[0].last.row <= model.search.matches[0].first.row ||
		!strings.Contains(model.View(), documentMarkCurrent) {
		t.Fatalf("reflow should recompute and reveal the selected match:\n%s", model.View())
	}
	writeExplorerTestFile(t, path, "# Something else\n")
	input("r")
	if len(model.search.matches) != 0 || !strings.Contains(model.View(), "No matches") {
		t.Fatal("reload should remove stale results and keep the query")
	}
	second := filepath.Join(root, "another.md")
	writeExplorerTestFile(t, second, "A different document\n")
	if err := model.openFile(second); err != nil {
		t.Fatal(err)
	}
	if model.search.query != "" || strings.Contains(model.View(), "No matches") {
		t.Fatal("switching documents should clear the search")
	}
	input("s")
	send(tea.WindowSizeMsg{Width: 1, Height: 1})
	if view := model.View(); strings.Contains(view, "\n") || ansi.StringWidth(view) > 1 {
		t.Fatalf("search should fit a one-cell terminal, got %q", view)
	}
}
