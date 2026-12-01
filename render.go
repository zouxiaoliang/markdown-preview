package main

import (
	"bytes"
	"strconv"
	"strings"

	glamour "github.com/charmbracelet/glamour/ansi"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
	"github.com/spacedock-dev/mermaidtext"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

func renderMarkdown(source, theme string, width int) (string, []outlineHeading, error) {
	rendered, headings, _, err := renderMarkdownMode(source, theme, width, false)
	return rendered, headings, err
}

func renderMarkdownMode(source, theme string, width int, images bool) (string, []outlineHeading, []mermaidBlock, error) {
	data := []byte(source)
	markdown := goldmark.New(
		goldmark.WithExtensions(extension.GFM, extension.DefinitionList),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	)
	document := markdown.Parser().Parse(text.NewReader(data))
	headings := markdownOutline(document, data)
	data, blocks := prepareRenderBlocks(document, data, images)
	terminal := glamour.NewRenderer(glamour.Options{
		WordWrap:     width,
		ColorProfile: termenv.TrueColor,
		Styles:       outlineStyle(theme),
	})
	nodeRenderer := renderer.NewRenderer(renderer.WithNodeRenderers(util.Prioritized(terminal, 1000)))
	var output bytes.Buffer
	if err := nodeRenderer.Render(&output, data, document); err != nil {
		return "", headings, nil, err
	}
	rendered := blocks.materialize(output.String(), width)
	rendered = indexHeadingRows(rendered, headings)
	return strings.TrimSuffix(rendered, "\n"), headings, blocks.diagrams, nil
}

type renderBlocks struct {
	prefix   string
	slots    []renderSlot
	diagrams []mermaidBlock
	images   bool
}

type renderSlot struct {
	diagram int
	literal []string
}

type mermaidBlock struct {
	source string
	art    mermaidtext.Art
	row    int
	column int
}

func prepareRenderBlocks(document ast.Node, data []byte, images bool) ([]byte, renderBlocks) {
	blocks := renderBlocks{images: images}
	var plaintext *ast.Text
	_ = ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || (node.Kind() != ast.KindFencedCodeBlock && node.Kind() != ast.KindCodeBlock) {
			return ast.WalkContinue, nil
		}
		fence, ok := node.(*ast.FencedCodeBlock)
		mermaid := false
		if ok && fence.Info != nil {
			info := strings.Fields(string(fence.Info.Text(data)))
			mermaid = len(info) > 0 && strings.EqualFold(info[0], "mermaid")
		}
		source := string(node.Lines().Value(data))
		slot := renderSlot{}
		if mermaid {
			var art mermaidtext.Art
			if !images {
				art, ok = renderMermaidText(source, mermaidtext.Options{})
				if !ok {
					return ast.WalkContinue, nil
				}
			}
			slot.diagram = len(blocks.diagrams)
			blocks.diagrams = append(blocks.diagrams, mermaidBlock{source: source, art: art, row: -1})
		} else {
			slot.literal = directoryTreeRows(source)
			if slot.literal == nil {
				return ast.WalkContinue, nil
			}
		}
		if plaintext == nil {
			blocks.prefix = "MDPEEKBLOCKZ"
			for nonce := 0; bytes.Contains(data, []byte(blocks.prefix)); nonce++ {
				blocks.prefix = "MDPEEKBLOCK" + strconv.Itoa(nonce) + "Z"
			}
			start := len(data)
			data = append(data, "plaintext"...)
			plaintext = ast.NewTextSegment(text.NewSegment(start, len(data)))
		}
		rows := text.NewSegments()
		marker := blocks.prefix + strconv.Itoa(len(blocks.slots)) + "X"
		blocks.slots = append(blocks.slots, slot)
		for range 2 {
			start := len(data)
			data = append(data, marker...)
			data = append(data, '\n')
			rows.Append(text.NewSegment(start, len(data)))
		}
		if fence != nil {
			fence.Info = plaintext
		}
		node.SetLines(rows)
		return ast.WalkContinue, nil
	})
	return data, blocks
}

func directoryTreeRows(source string) []string {
	hasBranches, hasRoot := false, false
	for row := range strings.SplitSeq(source, "\n") {
		line := strings.TrimLeft(row, " \t│")
		switch {
		case strings.TrimSpace(line) == "":
		case strings.HasPrefix(line, "├── ") || strings.HasPrefix(line, "└── ") ||
			strings.HasPrefix(line, "├──\t") || strings.HasPrefix(line, "└──\t"):
			hasBranches = true
		case !hasRoot && !hasBranches:
			hasRoot = true
		default:
			return nil
		}
	}
	if !hasBranches {
		return nil
	}
	return strings.Split(strings.TrimSuffix(source, "\n"), "\n")
}

func (blocks renderBlocks) materialize(rendered string, width int) string {
	if len(blocks.slots) == 0 {
		return rendered
	}
	lines := strings.Split(rendered, "\n")
	result := make([]string, 0, len(lines))
	for index := 0; index < len(lines); index++ {
		line := lines[index]
		start := strings.Index(line, blocks.prefix)
		if start < 0 {
			result = append(result, line)
			continue
		}
		numberStart := start + len(blocks.prefix)
		number, suffix, ok := strings.Cut(line[numberStart:], "X")
		slotIndex, err := strconv.Atoi(number)
		if !ok || err != nil || slotIndex < 0 || slotIndex >= len(blocks.slots) {
			result = append(result, line)
			continue
		}
		firstPrefix := line[:start]
		nextPrefix, nextSuffix := firstPrefix, suffix
		marker := line[start : numberStart+len(number)+1]
		for nextIndex := index + 1; nextIndex < len(lines); nextIndex++ {
			if before, after, found := strings.Cut(lines[nextIndex], marker); found {
				nextPrefix, nextSuffix = before, after
				index = nextIndex
				break
			}
			if strings.Trim(ansi.Strip(lines[nextIndex]), " \t│>") != "" {
				break
			}
		}
		slot := blocks.slots[slotIndex]
		rows := slot.literal
		if rows == nil {
			block := &blocks.diagrams[slot.diagram]
			block.row = len(result)
			column := max(ansi.StringWidth(firstPrefix), ansi.StringWidth(nextPrefix))
			if blocks.images {
				block.column = column
				label := "Mermaid " + strconv.Itoa(slot.diagram+1) + " · m preview"
				rows = []string{ansi.Truncate(label, max(1, width-column), "…")}
			} else {
				column = min(column, max(0, width-1))
				firstPrefix = ansi.Truncate(firstPrefix, column, "")
				nextPrefix = ansi.Truncate(nextPrefix, column, "")
				rows = block.rows(max(1, width-column))
			}
		}
		for rowIndex, row := range rows {
			prefix, tail := nextPrefix, nextSuffix
			if rowIndex == 0 {
				prefix, tail = firstPrefix, suffix
			}
			content := prefix + cleanText(row)
			limit := width
			if slot.literal != nil || blocks.images {
				limit = max(width, ansi.StringWidth(content))
			}
			result = append(result, ansi.Truncate(content+tail, limit, ""))
		}
	}
	return strings.Join(result, "\n")
}

func (block mermaidBlock) rows(width int) []string {
	if !block.art.Fallback && mermaidRowsFit(block.art.PlainLines, width) {
		return block.art.PlainLines
	}
	if !block.art.Fallback || block.art.FallbackReason == mermaidtext.FallbackOversize {
		switch strings.ToLower(block.art.DiagramType) {
		case "sequencediagram":
			return compactSequenceRows(block.source, width)
		case "graph", "flowchart":
			if rows := alternateFlowchartRows(block.source, width); len(rows) > 0 {
				return rows
			}
		}
	}
	return wrapSequenceText(strings.TrimRight(block.source, "\r\n"), width)
}

func alternateFlowchartRows(source string, width int) []string {
	statements := mermaidStatements(source)
	if len(statements) == 0 {
		return nil
	}
	header := strings.Fields(statements[0])
	direction := "LR"
	if len(header) > 1 {
		switch strings.ToUpper(header[1]) {
		case "LR":
			direction = "TB"
		case "RL":
			direction = "BT"
		case "BT":
			direction = "RL"
		}
	}
	statements[0] = header[0] + " " + direction
	art, ok := renderMermaidText(strings.Join(statements, "\n"), mermaidtext.Options{MaxWidth: width})
	if ok && !art.Fallback && mermaidRowsFit(art.PlainLines, width) {
		return art.PlainLines
	}
	return nil
}
