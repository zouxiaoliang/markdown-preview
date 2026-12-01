package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type slashCommand struct{ name, help string }

var previewCommands = []slashCommand{
	{"theme", "Change the rendering theme"},
	{"outline", "Find and jump to a heading"},
	{"reload", "Reload the current file"},
	{"top", "Jump to the top"},
	{"bottom", "Jump to the bottom"},
	{"search", "Search the current document"},
	{"quit", "Exit the preview"},
}

var directoryCommands = append(slices.Clone(previewCommands), slashCommand{"explorer", "Browse files in the directory"})

func (p preview) commandMatches(draft string) []slashCommand {
	if !strings.ContainsAny(draft, " \t") {
		commands := previewCommands
		if p.explorer.root != "" {
			commands = directoryCommands
		}
		if p.mermaidImages {
			commands = append(slices.Clone(commands), slashCommand{"mermaid", "Preview the nearest Mermaid diagram"})
		}
		return rankCommands(commands, draft)
	}
	fields := strings.Fields(draft)
	query := ""
	if len(fields) > 0 && strings.TrimRightFunc(draft, unicode.IsSpace) == draft {
		query = fields[len(fields)-1]
		fields = fields[:len(fields)-1]
	}
	if len(fields) != 1 || !strings.EqualFold(fields[0], "theme") {
		return nil
	}
	options := make([]slashCommand, 0, len(themes))
	for _, theme := range themes {
		options = append(options, slashCommand{theme, "Choose rendering theme"})
	}
	options = rankCommands(options, query)
	for i := range options {
		options[i].name = "theme " + options[i].name
	}
	return options
}

func rankCommands(commands []slashCommand, query string) []slashCommand {
	tokens := strings.FieldsFunc(strings.ToLower(query), func(r rune) bool { return r == '/' || unicode.IsSpace(r) })
	type match struct {
		command slashCommand
		score   int
	}
	var matched []match
	for _, command := range commands {
		if score, ok := fuzzyScore(tokens, command.name); ok {
			matched = append(matched, match{command, score})
		}
	}
	slices.SortStableFunc(matched, func(a, b match) int { return cmp.Compare(a.score, b.score) })
	var result []slashCommand
	for _, m := range matched {
		result = append(result, m.command)
	}
	return result
}

func fuzzyScore(tokens []string, name string) (int, bool) {
	text := []rune(name)
	score := 0
	for _, token := range tokens {
		value, ok := subsequenceScore(token, name, text)
		if !ok {
			return 0, false
		}
		score += value
	}
	return score, true
}

// gbot/Pi scores ordered subsequences, favoring exact names, word starts and runs.
func subsequenceScore(query, name string, text []rune) (int, bool) {
	score, last, consecutive := 0, -1, 0
	for _, wanted := range query {
		i := last + 1
		for i < len(text) && text[i] != wanted {
			i++
		}
		if i == len(text) {
			return 0, false
		}
		if i == last+1 {
			consecutive++
			score -= consecutive * 50
		} else {
			consecutive = 0
			if last >= 0 {
				score += (i - last - 1) * 20
			}
		}
		if i == 0 || unicode.IsSpace(text[i-1]) || strings.ContainsRune("-_./:", text[i-1]) {
			score -= 100
		}
		score += i
		last = i
	}
	if query == name {
		score -= 1000
	}
	return score, true
}

func (p preview) commandCompletionActive() bool {
	return p.commandCursor == len(p.command) && !p.commandDismissed
}

func (p *preview) handleCommandKey(key tea.KeyMsg) tea.Cmd {
	before, cursor := p.command, p.commandCursor
	if !key.Paste && key.Type == tea.KeyTab && p.commandDismissed {
		p.commandDismissed = false
		return nil
	}
	if !key.Paste && p.commandCompletionActive() {
		candidates := p.commandMatches(p.command)
		n := len(candidates)
		switch key.String() {
		case "esc":
			p.commandDismissed = true
			p.commandChoice = 0
			return nil
		case "up", "ctrl+p", "shift+tab", "down", "ctrl+n":
			if n > 0 {
				step := 1
				if key.String() == "up" || key.String() == "ctrl+p" || key.Type == tea.KeyShiftTab {
					step = -1
				}
				p.commandChoice = (p.commandChoice + n + step) % n
			}
			return nil
		case "tab", "enter":
			if n > 0 {
				p.command = candidates[p.commandChoice].name + " "
				p.commandCursor = len(p.command)
				p.commandChoice = 0
				p.status = ""
			}
			if key.Type == tea.KeyTab {
				return nil
			}
		}
	}
	switch {
	case key.Type == tea.KeyEnter && !key.Paste:
		return p.submitCommand()
	case key.Type == tea.KeyPgUp || key.Type == tea.KeyPgDown:
		var cmd tea.Cmd
		p.viewport, cmd = p.viewport.Update(key)
		return cmd
	case key.Type == tea.KeyLeft || key.Type == tea.KeyCtrlB:
		_, size := utf8.DecodeLastRuneInString(p.command[:cursor])
		p.commandCursor -= size
	case key.Type == tea.KeyRight || key.Type == tea.KeyCtrlF:
		_, size := utf8.DecodeRuneInString(p.command[cursor:])
		p.commandCursor += size
	case key.Type == tea.KeyHome || key.Type == tea.KeyCtrlA:
		p.commandCursor = 0
	case key.Type == tea.KeyEnd || key.Type == tea.KeyCtrlE:
		p.commandCursor = len(p.command)
	case key.Type == tea.KeyBackspace || key.Type == tea.KeyCtrlH:
		_, size := utf8.DecodeLastRuneInString(p.command[:cursor])
		p.command = p.command[:cursor-size] + p.command[cursor:]
		p.commandCursor -= size
	case key.Type == tea.KeyDelete || key.Type == tea.KeyCtrlD:
		_, size := utf8.DecodeRuneInString(p.command[cursor:])
		p.command = p.command[:cursor] + p.command[cursor+size:]
	case key.Type == tea.KeyCtrlU:
		p.command = p.command[cursor:]
		p.commandCursor = 0
	case key.Type == tea.KeyRunes || key.Type == tea.KeySpace:
		input := string(key.Runes)
		if key.Type == tea.KeySpace {
			input = " "
		}
		input = strings.Map(func(r rune) rune {
			if unicode.IsPrint(r) {
				return r
			}
			if unicode.IsSpace(r) {
				return ' '
			}
			return -1
		}, input)
		p.command = p.command[:cursor] + input + p.command[cursor:]
		p.commandCursor += len(input)
	}
	if p.command != before {
		p.commandDismissed = false
	}
	if p.command != before || p.commandCursor != cursor {
		p.commandChoice = 0
	}
	return nil
}

func (p *preview) submitCommand() tea.Cmd {
	fields := strings.Fields(strings.ToLower(p.command))
	p.palette = paletteClosed
	switch {
	case len(fields) == 1 && fields[0] == "theme":
		p.selectedTheme = max(0, slices.Index(themes, p.theme))
		p.palette = paletteTheme
	case len(fields) == 2 && fields[0] == "theme" && slices.Contains(themes, fields[1]):
		p.applyTheme(fields[1])
	case len(fields) == 1 && fields[0] == "outline":
		p.openOutline()
	case len(fields) == 1 && fields[0] == "search":
		p.openDocumentSearch()
	case len(fields) == 1 && fields[0] == "mermaid":
		return p.openDiagram()
	case len(fields) == 1 && fields[0] == "explorer" && p.explorer.root != "":
		p.openExplorer()
	case len(fields) == 1 && fields[0] == "reload":
		p.reload()
	case len(fields) == 1 && fields[0] == "top":
		p.viewport.GotoTop()
	case len(fields) == 1 && fields[0] == "bottom":
		p.viewport.GotoBottom()
	case len(fields) == 1 && fields[0] == "quit":
		return tea.Quit
	default:
		p.status = "Use /theme [dark|light|notty], or press / to see commands"
	}
	return nil
}

func (p preview) commandView() string {
	view := p.viewport
	width := view.Width
	left := ansi.TruncateLeft("/"+p.command[:p.commandCursor], max(0, ansi.StringWidth("/"+p.command[:p.commandCursor])-width+1), "")
	prompt := ansi.Truncate(left+"▏"+p.command[p.commandCursor:], width, "")
	if !p.showFooter {
		return prompt
	}
	rows := []string{prompt}
	if p.commandCompletionActive() && view.Height >= 3 {
		candidates := p.commandMatches(p.command)
		height := min(6, view.Height-2)
		visible := min(len(candidates), max(1, height-1))
		start := clampChoice(p.commandChoice-visible/2, len(candidates)-visible)
		nameWidth := 10
		for _, item := range candidates {
			nameWidth = max(nameWidth, ansi.StringWidth("/"+item.name))
		}
		nameWidth = min(nameWidth, min(30, width/2))
		rows = append(rows, strings.Repeat("─", width))
		for i := start; i < start+visible; i++ {
			prefix := "  "
			if i == p.commandChoice {
				prefix = "→ "
			}
			name := "/" + candidates[i].name
			if width > 40 && width-nameWidth-4 > 10 {
				name = ansi.Truncate(name, nameWidth, "…")
				name += strings.Repeat(" ", nameWidth-ansi.StringWidth(name)+2) + candidates[i].help
			}
			rows = append(rows, ansi.Truncate(prefix+name, width, "…"))
		}
		for len(rows) < height+1 {
			rows = append(rows, "")
		}
		if height > 1 {
			selected := 0
			if len(candidates) != 0 {
				selected = p.commandChoice + 1
			}
			rows = append(rows, ansi.Truncate(fmt.Sprintf("↑↓ select · Tab complete · Enter run · Esc close · %d/%d", selected, len(candidates)), width, "…"))
		}
	}
	view.Height -= len(rows) - 1
	return view.View() + "\n" + strings.Join(rows, "\n")
}

func clampChoice(index, last int) int { return max(0, min(index, last)) }
