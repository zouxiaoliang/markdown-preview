package main

import (
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"unicode"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/x/ansi"
)

type preview struct {
	path, theme, source string
	viewport            viewport.Model
	ready, showFooter   bool
	status              string
	palette             paletteMode
	command             string
	commandCursor       int
	commandDismissed    bool
	commandChoice       int
	selectedTheme       int
	outline             outlinePicker
	headings            []outlineHeading
}

type paletteMode uint8

const (
	paletteClosed paletteMode = iota
	paletteCommand
	paletteTheme
	paletteOutline
)

var themes = []string{"dark", "light", "notty"}

func (p *preview) applyTheme(theme string) {
	p.palette = paletteClosed
	p.theme = theme
	p.status = "Theme: " + theme
	if p.ready {
		p.render()
	}
}

func (p *preview) handlePaletteKey(key tea.KeyMsg) tea.Cmd {
	if p.palette == paletteCommand {
		if !key.Paste && (key.Type == tea.KeyCtrlG || (key.Type == tea.KeyEsc && !p.commandCompletionActive())) {
			p.palette = paletteClosed
			return nil
		}
		return p.handleCommandKey(key)
	}
	if key.Type == tea.KeyEsc {
		p.palette = paletteClosed
		return nil
	}
	if p.palette == paletteTheme {
		switch key.Type {
		case tea.KeyUp, tea.KeyLeft:
			p.selectedTheme = (p.selectedTheme + len(themes) - 1) % len(themes)
		case tea.KeyDown, tea.KeyRight, tea.KeyTab:
			p.selectedTheme = (p.selectedTheme + 1) % len(themes)
		case tea.KeyEnter:
			p.applyTheme(themes[p.selectedTheme])
		}
		return nil
	}
	return nil
}

func (p preview) Init() tea.Cmd { return nil }

func (p preview) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		width, height := max(1, msg.Width), max(1, msg.Height-1)
		p.showFooter = msg.Height > 1
		if !p.ready {
			p.viewport = viewport.New(width, height)
			p.ready = true
			p.render()
		} else {
			changed := p.viewport.Width != width
			p.viewport.Width, p.viewport.Height = width, height
			if changed {
				p.render()
			}
			p.viewport.SetYOffset(p.viewport.YOffset)
		}
		return p, nil
	case tea.KeyMsg:
		if msg.Type == tea.KeyCtrlC {
			return p, tea.Quit
		}
		if p.palette == paletteOutline {
			p.handleOutlineKey(msg)
			return p, nil
		}
		if p.palette == paletteCommand || p.palette == paletteTheme {
			cmd := p.handlePaletteKey(msg)
			return p, cmd
		}
		switch msg.String() {
		case "/":
			p.palette = paletteCommand
			p.command = ""
			p.commandCursor = 0
			p.commandDismissed = false
			p.commandChoice = 0
			return p, nil
		case "q", "esc":
			return p, tea.Quit
		case "o":
			p.openOutline()
			return p, nil
		case "r":
			p.reload()
			return p, nil
		case "g", "home":
			if p.ready {
				p.viewport.GotoTop()
			}
			return p, nil
		case "G", "end":
			if p.ready {
				p.viewport.GotoBottom()
			}
			return p, nil
		}
	}
	if !p.ready || p.palette != paletteClosed {
		return p, nil
	}
	var cmd tea.Cmd
	p.viewport, cmd = p.viewport.Update(msg)
	return p, cmd
}

func (p *preview) render() {
	offset := p.viewport.YOffset
	p.headings = markdownOutline(p.source)
	renderer, err := glamour.NewTermRenderer(
		glamour.WithStyles(outlineStyle(p.theme)),
		glamour.WithWordWrap(p.viewport.Width),
	)
	if err == nil {
		var rendered string
		rendered, err = renderer.Render(p.source)
		if err == nil {
			rendered = indexHeadingRows(rendered, p.headings)
			p.viewport.SetContent(strings.TrimSuffix(rendered, "\n"))
			p.viewport.SetYOffset(offset)
			return
		}
	}
	p.status = "Render failed: " + err.Error()
	p.viewport.SetContent(p.source)
	p.viewport.SetYOffset(offset)
}

func (p preview) View() string {
	if !p.ready {
		return "Loading preview…"
	}
	var footer string
	switch p.palette {
	case paletteCommand:
		return p.commandView()
	case paletteTheme:
		footer = fmt.Sprintf("[%s] · ↑/↓ choose · Enter apply · Esc cancel", themes[p.selectedTheme])
	case paletteOutline:
		return p.outlineView()
	default:
		if !p.showFooter {
			return p.viewport.View()
		}
		footer = fmt.Sprintf("%3.0f%%  / commands · ↑/↓ scroll", p.viewport.ScrollPercent()*100)
		if p.status != "" {
			footer = strings.Join(strings.Fields(cleanText(p.status)), " ") + " · " + footer
		}
	}
	footer = ansi.Truncate(footer, p.viewport.Width, "…")
	if !p.showFooter {
		return footer
	}
	return p.viewport.View() + "\n" + footer
}

func cleanText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, strings.ReplaceAll(s, "\r\n", "\n"))
}

func main() {
	flags := flag.NewFlagSet("markdown-preview", flag.ExitOnError)
	theme := flags.String("theme", "dark", "rendering theme: dark, light, or notty (no color)")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: markdown-preview [options] <file.md>")
		flags.PrintDefaults()
	}
	flags.Parse(os.Args[1:])
	if flags.NArg() != 1 {
		flags.Usage()
		os.Exit(2)
	}
	if !slices.Contains(themes, *theme) {
		fmt.Fprintln(os.Stderr, "markdown-preview: theme must be dark, light, or notty")
		os.Exit(2)
	}
	path := flags.Arg(0)
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "markdown-preview:", cleanText(err.Error()))
		os.Exit(1)
	}
	model := preview{path: path, theme: *theme, source: cleanText(string(data))}
	if _, err := tea.NewProgram(model, tea.WithAltScreen(), tea.WithMouseCellMotion()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "markdown-preview:", err)
		os.Exit(1)
	}
}

func (p *preview) reload() {
	data, err := os.ReadFile(p.path)
	if err != nil {
		p.status = "Reload failed: " + err.Error()
		return
	}
	p.source = cleanText(string(data))
	p.status = "Reloaded"
	if p.ready {
		p.render()
	}
}
