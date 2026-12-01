package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type documentPosition struct{ row, offset int }
type documentMatch struct{ first, last documentPosition }
type documentSearchRow struct{ start, end, indent int }

type documentSearchIndex struct {
	text string
	rows []documentSearchRow
}

type documentSearch struct {
	index       *documentSearchIndex
	query       string
	matches     []documentMatch
	selected    int
	savedQuery  string
	savedMatch  int
	savedOffset int
}

func indexSearchText(lines []string) *documentSearchIndex {
	index := &documentSearchIndex{rows: make([]documentSearchRow, len(lines))}
	var text strings.Builder
	for row, line := range lines {
		plain := ansi.Strip(line)
		left := strings.TrimLeftFunc(plain, unicode.IsSpace)
		trimmed := strings.TrimRightFunc(left, unicode.IsSpace)
		start := text.Len()
		text.WriteString(trimmed)
		index.rows[row] = documentSearchRow{start, text.Len(), len(plain) - len(left)}
		if trimmed == "" {
			text.WriteByte('\n')
		} else {
			text.WriteByte(' ')
		}
	}
	index.text = text.String()
	return index
}

func (index documentSearchIndex) position(offset int) documentPosition {
	row := sort.Search(len(index.rows), func(row int) bool { return index.rows[row].end > offset })
	span := index.rows[row]
	return documentPosition{row, span.indent + offset - span.start}
}

func (search *documentSearch) refresh(lines []string) {
	search.matches = nil
	query := strings.TrimSpace(search.query)
	if query == "" {
		return
	}
	pattern, err := regexp.Compile("(?i)" + regexp.QuoteMeta(query))
	if err != nil {
		return
	}
	if search.index == nil {
		search.index = indexSearchText(lines)
	}
	for _, found := range pattern.FindAllStringIndex(search.index.text, -1) {
		first, last := search.index.position(found[0]), search.index.position(found[1]-1)
		last.offset++
		search.matches = append(search.matches, documentMatch{first, last})
	}
}

func (p *preview) setRenderedContent(content string) {
	p.setRenderedContentAt(content, p.viewport.YOffset)
}

func (p *preview) setRenderedContentAt(content string, offset int) {
	oldOffset := p.viewport.YOffset
	search := &p.search
	follow := p.palette == paletteDocumentSearch
	contextRows := 0
	if len(search.matches) != 0 {
		row := search.matches[search.selected].first.row
		if row >= oldOffset && row < oldOffset+p.viewport.Height {
			follow = true
			contextRows = row - oldOffset
		}
	}
	p.rendered = strings.Split(content, "\n")
	p.viewport.SetContent(content)
	p.viewport.SetYOffset(offset)
	p.viewport.ScrollRight(0)
	search.index = nil
	search.refresh(p.rendered)
	search.selected = clampChoice(search.selected, len(search.matches)-1)
	if follow && len(search.matches) != 0 {
		p.revealDocumentMatch(contextRows)
	}
}

func (p *preview) openDocumentSearch() {
	if p.explorer.root != "" && p.path == "" {
		p.status = "No document to search"
		return
	}
	search := &p.search
	search.savedQuery, search.savedMatch, search.savedOffset = search.query, search.selected, p.viewport.YOffset
	search.query, search.matches, search.selected = "", nil, 0
	p.palette = paletteDocumentSearch
}

func (p *preview) handleDocumentSearchKey(key tea.KeyMsg) {
	search := &p.search
	if !key.Paste {
		switch key.Type {
		case tea.KeyEsc, tea.KeyCtrlG:
			search.query = search.savedQuery
			search.refresh(p.rendered)
			search.selected = clampChoice(search.savedMatch, len(search.matches)-1)
			p.viewport.SetYOffset(search.savedOffset)
			p.palette = paletteClosed
			return
		case tea.KeyEnter:
			p.palette = paletteClosed
			p.status = ""
			if len(search.matches) != 0 {
				p.viewport.SetXOffset(p.documentMatchXOffset())
			}
			return
		case tea.KeyUp, tea.KeyCtrlP:
			p.moveDocumentMatch(-1)
			return
		case tea.KeyDown, tea.KeyCtrlN:
			p.moveDocumentMatch(1)
			return
		}
	}
	before := search.query
	switch key.Type {
	case tea.KeyBackspace, tea.KeyCtrlH:
		_, size := utf8.DecodeLastRuneInString(search.query)
		search.query = search.query[:len(search.query)-size]
	case tea.KeyCtrlU:
		search.query = ""
	case tea.KeySpace:
		search.query += " "
	case tea.KeyRunes:
		search.query += strings.Map(func(char rune) rune {
			if unicode.IsPrint(char) {
				return char
			}
			if unicode.IsSpace(char) {
				return ' '
			}
			return -1
		}, string(key.Runes))
	}
	if search.query == before {
		return
	}
	search.refresh(p.rendered)
	search.selected = 0
	if len(search.matches) == 0 {
		p.viewport.SetYOffset(search.savedOffset)
		return
	}
	first := sort.Search(len(search.matches), func(index int) bool {
		return search.matches[index].first.row >= search.savedOffset
	})
	search.selected = first % len(search.matches)
	p.revealDocumentMatch(0)
}

func (p *preview) moveDocumentMatch(step int) {
	search := &p.search
	if count := len(search.matches); count != 0 {
		search.selected = (search.selected + count + step) % count
		p.revealDocumentMatch(0)
	}
}

func (p *preview) revealDocumentMatch(contextRows int) {
	p.viewport.SetYOffset(p.search.matches[p.search.selected].first.row - contextRows)
	if p.palette != paletteDocumentSearch {
		p.viewport.SetXOffset(p.documentMatchXOffset())
	}
}

func (p preview) documentMatchXOffset() int {
	start := p.search.matches[p.search.selected].first
	column := ansi.StringWidth(ansi.Strip(p.rendered[start.row])[:start.offset])
	if column < p.viewport.Width {
		return 0
	}
	return max(0, column-p.viewport.Width/2)
}

func (search documentSearch) summary() string {
	if len(search.matches) == 0 {
		return "No matches"
	}
	return fmt.Sprintf("%d/%d matches", search.selected+1, len(search.matches))
}

func (p preview) documentSearchView() string {
	width := p.viewport.Width
	label, suffix := "Search: ", ""
	if width < 24 {
		label = "/"
	} else if strings.TrimSpace(p.search.query) != "" {
		suffix = " · " + p.search.summary()
	}
	query := p.search.query + "▏"
	queryWidth := max(1, width-ansi.StringWidth(label+suffix))
	if skip := ansi.StringWidth(query) - queryWidth; skip > 0 {
		query = ansi.TruncateLeft(query, skip, "")
	}
	bar := label + query + suffix
	if width >= 70 {
		bar += " · ↑↓ choose · Enter keep · Esc cancel"
	}
	bar = ansi.Truncate(bar, width, "…")
	if !p.showFooter {
		return bar
	}
	return p.withInlineDiagrams(p.documentViewportView() + "\n" + bar)
}

type documentMark struct {
	start, end int
	current    bool
}

func (p preview) documentViewportView() string {
	view := p.viewport
	search := p.search
	if len(search.matches) == 0 {
		return view.View()
	}
	top := view.YOffset
	bottom := min(len(p.rendered), top+view.Height)
	lines := make([]string, 0, bottom-top)
	marks := make([]documentMark, 0)
	first := sort.Search(len(search.matches), func(index int) bool { return search.matches[index].last.row >= top })
	for row := top; row < bottom; row++ {
		span := search.index.rows[row]
		marks = marks[:0]
		for first < len(search.matches) && search.matches[first].last.row < row {
			first++
		}
		for index := first; index < len(search.matches) && search.matches[index].first.row <= row; index++ {
			found := search.matches[index]
			start, end := span.indent, span.indent+span.end-span.start
			if found.first.row == row {
				start = found.first.offset
			}
			if found.last.row == row {
				end = found.last.offset
			}
			marks = append(marks, documentMark{start, end, index == search.selected})
		}
		lines = append(lines, markDocumentLine(p.rendered[row], marks))
	}
	view.SetContent(strings.Join(lines, "\n"))
	view.SetYOffset(0)
	if p.palette == paletteDocumentSearch {
		view.SetXOffset(p.documentMatchXOffset())
	}
	return view.View()
}

const (
	documentMarkOther   = "\x1b[4m"
	documentMarkCurrent = "\x1b[7m"
	documentMarkOff     = "\x1b[24;27m"
)

func markDocumentLine(line string, marks []documentMark) string {
	if len(marks) == 0 {
		return line
	}
	var output strings.Builder
	var styles []string
	style, offset, state := "", 0, ansi.NormalState
	setStyle := func(next string) {
		if next == style {
			return
		}
		if style != "" {
			output.WriteString(documentMarkOff)
			for _, base := range styles {
				output.WriteString(base)
			}
		}
		output.WriteString(next)
		style = next
	}
	for len(line) != 0 {
		part, _, size, nextState := ansi.DecodeSequence(line, state, nil)
		if size == 0 {
			output.WriteString(line)
			break
		}
		state, line = nextState, line[size:]
		if part[0] == '\x1b' || (part[0] >= 0x80 && part[0] < 0xa0) {
			output.WriteString(part)
			if strings.HasPrefix(part, "\x1b[") && strings.HasSuffix(part, "m") {
				if part == "\x1b[m" || part == "\x1b[0m" {
					styles = styles[:0]
				} else {
					styles = append(styles, part)
				}
				output.WriteString(style)
			}
			continue
		}
		for len(marks) != 0 && marks[0].end <= offset {
			marks = marks[1:]
		}
		next := ""
		if len(marks) != 0 && marks[0].start < offset+len(part) {
			next = documentMarkOther
			if marks[0].current {
				next = documentMarkCurrent
			}
		}
		setStyle(next)
		output.WriteString(part)
		offset += len(part)
	}
	setStyle("")
	return output.String()
}
