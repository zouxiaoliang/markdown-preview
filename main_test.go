package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestPreviewScrollAndResize(t *testing.T) {
	p := preview{theme: "notty", source: "# Preview\n\n" + strings.Repeat("A paragraph with several words.\n\n", 20)}
	update := func(msg tea.Msg) {
		t.Helper()
		m, _ := p.Update(msg)
		p = m.(preview)
	}
	update(tea.WindowSizeMsg{Width: 40, Height: 8})
	if view := ansi.Strip(p.View()); !strings.Contains(view, "  # Preview") || !strings.Contains(view, "A paragraph with several words.") {
		t.Fatalf("heading not rendered: %q", view)
	}
	update(tea.KeyMsg{Type: tea.KeyDown})
	if p.viewport.YOffset != 1 {
		t.Fatalf("down key offset = %d, want 1", p.viewport.YOffset)
	}
	update(tea.KeyMsg{Type: tea.KeyEnd})
	if !p.viewport.AtBottom() {
		t.Fatal("end key did not scroll to the bottom")
	}
	update(tea.KeyMsg{Type: tea.KeyHome})
	if !p.viewport.AtTop() {
		t.Fatal("home key did not scroll to the top")
	}
	before := p.viewport.TotalLineCount()
	update(tea.WindowSizeMsg{Width: 18, Height: 8})
	if p.viewport.TotalLineCount() <= before {
		t.Fatal("narrower width did not reflow content")
	}
	update(tea.WindowSizeMsg{Width: 1, Height: 1})
	if strings.Contains(p.View(), "\n") {
		t.Fatalf("one-row terminal should not display a footer: %q", p.View())
	}
}

func TestEscapeDoesNotQuitPreview(t *testing.T) {
	model := preview{theme: "notty", source: "# Preview"}
	ready, _ := model.Update(tea.WindowSizeMsg{Width: 40, Height: 8})
	next, cmd := ready.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd != nil || next.View() != ready.View() {
		t.Fatal("Escape should leave the preview unchanged without quitting")
	}
}

func TestThemePalette(t *testing.T) {
	p := preview{theme: "notty", source: "# Preview\n\n" + strings.Repeat("Paragraph.\n\n", 20)}
	update := func(msg tea.Msg) tea.Cmd {
		m, cmd := p.Update(msg)
		p = m.(preview)
		return cmd
	}
	press := func(key tea.KeyType) tea.Cmd { return update(tea.KeyMsg{Type: key}) }
	typeText := func(text string) { update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text)}) }
	update(tea.WindowSizeMsg{Width: 80, Height: 8})
	press(tea.KeyDown)
	offset := p.viewport.YOffset
	before := p.viewport.View()
	typeText("/")
	if !strings.Contains(p.View(), "/theme") {
		t.Fatal("slash did not reveal the theme command")
	}
	typeText("thm")
	press(tea.KeyEnter)
	if !strings.Contains(p.View(), "[notty]") {
		t.Fatal("theme picker did not start on the current theme")
	}
	press(tea.KeyDown)
	if p.viewport.YOffset != offset || !strings.Contains(p.View(), "[dark]") {
		t.Fatal("down should select dark without scrolling the document")
	}
	press(tea.KeyEnter)
	if p.theme != "dark" || p.palette != paletteClosed || p.viewport.YOffset != offset || p.viewport.View() == before {
		t.Fatal("applying dark should close the picker and rerender at the same offset")
	}
	typeText("/")
	typeText("theme")
	press(tea.KeySpace)
	typeText("light")
	press(tea.KeyEnter)
	if p.theme != "light" || p.palette != paletteClosed {
		t.Fatal("/theme light did not apply directly")
	}
	typeText("/")
	press(tea.KeyEnter)
	press(tea.KeyUp)
	if cmd := press(tea.KeyEsc); cmd != nil || p.theme != "light" || p.palette != paletteClosed {
		t.Fatal("escape should cancel without changing the theme or quitting")
	}
	typeText("/")
	typeText("theme invalid")
	press(tea.KeyEnter)
	if p.theme != "light" || !strings.Contains(p.View(), "Use /theme") {
		t.Fatal("invalid theme should show usage without changing the theme")
	}
	typeText("/")
	typeText("th")
	press(tea.KeyTab)
	if p.command != "theme " || p.palette != paletteCommand || p.theme != "light" {
		t.Fatal("Tab should only complete the draft")
	}
	press(tea.KeyCtrlP)
	if !strings.Contains(p.View(), "→ /theme notty") || p.viewport.YOffset != offset {
		t.Fatal("Ctrl+P should wrap the selection without scrolling the document")
	}
	press(tea.KeyEnter)
	if p.theme != "notty" || p.palette != paletteClosed {
		t.Fatal("Enter should run the selected argument completion")
	}
}

func TestOutline(t *testing.T) {
	source := "# Root\n\nSetext *heading*\n---\n\n```md\n# Not a heading\n```\n\n### `Nested`\n\n## Last"
	p := preview{theme: "notty", source: source}
	update := func(msg tea.Msg) {
		m, _ := p.Update(msg)
		p = m.(preview)
	}
	press := func(key tea.KeyType) { update(tea.KeyMsg{Type: key}) }
	typeText := func(text string) { update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text)}) }
	update(tea.WindowSizeMsg{Width: 80, Height: 7})
	press(tea.KeyDown)
	before := p.View()
	typeText("/")
	typeText("otln")
	if !strings.Contains(p.View(), "/outline") {
		t.Fatal("outline command was not suggested")
	}
	press(tea.KeyEnter)
	if got := p.View(); p.palette != paletteOutline || !strings.Contains(got, "# Root") || !strings.Contains(got, "  ## Setext heading") || len(p.outline.matches) != 4 {
		t.Fatalf("unexpected outline: %q", got)
	}
	press(tea.KeyPgDown)
	if !strings.Contains(p.View(), "›     ### Nested") {
		t.Fatal("paging should reveal and select the nested heading")
	}
	press(tea.KeyEnd)
	if !strings.Contains(p.View(), "›   ## Last") {
		t.Fatal("outline did not select the last heading")
	}
	press(tea.KeyEsc)
	if p.View() != before {
		t.Fatal("closing the outline changed the document view")
	}
	typeText("o")
	typeText("SETEXT heading")
	if len(p.outline.matches) != 1 || p.headings[p.outline.matches[0]].title != "Setext heading" {
		t.Fatalf("unexpected filtered headings: %v", p.outline.matches)
	}
	press(tea.KeyEnter)
	first, _, _ := strings.Cut(ansi.Strip(p.View()), "\n")
	if p.palette != paletteClosed || !strings.Contains(first, "Setext") {
		t.Fatalf("expected jump to the Setext heading; first row = %q, headings = %+v", first, p.headings)
	}
	p.source = "No headings here."
	p.render()
	typeText("o")
	if !strings.Contains(p.View(), "No headings in this document") {
		t.Fatal("outline did not show an empty state")
	}
}

func TestOutlineJumpAfterReflow(t *testing.T) {
	for _, theme := range themes {
		t.Run(theme, func(t *testing.T) {
			p := preview{theme: theme, source: "# Same\n\n" + strings.Repeat("A paragraph that wraps at narrower widths. ", 8) + "\n\n> ## Same\n\n" + strings.Repeat("Tail.\n\n", 15)}
			update := func(msg tea.Msg) {
				m, _ := p.Update(msg)
				p = m.(preview)
			}
			update(tea.WindowSizeMsg{Width: 80, Height: 12})
			update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
			update(tea.KeyMsg{Type: tea.KeyEnd})
			wide := p.headings[1].row
			update(tea.WindowSizeMsg{Width: 35, Height: 12})
			if p.headings[1].row <= wide || !strings.Contains(ansi.Strip(p.View()), "Preview · 2/2 matches") {
				t.Fatalf("expected recomputed location and preview; headings = %+v", p.headings)
			}
			if view := ansi.Strip(p.View()); !strings.Contains(view, "Outline · current document\nSearch headings:") || strings.Count(view, "\n") != 11 {
				t.Fatalf("expected a compact panel with a separate search row: %q", view)
			}
			offset := p.viewport.YOffset
			update(tea.KeyMsg{Type: tea.KeyDown, Alt: true})
			if p.outline.previewScroll != 1 || p.viewport.YOffset != offset || p.outline.selected != 1 {
				t.Fatal("Alt+Down should scroll only the selected heading preview")
			}
			update(tea.KeyMsg{Type: tea.KeyUp})
			if p.outline.previewScroll != 0 {
				t.Fatal("changing selection should reset preview scrolling")
			}
			update(tea.KeyMsg{Type: tea.KeyDown})
			update(tea.KeyMsg{Type: tea.KeyDown, Alt: true})
			update(tea.KeyMsg{Type: tea.KeyEnter})
			first, _, _ := strings.Cut(ansi.Strip(p.View()), "\n")
			if p.viewport.YOffset != p.headings[1].row || !strings.Contains(first, "Same") || strings.Contains(p.View(), headingMarker) {
				t.Fatalf("expected the second heading at the jump target; first row = %q", first)
			}
		})
	}
}

func TestOutlineKeepsTerminalHeight(t *testing.T) {
	for _, source := range []string{"# Heading\n\nShort document.", "No headings here."} {
		p := preview{theme: "notty", source: source}
		update := func(msg tea.Msg) {
			m, _ := p.Update(msg)
			p = m.(preview)
		}
		checkHeight := func(height int) {
			t.Helper()
			if got := strings.Count(p.View(), "\n") + 1; got != height {
				t.Fatalf("outline frame has %d rows, want %d (query %q, source %q)", got, height, p.outline.query, source)
			}
		}
		update(tea.WindowSizeMsg{Width: 80, Height: 30})
		update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
		checkHeight(30)
		update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("no match")})
		checkHeight(30)
		for _, height := range []int{12, 4, 2, 1, 30} {
			update(tea.WindowSizeMsg{Width: 40, Height: height})
			checkHeight(height)
		}
		update(tea.KeyMsg{Type: tea.KeyEsc})
		checkHeight(30)
	}
}

func TestSlashActions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "document.md")
	source := "# Updated\n\n" + strings.Repeat("Paragraph.\n\n", 30)
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	p := preview{path: path, theme: "notty", source: "# Original"}
	update := func(msg tea.Msg) tea.Cmd {
		m, cmd := p.Update(msg)
		p = m.(preview)
		return cmd
	}
	input := func(s string) { update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}) }
	press := func(key tea.KeyType) tea.Cmd { return update(tea.KeyMsg{Type: key}) }
	run := func(s string) tea.Cmd {
		input("/")
		input(s)
		return press(tea.KeyEnter)
	}
	update(tea.WindowSizeMsg{Width: 80, Height: 12})
	input("/")
	for _, name := range []string{"theme", "outline", "reload", "top", "bottom"} {
		if !strings.Contains(p.View(), "/"+name) {
			t.Errorf("command /%s is missing from the menu", name)
		}
	}
	press(tea.KeyUp)
	if view := p.View(); !strings.Contains(view, "→ /quit") || !strings.Contains(view, "7/7") {
		t.Fatal("the last command should scroll into view when selection wraps")
	}
	input("rld")
	press(tea.KeyTab)
	if p.command != "reload " || p.source != "# Original" {
		t.Fatal("Tab should complete /reload without executing it")
	}
	press(tea.KeyEnter)
	if p.source != source || p.palette != paletteClosed {
		t.Fatal("/reload did not refresh the preview")
	}
	run("bottom")
	if !p.viewport.AtBottom() || p.viewport.AtTop() {
		t.Fatal("/bottom did not scroll to the bottom")
	}
	run("top")
	if !p.viewport.AtTop() {
		t.Fatal("/top did not scroll to the top")
	}
	input("/")
	input("quit")
	if cmd := press(tea.KeyEsc); cmd != nil || p.palette != paletteCommand || p.command != "quit" || p.commandCompletionActive() {
		t.Fatal("Esc should hide suggestions and keep the draft")
	}
	if cmd := press(tea.KeyEsc); cmd != nil || p.palette != paletteClosed {
		t.Fatal("second Esc should close the command editor, not quit")
	}
	if cmd := run("quit"); cmd == nil {
		t.Fatal("/quit did not return an exit command")
	} else if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("/quit did not return a quit message")
	}
}

func TestCommandEditor(t *testing.T) {
	p := preview{theme: "notty", source: "# Preview"}
	update := func(msg tea.Msg) {
		m, _ := p.Update(msg)
		p = m.(preview)
	}
	press := func(key tea.KeyType) { update(tea.KeyMsg{Type: key}) }
	input := func(s string) { update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}) }
	update(tea.WindowSizeMsg{Width: 80, Height: 12})
	input("/")
	height := strings.Count(p.View(), "\n")
	input("invalid")
	if !strings.Contains(p.View(), "0/0") || strings.Count(p.View(), "\n") != height {
		t.Fatal("no matches should retain menu height and show 0/0")
	}
	press(tea.KeyCtrlU)
	input("l")
	if !strings.Contains(p.View(), "→ /reload") {
		t.Fatal("ranked fuzzy search should favor the earlier character match over registration order")
	}
	press(tea.KeyEsc)
	press(tea.KeyTab)
	if !p.commandCompletionActive() || p.command != "l" {
		t.Fatal("Tab should reopen dismissed suggestions without completing")
	}
	press(tea.KeyCtrlU)
	input("théme")
	press(tea.KeyHome)
	press(tea.KeyRight)
	press(tea.KeyRight)
	if p.commandCompletionActive() {
		t.Fatal("suggestions should hide when the cursor leaves the end")
	}
	press(tea.KeyDelete)
	input("e")
	press(tea.KeyEnd)
	if p.command != "theme" || !p.commandCompletionActive() {
		t.Fatal("editing a multibyte character should preserve the draft and restore completion at the end")
	}
	press(tea.KeyEnter)
	if p.palette != paletteTheme {
		t.Fatal("Enter should execute the edited command")
	}
}

func TestPreviewReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "example.md")
	p := preview{path: path, theme: "notty", source: "# Original"}
	m, _ := p.Update(tea.WindowSizeMsg{Width: 80, Height: 10})
	reload := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}}
	if err := os.WriteFile(path, []byte("# Updated\r\n\r\nText\a"), 0600); err != nil {
		t.Fatal(err)
	}
	m, _ = m.Update(reload)
	p = m.(preview)
	if p.source != "# Updated\n\nText" || !strings.Contains(p.View(), "Updated") {
		t.Fatalf("reload did not update the preview: %q", p.View())
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	m, _ = m.Update(reload)
	p = m.(preview)
	if !strings.HasPrefix(p.status, "Reload failed:") || !strings.Contains(p.View(), "Updated") {
		t.Fatalf("failed reload did not preserve content or show an error: %q", p.View())
	}
}
