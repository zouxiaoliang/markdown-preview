package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestExplorerMouseWheelBrowsesTreeAndSearch(t *testing.T) {
	root := t.TempDir()
	for index := range 12 {
		writeExplorerTestFile(t, filepath.Join(root, fmt.Sprintf("note-%02d.md", index)), "# Note\n")
	}
	model, err := newPreview(root, "notty")
	if err != nil {
		t.Fatal(err)
	}
	send := func(msg tea.Msg) tea.Cmd {
		next, cmd := model.Update(msg)
		model = next.(preview)
		return cmd
	}
	wheel := func(button tea.MouseButton) { send(tea.MouseMsg{Button: button}) }
	send(tea.WindowSizeMsg{Width: 80, Height: 10})
	initial := model.View()
	wheel(tea.MouseButtonWheelUp)
	if model.View() != initial {
		t.Fatal("scrolling above the first row should do nothing")
	}
	wheel(tea.MouseButtonWheelDown)
	if model.explorer.selected == 0 || !strings.Contains(model.View(), "note-04.md") ||
		model.path != "" || model.palette != paletteExplorer || !model.viewport.AtTop() {
		t.Fatal("wheel down should reveal more tree rows without opening a file or scrolling the document")
	}
	tree := model.View()
	send(tea.MouseMsg{Button: tea.MouseButtonWheelUp, Action: tea.MouseActionRelease})
	if model.View() != tree {
		t.Fatal("a release should not cause another scroll")
	}
	scan := send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	send(scan())
	wheel(tea.MouseButtonWheelDown)
	if model.explorer.search.selected == 0 || !strings.Contains(model.View(), "note-04.md") || model.path != "" {
		t.Fatal("wheel down should move through search results without opening one")
	}
	wheel(tea.MouseButtonWheelUp)
	if model.explorer.search.selected != 0 {
		t.Fatal("wheel up should browse back towards the first result")
	}
	send(tea.KeyMsg{Type: tea.KeyEsc})
	if model.View() != tree {
		t.Fatal("scrolling search results must not change the tree selection")
	}
	for range 12 {
		wheel(tea.MouseButtonWheelDown)
	}
	if model.explorer.selected != len(model.explorer.entries)-1 {
		t.Fatal("scrolling the tree should stop at the last entry")
	}
}

func writeExplorerTestFile(t *testing.T, path, source string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestNewPreviewFileKeepsDirectMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.txt")
	writeExplorerTestFile(t, path, "# Original\r\n")
	model, err := newPreview(path, "notty")
	if err != nil {
		t.Fatal(err)
	}
	if model.path != path || model.source != "# Original\n" || model.palette != paletteClosed {
		t.Fatalf("expected direct file preview, got path %q, source %q, palette %v", model.path, model.source, model.palette)
	}
	if len(model.commandMatches("explorer")) != 0 {
		t.Fatal("single-file mode should not offer the directory command")
	}
	if _, err := newPreview(path+".missing", "notty"); !os.IsNotExist(err) {
		t.Fatalf("missing input error = %v, want not exist", err)
	}
}

func TestDirectoryPreviewNavigateAndReopen(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "docs", "nested", "第一.md")
	second := filepath.Join(root, "second.md")
	writeExplorerTestFile(t, first, "# First\n\n"+strings.Repeat("First paragraph.\n\n", 20))
	writeExplorerTestFile(t, second, "# Second\n\n"+strings.Repeat("Second paragraph.\n\n", 20))
	model, err := newPreview(root, "notty")
	if err != nil {
		t.Fatal(err)
	}
	send := func(msg tea.Msg) {
		next, _ := model.Update(msg)
		model = next.(preview)
	}
	press := func(key tea.KeyType) { send(tea.KeyMsg{Type: key}) }
	input := func(text string) { send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text)}) }
	selected := func() string {
		return model.explorer.entries[model.explorer.selected].path
	}
	send(tea.WindowSizeMsg{Width: 80, Height: 20})
	if view := model.View(); model.palette != paletteExplorer || model.path != "" || !strings.Contains(view, "╭─ Files") ||
		!strings.Contains(view, "› ▸ docs") || !strings.Contains(view, "second.md") || strings.Contains(view, "nested") {
		t.Fatalf("expected a startup modal with collapsed directories, got:\n%s", view)
	}
	press(tea.KeySpace)
	if selected() != filepath.Dir(filepath.Dir(first)) || !strings.Contains(model.View(), "nested") {
		t.Fatal("Space should expand a directory without moving the selection")
	}
	press(tea.KeySpace)
	if strings.Contains(model.View(), "nested") {
		t.Fatal("Space should collapse an expanded directory")
	}
	press(tea.KeyEnter)
	press(tea.KeyRight)
	if selected() != filepath.Dir(first) || strings.Contains(model.View(), "第一.md") {
		t.Fatal("Right should enter the expanded directory without expanding its children")
	}
	input("l")
	input("j")
	if selected() != first {
		t.Fatal("l and j should expand the nested directory and select its file")
	}
	press(tea.KeyLeft)
	press(tea.KeyLeft)
	if selected() != filepath.Dir(first) || strings.Contains(model.View(), "第一.md") {
		t.Fatal("Left should move to the parent and then collapse it")
	}
	press(tea.KeyEnter)
	press(tea.KeyDown)
	press(tea.KeySpace)
	if selected() != first || model.palette != paletteExplorer || model.path != "" {
		t.Fatal("Space should not open a file")
	}
	press(tea.KeyEnter)
	if model.path != first || model.palette != paletteClosed || len(model.headings) != 1 ||
		!strings.Contains(ansi.Strip(model.View()), "# First") {
		t.Fatalf("selected file was not rendered with its headings, got:\n%s", model.View())
	}
	press(tea.KeyDown)
	before := model.View()
	writeExplorerTestFile(t, filepath.Join(root, "added.md"), "# Added\n")
	input("/")
	input("explorer")
	if !strings.Contains(model.View(), "→ /explorer") {
		t.Fatal("/explorer should be suggested in directory mode")
	}
	press(tea.KeyEnter)
	if model.palette != paletteExplorer || selected() != first || !strings.Contains(model.View(), "added.md") ||
		!strings.Contains(model.View(), "* 第一.md") {
		t.Fatal("/explorer should refresh and reveal the current file")
	}
	press(tea.KeyEsc)
	if model.View() != before {
		t.Fatal("closing the explorer should preserve the preview and reading position")
	}
	input("e")
	press(tea.KeyEnter)
	if model.View() != before {
		t.Fatal("reselecting the active file should preserve the reading position")
	}
	input("e")
	press(tea.KeyEnd)
	press(tea.KeyEnter)
	if model.path != second || !model.viewport.AtTop() || model.headings[0].title != "Second" ||
		!strings.Contains(model.View(), "second.md") {
		t.Fatalf("expected a new document from the top, got:\n%s", model.View())
	}
	writeExplorerTestFile(t, second, "# Updated\n")
	input("r")
	if model.source != "# Updated\n" || model.headings[0].title != "Updated" {
		t.Fatal("reload should read the newly selected file")
	}
}

func TestDirectoryPreviewOpenFailurePreservesDocument(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "first.md")
	second := filepath.Join(root, "second.md")
	writeExplorerTestFile(t, first, "# First\n")
	writeExplorerTestFile(t, second, "# Second\n")
	model, err := newPreview(root, "notty")
	if err != nil {
		t.Fatal(err)
	}
	send := func(msg tea.Msg) {
		next, _ := model.Update(msg)
		model = next.(preview)
	}
	send(tea.WindowSizeMsg{Width: 80, Height: 12})
	send(tea.KeyMsg{Type: tea.KeyEnter})
	send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("e")})
	send(tea.KeyMsg{Type: tea.KeyDown})
	if err := os.Remove(second); err != nil {
		t.Fatal(err)
	}
	send(tea.KeyMsg{Type: tea.KeyEnter})
	if model.palette != paletteExplorer || model.path != first || model.source != "# First\n" ||
		!strings.Contains(model.View(), "Cannot open file") {
		t.Fatal("a failed selection should report the error and preserve the current document")
	}
	send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	if strings.Contains(model.View(), "second.md") || strings.Contains(model.View(), "Cannot open file") {
		t.Fatal("refresh should remove stale tree entries and errors")
	}
}

func TestDirectoryPreviewFitsTerminal(t *testing.T) {
	root := t.TempDir()
	model, err := newPreview(root, "notty")
	if err != nil {
		t.Fatal(err)
	}
	fit := func(width, height int) {
		t.Helper()
		next, _ := model.Update(tea.WindowSizeMsg{Width: width, Height: height})
		model = next.(preview)
		lines := strings.Split(model.View(), "\n")
		if len(lines) != height {
			t.Fatalf("got %d display rows, want %d for %dx%d", len(lines), height, width, height)
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > width {
				t.Fatalf("display line wider than %d columns: %q", width, line)
			}
		}
	}
	fit(80, 20)
	if !strings.Contains(model.View(), "No Markdown files or directories") {
		t.Fatalf("expected empty state, got:\n%s", model.View())
	}
	writeExplorerTestFile(t, filepath.Join(root, "很长的文件名"+strings.Repeat("預覽", 10)+".md"), "# First\n")
	model.openExplorer()
	for _, size := range [][2]int{{120, 30}, {30, 8}, {29, 10}, {12, 4}, {3, 2}, {1, 1}} {
		fit(size[0], size[1])
	}
}

func TestExplorerFiltersFileTypes(t *testing.T) {
	root := t.TempDir()
	writeExplorerTestFile(t, filepath.Join(root, "README.MD"), "# Readme\n")
	writeExplorerTestFile(t, filepath.Join(root, "guide.Markdown"), "# Guide\n")
	writeExplorerTestFile(t, filepath.Join(root, "notes.txt"), "Notes\n")
	writeExplorerTestFile(t, filepath.Join(root, "image.png"), "Image\n")
	writeExplorerTestFile(t, filepath.Join(root, "nested", "manual.mkd"), "# Manual\n")
	writeExplorerTestFile(t, filepath.Join(root, "nested", "diagram.svg"), "Diagram\n")
	model, err := newPreview(root, "notty")
	if err != nil {
		t.Fatal(err)
	}
	next, cmd := model.Update(tea.WindowSizeMsg{Width: 80, Height: 14})
	model = next.(preview)
	if cmd != nil || model.explorer.search != nil {
		t.Fatal("startup should not start a recursive search")
	}
	if entries := model.explorer.entries; len(entries) != 3 || !entries[0].directory {
		t.Fatalf("expected a directory and two Markdown files, got %+v", entries)
	}
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeySpace})
	model = next.(preview)
	if view := model.View(); !strings.Contains(view, "manual.mkd") ||
		!strings.Contains(view, "README.MD") || !strings.Contains(view, "guide.Markdown") ||
		strings.Contains(view, "notes.txt") || strings.Contains(view, "image.png") || strings.Contains(view, "diagram.svg") {
		t.Fatalf("unexpected file filter result:\n%s", view)
	}
}

func TestExplorerSearchAcrossCollapsedDirectories(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "docs", "nested", "InstallGuide.MD")
	second := filepath.Join(root, "install-guides", "overview.md")
	writeExplorerTestFile(t, first, "# Installation\n")
	writeExplorerTestFile(t, second, "# Overview\n")
	writeExplorerTestFile(t, filepath.Join(root, "InstallGuide.txt"), "Hidden")
	writeExplorerTestFile(t, filepath.Join(root, "welcome.md"), "# Welcome\n")
	model, err := newPreview(root, "notty")
	if err != nil {
		t.Fatal(err)
	}
	send := func(msg tea.Msg) tea.Cmd {
		next, cmd := model.Update(msg)
		model = next.(preview)
		return cmd
	}
	press := func(key tea.KeyType) { send(tea.KeyMsg{Type: key}) }
	input := func(text string) tea.Cmd { return send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text)}) }
	send(tea.WindowSizeMsg{Width: 80, Height: 16})
	press(tea.KeyDown)
	tree := model.View()
	scan := input("/")
	if scan == nil || !strings.Contains(model.View(), "Scanning Markdown files") {
		t.Fatal("search should start scanning when opened")
	}
	input("INSTG")
	send(scan())
	if view := model.View(); !strings.Contains(view, "› docs/nested/InstallGuide.MD") ||
		!strings.Contains(view, "install-guides/overview.md") || strings.Contains(view, "InstallGuide.txt") {
		t.Fatalf("expected filename match ranked before the path match, got:\n%s", view)
	}
	input("不存在")
	if !strings.Contains(model.View(), "No matching Markdown files") {
		t.Fatal("no matches should show an empty search result")
	}
	press(tea.KeyEsc)
	if model.View() != tree || model.explorer.search != nil {
		t.Fatal("Esc should restore the exact tree, including selection and expansion state")
	}
	scan = input("/")
	send(scan())
	input("NEST/IN")
	if view := model.View(); !strings.Contains(view, "› docs/nested/InstallGuide.MD") || strings.Contains(view, "overview.md") {
		t.Fatalf("expected a case-insensitive relative path match, got:\n%s", view)
	}
	press(tea.KeyEnter)
	if model.palette != paletteClosed || model.explorer.search != nil || model.path != first ||
		!strings.Contains(model.View(), "# Installation") {
		t.Fatalf("expected Enter to preview the selected result, got:\n%s", model.View())
	}
}

func TestExplorerSearchCancellationAndStaleResult(t *testing.T) {
	root := t.TempDir()
	writeExplorerTestFile(t, filepath.Join(root, "guide.md"), "# Guide\n")
	model, err := newPreview(root, "notty")
	if err != nil {
		t.Fatal(err)
	}
	send := func(msg tea.Msg) tea.Cmd {
		next, cmd := model.Update(msg)
		model = next.(preview)
		return cmd
	}
	send(tea.WindowSizeMsg{Width: 80, Height: 16})
	searchKey := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}}
	oldScan := send(searchKey)
	send(tea.KeyMsg{Type: tea.KeyEsc})
	newScan := send(searchKey)
	send(oldScan())
	if !model.explorer.search.scanning || !strings.Contains(model.View(), "Scanning Markdown files") {
		t.Fatal("an earlier scan should not overwrite a new search")
	}
	send(newScan())
	if !strings.Contains(model.View(), "guide.md") {
		t.Fatal("the active search should accept its own results")
	}
	send(tea.WindowSizeMsg{Width: 1, Height: 1})
	if view := model.View(); strings.Contains(view, "\n") || ansi.StringWidth(view) > 1 {
		t.Fatalf("search should fit a one-cell terminal, got %q", view)
	}
}
