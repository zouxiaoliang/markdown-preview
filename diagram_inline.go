package main

import (
	"context"
	"errors"
	"image"
	"math"
	"os/exec"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"golang.org/x/image/draw"
)

type inlineDiagrams struct {
	lines    []string
	headings []outlineHeading
	assets   []diagramAsset
	pictures []inlinePicture
	request  uint64
	pending  int
	cancel   context.CancelFunc
}

type diagramAsset struct {
	image      image.Image
	err        error
	size       image.Point
	baseRow    int
	cols, rows int
}

type diagramResult struct {
	request uint64
	index   int
	image   image.Image
	err     error
}

type inlineCrop struct {
	index, column, row, cols, rows, skip, total int
}

type inlinePicture struct {
	inlineCrop
	osc string
}

func (state *inlineDiagrams) stop() {
	if state.cancel != nil {
		state.cancel()
		state.cancel = nil
	}
}

func (p *preview) resetInlineDiagrams() {
	p.inline.stop()
	p.inline = inlineDiagrams{request: p.inline.request}
}

func (p preview) showingInlineDiagrams() bool {
	return p.ready && p.showFooter && (p.palette == paletteClosed ||
		p.palette == paletteDocumentSearch || p.palette == paletteTheme)
}

func (p preview) diagramDistance(index int) int {
	top := p.viewport.YOffset
	row := p.diagrams[index].row
	return max(top-row-p.inline.assets[index].rows, row-(top+p.viewport.Height-1), 0)
}

func (p *preview) requestDiagram() tea.Cmd {
	state := &p.inline
	index := -1
	switch {
	case p.palette == paletteMermaid:
		index = p.diagram.index
	case p.showingInlineDiagrams():
		for candidate, block := range p.diagrams {
			asset := state.assets[candidate]
			if block.row >= 0 && asset.image == nil && asset.err == nil && p.diagramDistance(candidate) == 0 {
				index = candidate
				break
			}
		}
	}
	if index < 0 || state.assets[index].image != nil || state.assets[index].err != nil {
		return nil
	}
	if state.cancel != nil {
		if p.palette != paletteMermaid || index == state.pending {
			return nil
		}
		state.stop()
	}
	renderer, err := exec.LookPath("mmdc")
	state.request++
	request := state.request
	state.pending = index
	ctx, cancel := context.WithCancel(context.Background())
	state.cancel = cancel
	source, theme := p.diagrams[index].source, p.theme
	return func() tea.Msg {
		if err != nil {
			return diagramResult{request: request, index: index, err: errors.New("mmdc not found; install @mermaid-js/mermaid-cli")}
		}
		img, err := renderMermaidImage(ctx, renderer, source, theme)
		return diagramResult{request: request, index: index, image: img, err: err}
	}
}

func (p *preview) finishDiagram(msg diagramResult) {
	state := &p.inline
	if state.cancel == nil || state.request != msg.request || state.pending != msg.index {
		return
	}
	state.stop()
	asset := &state.assets[msg.index]
	asset.image, asset.err = msg.image, msg.err
	newSize := image.Point{}
	if msg.image != nil {
		newSize = msg.image.Bounds().Size()
	}
	if asset.size != newSize {
		top, saved := p.inlineAnchor(p.viewport.YOffset), p.inlineAnchor(p.search.savedOffset)
		asset.size = newSize
		p.layoutInlineDiagrams(top, saved)
	}
	if p.palette == paletteMermaid && p.diagram.index == msg.index {
		p.refreshDiagramPreview()
	}
}

type inlineAnchor struct {
	baseRow, diagram, part, total int
}

func (p preview) inlineAnchor(row int) inlineAnchor {
	baseRow := row
	for index, block := range p.diagrams {
		if block.row < 0 {
			continue
		}
		if block.row >= row {
			break
		}
		asset := p.inline.assets[index]
		if part := row - block.row; part <= asset.rows {
			return inlineAnchor{baseRow: asset.baseRow, diagram: index + 1, part: part, total: asset.rows}
		}
		baseRow -= asset.rows
	}
	return inlineAnchor{baseRow: baseRow}
}

func (p preview) inlineRow(anchor inlineAnchor) int {
	if anchor.diagram > 0 && anchor.diagram <= len(p.diagrams) {
		index := anchor.diagram - 1
		if block := p.diagrams[index]; block.row >= 0 {
			return block.row + anchor.part*p.inline.assets[index].rows/anchor.total
		}
	}
	row := anchor.baseRow
	for _, asset := range p.inline.assets {
		if asset.baseRow >= 0 && asset.baseRow < anchor.baseRow {
			row += asset.rows
		}
	}
	return row
}

func (p *preview) layoutInlineDiagrams(top, saved inlineAnchor) {
	state := &p.inline
	lines := make([]string, 0, len(state.lines))
	start := 0
	for index := range p.diagrams {
		asset, block := &state.assets[index], &p.diagrams[index]
		asset.cols, asset.rows = 0, 0
		block.row = asset.baseRow
		if asset.baseRow < start || asset.baseRow >= len(state.lines) {
			continue
		}
		lines = append(lines, state.lines[start:asset.baseRow+1]...)
		start = asset.baseRow + 1
		block.row = len(lines) - 1
		if asset.size.X == 0 || block.column >= p.viewport.Width {
			continue
		}
		naturalWidth := (asset.size.X + diagramPixelsPerColumn - 1) / diagramPixelsPerColumn
		asset.cols = max(1, min(naturalWidth, p.viewport.Width-block.column-1))
		aspect := float64(asset.size.Y) / float64(asset.size.X) / 2
		const maxRows = 1024
		asset.cols = max(1, min(asset.cols, int(float64(maxRows)/aspect)))
		asset.rows = min(maxRows, int(math.Ceil(float64(asset.cols)*aspect)))
		lines = append(lines, make([]string, asset.rows)...)
	}
	lines = append(lines, state.lines[start:]...)
	p.headings = slices.Clone(state.headings)
	for index := range p.headings {
		heading := &p.headings[index]
		heading.row = p.inlineRow(inlineAnchor{baseRow: heading.row})
	}
	p.setRenderedContentAt(strings.Join(lines, "\n"), p.inlineRow(top))
	p.search.savedOffset = p.inlineRow(saved)
}

func (p *preview) pruneDiagramCache() {
	state := &p.inline
	const pixelBudget = 16_000_000
	total := 0
	for _, asset := range state.assets {
		if asset.image != nil {
			total += asset.size.X * asset.size.Y
		}
	}
	for total > pixelBudget {
		farthest, distance := -1, 0
		for index, asset := range state.assets {
			if asset.image == nil || (p.palette == paletteMermaid && index == p.diagram.index) {
				continue
			}
			if delta := p.diagramDistance(index); delta > distance {
				farthest, distance = index, delta
			}
		}
		if farthest < 0 {
			break
		}
		asset := &state.assets[farthest]
		total -= asset.size.X * asset.size.Y
		asset.image = nil
	}
}

func (p *preview) refreshInlinePictures() {
	previous := p.inline.pictures
	p.inline.pictures = nil
	if !p.showingInlineDiagrams() {
		return
	}
	top, bottom := p.viewport.YOffset, p.viewport.YOffset+p.viewport.Height
	for index, block := range p.diagrams {
		asset := p.inline.assets[index]
		if asset.image == nil || asset.rows == 0 {
			continue
		}
		start := block.row + 1
		first, end := max(start, top), min(start+asset.rows, bottom)
		if first >= end {
			continue
		}
		crop := inlineCrop{index: index, column: block.column, row: first - top, cols: asset.cols,
			rows: end - first, skip: first - start, total: asset.rows}
		if cached := slices.IndexFunc(previous, func(picture inlinePicture) bool {
			return picture.inlineCrop == crop
		}); cached >= 0 {
			p.inline.pictures = append(p.inline.pictures, previous[cached])
			continue
		}
		window := diagramWindow(crop.cols, crop.rows)
		canvas := image.NewRGBA(image.Rectangle{Max: window})
		pixelsPerRow := float64(window.Y) / float64(crop.rows)
		skip := int(math.Round(pixelsPerRow * float64(crop.skip)))
		height := int(math.Round(pixelsPerRow * float64(crop.total)))
		target := image.Rect(0, -skip, window.X, height-skip)
		draw.ApproxBiLinear.Scale(canvas, target, asset.image, asset.image.Bounds(), draw.Src, nil)
		if osc, err := encodeTerminalPicture(canvas, crop.cols, crop.rows, false); err == nil {
			p.inline.pictures = append(p.inline.pictures, inlinePicture{crop, osc})
		}
	}
}

func (p preview) withInlineDiagrams(view string) string {
	if len(p.inline.pictures) == 0 {
		return view
	}
	lines := strings.Split(view, "\n")
	last := len(lines) - 1
	for row := range last {
		lines[row] = ansi.EraseEntireLine + lines[row]
	}
	var placements strings.Builder
	for _, picture := range p.inline.pictures {
		for row := picture.row; row < picture.row+picture.rows; row++ {
			lines[row] = ansi.CursorPosition(picture.column+picture.cols, row+1) +
				ansi.CursorPosition(1, row+1) + lines[row]
		}
		placements.WriteString(ansi.CursorPosition(picture.column+1, picture.row+1))
		placements.WriteString(picture.osc)
	}
	placements.WriteString(ansi.CursorPosition(1, last+1))
	placements.WriteString(ansi.EraseEntireLine)
	lines[last] = placements.String() + lines[last]
	return strings.Join(lines, "\n")
}
