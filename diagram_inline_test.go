package main

import (
	"context"
	"image"
	"image/color"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestInlineDiagramScrollsWithDocument(t *testing.T) {
	const source = "# Before\n\n```mermaid\nsequenceDiagram\nA->>B: Hi\n```\n\n# After\n\n"
	p := preview{theme: "dark", mermaidImages: true, source: source + strings.Repeat("Following text.\n\n", 12)}
	next, cmd := p.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	p = next.(preview)
	if cmd == nil {
		t.Fatal("a visible diagram should start rendering without a key press")
	}
	img := image.NewRGBA(image.Rect(0, 0, 600, 960))
	for row := range img.Bounds().Dy() {
		for column := range img.Bounds().Dx() {
			img.SetRGBA(column, row, color.RGBA{R: uint8(row / 4), A: 255})
		}
	}
	after := p.headings[1].row
	next, cmd = p.Update(diagramResult{request: p.inline.request, index: 0, image: img})
	p = next.(preview)
	asset := p.inline.assets[0]
	if cmd != nil || len(p.inline.pictures) != 1 || asset.rows <= p.viewport.Height {
		t.Fatal("the image should fill its own document rows, cropped to the visible viewport")
	}
	crop := p.inline.pictures[0]
	view := p.View()
	if p.headings[1].row != after+asset.rows || !strings.Contains(ansi.Strip(view), "Before") ||
		!strings.Contains(view, ansi.CursorPosition(crop.column+1, crop.row+1)+"\x1b]1337;MultipartFile=") ||
		crop.row != p.diagrams[0].row+1 || crop.row+crop.rows != p.viewport.Height || strings.Count(view, "\n") != 9 {
		t.Fatal("the image must stay between the headings and above the footer")
	}
	first := decodeDiagramPicture(t, view)
	p.viewport.SetYOffset(p.diagrams[0].row + 5)
	next, _ = p.Update(nil)
	p = next.(preview)
	second := decodeDiagramPicture(t, p.View())
	if p.inline.pictures[0].row != 0 || p.inline.pictures[0].skip != 4 ||
		color.RGBAModel.Convert(second.At(0, 0)).(color.RGBA).R <= color.RGBAModel.Convert(first.At(0, 0)).(color.RGBA).R {
		t.Fatal("scrolling should show the corresponding lower pixels at the top of the viewport")
	}
	offset := p.viewport.YOffset
	next, _ = p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	p = next.(preview)
	if p.palette != paletteMermaid || p.diagram.image != img || p.inline.cancel != nil {
		t.Fatal("enlarging should reuse the rendered image")
	}
	next, _ = p.Update(tea.KeyMsg{Type: tea.KeyEsc})
	p = next.(preview)
	if p.viewport.YOffset != offset || len(p.inline.pictures) != 1 {
		t.Fatal("Esc should return to the same part of the inline image")
	}
	p.viewport.SetYOffset(p.headings[1].row)
	next, _ = p.Update(nil)
	p = next.(preview)
	if strings.Contains(p.View(), "MultipartFile") || !strings.Contains(ansi.Strip(p.View()), "After") {
		t.Fatal("after scrolling past the image the following text should be visible normally")
	}
}

func TestInlineDiagramResultPreservesReadingPosition(t *testing.T) {
	const source = "# Before\n\n```mermaid\nflowchart LR\nA-->B\n```\n\n# After\n\n"
	p := preview{theme: "notty", source: source + strings.Repeat("Following text.\n\n", 10), mermaidImages: true}
	next, _ := p.Update(tea.WindowSizeMsg{Width: 50, Height: 8})
	p = next.(preview)
	p.viewport.SetYOffset(p.headings[1].row)
	p.search.savedOffset = p.viewport.YOffset
	p.inline.stop()
	_, p.inline.cancel = context.WithCancel(context.Background())
	p.inline.request = 1
	next, _ = p.Update(diagramResult{request: 1, index: 0, image: image.NewRGBA(image.Rect(0, 0, 180, 180))})
	p = next.(preview)
	if p.inline.assets[0].rows <= 0 || p.viewport.YOffset != p.headings[1].row || p.search.savedOffset != p.headings[1].row {
		t.Fatal("rendering a diagram above the viewport must not jump away from the current text")
	}
	if got := p.inline.assets[0].cols; got != 12 {
		t.Fatalf("small diagrams should not be enlarged to fill the terminal, got %d columns", got)
	}
	p.openDocumentSearch()
	p.handleDocumentSearchKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("After")})
	if len(p.search.matches) != 1 || p.search.matches[0].first.row != p.headings[1].row {
		t.Fatal("search and outline should agree after image rows are inserted")
	}
}
