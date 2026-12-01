package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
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
	explorer            fileExplorer
	rendered            []string
	search              documentSearch
	mermaidImages       bool
	diagrams            []mermaidBlock
	diagram             diagramPreview
	inline              inlineDiagrams
}

type paletteMode uint8

const (
	paletteClosed paletteMode = iota
	paletteCommand
	paletteTheme
	paletteOutline
	paletteExplorer
	paletteDocumentSearch
	paletteMermaid
)

var themes = []string{"dark", "light", "notty"}

func (p *preview) applyTheme(theme string) {
	p.palette = paletteClosed
	p.theme = theme
	p.status = "Theme: " + theme
	if p.ready {
		p.renderDocument(true)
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
	if key, ok := msg.(tea.KeyMsg); ok && (key.Type == tea.KeyCtrlC ||
		(p.palette == paletteClosed && key.String() == "q")) {
		p.closeExplorerSearch()
		p.inline.stop()
		return p, tea.Quit
	}
	wasDisplaying := len(p.inline.pictures) > 0
	cmd := p.update(msg)
	if !p.mermaidImages {
		return p, cmd
	}
	p.pruneDiagramCache()
	p.refreshInlinePictures()
	next := p.requestDiagram()
	if wasDisplaying && len(p.inline.pictures) == 0 && cmd == nil {
		cmd = tea.ClearScreen
	}
	return p, tea.Batch(cmd, next)
}

func (p *preview) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		width, height := max(1, msg.Width), max(1, msg.Height-1)
		p.showFooter = msg.Height > 1
		if !p.ready {
			p.viewport = viewport.New(width, height)
			p.viewport.SetHorizontalStep(4)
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
		if p.palette == paletteMermaid {
			p.diagram.refresh(p.viewport.Width, p.diagramHeight())
			return tea.ClearScreen
		}
		return nil
	case tea.KeyMsg:
		if p.palette == paletteMermaid {
			return p.handleDiagramKey(msg)
		}
		if p.palette == paletteExplorer {
			return p.handleExplorerKey(msg)
		}
		if p.palette == paletteOutline {
			p.handleOutlineKey(msg)
			return nil
		}
		if p.palette == paletteDocumentSearch {
			p.handleDocumentSearchKey(msg)
			return nil
		}
		if p.palette == paletteCommand || p.palette == paletteTheme {
			return p.handlePaletteKey(msg)
		}
		switch msg.String() {
		case "/":
			p.palette = paletteCommand
			p.command = ""
			p.commandCursor = 0
			p.commandDismissed = false
			p.commandChoice = 0
			return nil
		case "o":
			p.openOutline()
			return nil
		case "s":
			p.openDocumentSearch()
			return nil
		case "m":
			return p.openDiagram()
		case "n", "N":
			step := 1
			if msg.String() == "N" {
				step = -1
			}
			p.moveDocumentMatch(step)
			return nil
		case "e":
			if p.explorer.root != "" {
				p.openExplorer()
				return nil
			}
		case "r":
			p.reload()
			return nil
		case "g", "home":
			if p.ready {
				p.viewport.GotoTop()
			}
			return nil
		case "G", "end":
			if p.ready {
				p.viewport.GotoBottom()
			}
			return nil
		}
	case tea.MouseMsg:
		if p.palette == paletteMermaid {
			p.handleDiagramMouse(msg)
			return nil
		}
		if p.palette == paletteExplorer {
			p.handleExplorerMouse(msg)
			return nil
		}
	case explorerScanMsg:
		p.finishExplorerSearch(msg)
		return nil
	case diagramResult:
		p.finishDiagram(msg)
		return nil
	}
	if !p.ready || p.palette != paletteClosed {
		return nil
	}
	var cmd tea.Cmd
	p.viewport, cmd = p.viewport.Update(msg)
	return cmd
}

func (p *preview) render() {
	p.renderDocument(false)
}

func (p *preview) renderDocument(invalidateImages bool) {
	if p.explorer.root != "" && p.path == "" {
		return
	}
	top, saved := inlineAnchor{}, inlineAnchor{}
	if p.mermaidImages {
		top, saved = p.inlineAnchor(p.viewport.YOffset), p.inlineAnchor(p.search.savedOffset)
		if invalidateImages {
			p.resetInlineDiagrams()
		}
	}
	rendered, headings, diagrams, err := renderMarkdownMode(p.source, p.theme, p.viewport.Width, p.mermaidImages)
	p.headings, p.diagrams = headings, diagrams
	if err == nil {
		if !p.mermaidImages {
			p.setRenderedContent(rendered)
			return
		}
		if len(p.inline.assets) != len(diagrams) {
			p.resetInlineDiagrams()
			p.inline.assets = make([]diagramAsset, len(diagrams))
		}
		p.inline.lines = strings.Split(rendered, "\n")
		p.inline.headings = headings
		for index, diagram := range diagrams {
			p.inline.assets[index].baseRow = diagram.row
		}
		p.layoutInlineDiagrams(top, saved)
		return
	}
	p.resetInlineDiagrams()
	p.status = "Render failed: " + err.Error()
	p.setRenderedContent(p.source)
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
	case paletteExplorer:
		return p.explorerView()
	case paletteDocumentSearch:
		return p.documentSearchView()
	case paletteMermaid:
		return p.diagramView()
	default:
		if !p.showFooter {
			return p.documentViewportView()
		}
		footer = fmt.Sprintf("%3.0f%%  / commands · s search · ↑/↓ scroll", p.viewport.ScrollPercent()*100)
		if p.explorer.root != "" {
			if p.path == "" {
				footer = "No file open · e files · / commands"
			} else {
				name, _ := filepath.Rel(p.explorer.root, p.path)
				footer = fmt.Sprintf("%3.0f%%  %s · e files · s search · / commands", p.viewport.ScrollPercent()*100, explorerText(name))
			}
		}
		if strings.TrimSpace(p.search.query) != "" {
			footer = p.search.summary() + " · n/N next/prev · " + footer
		}
		if p.mermaidImages && len(p.diagrams) != 0 {
			hint := "m preview"
			index := p.nearestDiagram()
			if p.diagramDistance(index) == 0 {
				switch {
				case p.inline.assets[index].err != nil:
					hint = "Mermaid unavailable · m details"
				case p.inline.cancel != nil && p.inline.pending == index:
					hint = "Rendering Mermaid…"
				}
			}
			footer = hint + " · " + footer
		}
		if p.status != "" {
			footer = strings.Join(strings.Fields(cleanText(p.status)), " ") + " · " + footer
		}
	}
	footer = ansi.Truncate(footer, p.viewport.Width, "…")
	if !p.showFooter {
		return footer
	}
	return p.withInlineDiagrams(p.documentViewportView() + "\n" + footer)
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
	images := flags.Bool("mermaid-images", defaultMermaidImages(), "show Mermaid images in iTerm2")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: markdown-preview [options] <file-or-directory>")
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
	model, err := newPreview(flags.Arg(0), *theme)
	if err != nil {
		fmt.Fprintln(os.Stderr, "markdown-preview:", cleanText(err.Error()))
		os.Exit(1)
	}
	model.mermaidImages = *images
	if _, err := tea.NewProgram(model, tea.WithAltScreen(), tea.WithMouseCellMotion()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "markdown-preview:", err)
		os.Exit(1)
	}
}

func newPreview(path, theme string) (preview, error) {
	model := preview{theme: theme}
	info, err := os.Stat(path)
	if err != nil {
		return model, err
	}
	if info.IsDir() {
		model.explorer.root, err = filepath.Abs(path)
		if err != nil {
			return model, err
		}
		model.openExplorer()
		return model, nil
	}
	err = model.openFile(path)
	return model, err
}

func (model *preview) openFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	model.path, model.source = path, cleanText(string(data))
	model.status = ""
	model.search = documentSearch{}
	if model.ready {
		model.viewport.GotoTop()
		model.viewport.SetXOffset(0)
		model.renderDocument(true)
	}
	return nil
}

func (p *preview) reload() {
	if p.explorer.root != "" && p.path == "" {
		p.status = "No file to reload"
		return
	}
	data, err := os.ReadFile(p.path)
	if err != nil {
		p.status = "Reload failed: " + err.Error()
		return
	}
	p.source = cleanText(string(data))
	p.status = "Reloaded"
	if p.ready {
		p.renderDocument(true)
	}
}
