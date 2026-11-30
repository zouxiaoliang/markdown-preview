package main

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	style "github.com/charmbracelet/glamour/ansi"
	"github.com/charmbracelet/glamour/styles"
	"github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

type outlineHeading struct {
	title string
	level int
	row   int
}

type outlinePicker struct {
	query         string
	matches       []int
	selected      int
	previewScroll int
}

// A zero-width SGR marker survives Glamour's wrapping and margins. It is
// stripped before any content reaches the viewport. Input ESCs are removed
// when reading the file, so a literal marker cannot come from Markdown text.
const headingMarker = "\x1b[0;0;0;0;0;0;0;0m"

func outlineStyle(theme string) style.StyleConfig {
	cfg := *styles.DefaultStyles[theme]
	for _, heading := range []*style.StyleBlock{&cfg.H1, &cfg.H2, &cfg.H3, &cfg.H4, &cfg.H5, &cfg.H6} {
		// Close the SGR span explicitly so no-color styles do not carry it
		// into subsequent rows when Glamour reapplies active styles.
		heading.BlockPrefix = headingMarker + "\x1b[0m" + heading.BlockPrefix
	}
	return cfg
}

func markdownOutline(source string) []outlineHeading {
	data := []byte(source)
	md := goldmark.New(goldmark.WithExtensions(extension.GFM, extension.DefinitionList))
	doc := md.Parser().Parse(text.NewReader(data))
	var headings []outlineHeading
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if h, ok := node.(*ast.Heading); ok && entering {
			title := strings.Join(strings.Fields(string(h.Text(data))), " ")
			if title == "" {
				title = "(untitled)"
			}
			headings = append(headings, outlineHeading{title: title, level: h.Level, row: -1})
		}
		return ast.WalkContinue, nil
	})
	return headings
}

func indexHeadingRows(rendered string, headings []outlineHeading) string {
	lines := strings.Split(rendered, "\n")
	if strings.Count(rendered, headingMarker) == len(headings) {
		index := 0
		for row, line := range lines {
			for range strings.Count(line, headingMarker) {
				headings[index].row = row
				index++
			}
		}
	}
	rendered = strings.ReplaceAll(rendered, headingMarker+"\x1b[0m", "")
	return strings.ReplaceAll(rendered, headingMarker, "")
}

func (p *preview) openOutline() {
	p.outline = outlinePicker{}
	p.filterOutline()
	p.palette = paletteOutline
	// Start on the heading at or immediately before the reading position.
	for i, heading := range p.headings {
		if heading.row >= 0 && heading.row <= p.viewport.YOffset {
			p.outline.selected = i
		}
	}
}

func (p *preview) filterOutline() {
	query := strings.Fields(strings.ToLower(p.outline.query))
	var matches []int
	for i, heading := range p.headings {
		title := strings.ToLower(heading.title)
		matched := true
		for _, word := range query {
			if !strings.Contains(title, word) {
				matched = false
				break
			}
		}
		if matched {
			matches = append(matches, i)
		}
	}
	p.outline.matches, p.outline.selected = matches, 0
	p.outline.previewScroll = 0
}

func (p *preview) handleOutlineKey(key tea.KeyMsg) {
	o := &p.outline
	switch key.String() {
	case "alt+up", "alt+down", "alt+pgup", "alt+pgdown":
		if view, ok := p.outlinePreview(); ok {
			step := 1
			if strings.Contains(key.String(), "pg") {
				step = max(1, view.Height-1)
			}
			if key.String() == "alt+up" || key.String() == "alt+pgup" {
				step = -step
			}
			row := p.headings[o.matches[o.selected]].row
			view.SetYOffset(view.YOffset + step)
			o.previewScroll = max(0, view.YOffset-row)
		}
		return
	}
	step := 0
	switch key.Type {
	case tea.KeyEsc, tea.KeyCtrlG:
		p.palette = paletteClosed
	case tea.KeyEnter:
		if len(o.matches) != 0 {
			heading := p.headings[o.matches[o.selected]]
			if heading.row >= 0 {
				p.viewport.SetYOffset(heading.row)
			} else {
				p.status = "Heading position unavailable"
			}
			p.palette = paletteClosed
		}
	case tea.KeyUp, tea.KeyCtrlP:
		step = -1
	case tea.KeyDown, tea.KeyCtrlN:
		step = 1
	case tea.KeyPgUp:
		step = -p.outlineRows()
	case tea.KeyPgDown:
		step = p.outlineRows()
	case tea.KeyHome:
		step = -len(o.matches)
	case tea.KeyEnd:
		step = len(o.matches)
	case tea.KeyBackspace:
		_, size := utf8.DecodeLastRuneInString(o.query)
		o.query = o.query[:len(o.query)-size]
		p.filterOutline()
	case tea.KeyCtrlU:
		o.query = ""
		p.filterOutline()
	case tea.KeyRunes, tea.KeySpace:
		for _, r := range key.Runes {
			if unicode.IsPrint(r) {
				o.query += string(r)
			}
		}
		if key.Type == tea.KeySpace {
			o.query += " "
		}
		p.filterOutline()
	}
	if step != 0 {
		selected := max(0, min(len(o.matches)-1, o.selected+step))
		if selected != o.selected {
			o.selected, o.previewScroll = selected, 0
		}
	}
}

func (p preview) outlineHeight() int {
	height := p.viewport.Height
	if p.showFooter {
		height++
	}
	// Like gbot's session picker, leave document context above the panel.
	if height >= 8 {
		height -= min(5, height/3)
	}
	return height
}

func (p preview) outlineRows() int {
	height := p.outlineHeight()
	if height < 7 {
		return max(1, height-3)
	}
	return min(6, max(1, (height-3)/2))
}

func (p preview) outlinePreview() (view viewport.Model, ok bool) {
	height := p.outlineHeight()
	o := p.outline
	if len(o.matches) == 0 || height < 6 {
		return view, false
	}
	row := p.headings[o.matches[o.selected]].row
	if row < 0 {
		return view, false
	}
	view = p.viewport
	view.Height = min(8, height-4-min(p.outlineRows(), len(o.matches)))
	if view.Height < 1 {
		return view, false
	}
	view.SetYOffset(row + o.previewScroll)
	return view, true
}

func (p preview) outlineView() string {
	o := p.outline
	height := p.outlineHeight()
	width := p.viewport.Width
	search := "Search headings: " + o.query + "_"
	if height == 1 {
		return ansi.Truncate(search, width, "…")
	}
	lines := []string{"Outline · current document", search}
	if height == 2 {
		return ansi.Truncate(lines[0], width, "…") + "\n" + ansi.Truncate(search, width, "…")
	}
	if len(o.matches) == 0 {
		message := "No matching headings."
		if len(p.headings) == 0 {
			message = "No headings in this document."
		}
		lines = append(lines, message)
	} else {
		visible := p.outlineRows()
		start := max(0, min(o.selected-visible/2, len(o.matches)-visible))
		for i := start; i < min(start+visible, len(o.matches)); i++ {
			h := p.headings[o.matches[i]]
			prefix := "  "
			if i == o.selected {
				prefix = "› "
			}
			lines = append(lines, prefix+strings.Repeat("  ", h.level-1)+strings.Repeat("#", h.level)+" "+h.title)
		}
		if view, ok := p.outlinePreview(); ok {
			lines = append(lines, fmt.Sprintf("Preview · %d/%d matches", o.selected+1, len(o.matches)))
			lines = append(lines, strings.Split(view.View(), "\n")...)
		}
	}
	if height >= 4 {
		lines = append(lines, "↑↓ choose · PgUp/PgDn page · Enter jump · Esc back · Alt+↑↓ scroll preview")
	}
	for i := range lines {
		lines[i] = ansi.Truncate(lines[i], width, "…")
	}
	lines = lines[:min(height, len(lines))]
	// Fill the rest of the terminal with the document, even when filtering
	// leaves the picker shorter than its height budget.
	if contextRows := p.viewport.Height + 1 - len(lines); p.showFooter && contextRows > 0 {
		context := p.viewport
		context.Height = contextRows
		return context.View() + "\n" + strings.Join(lines, "\n")
	}
	return strings.Join(lines, "\n")
}
