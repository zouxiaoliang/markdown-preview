package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestMermaidImageDocumentMarkers(t *testing.T) {
	const source = "# First\n\n~~~mermaid\npie\n\"A\": 1\n~~~\n\n# Second\n\n" +
		"> ```MeRmaiD\n> sequenceDiagram\n> Alice->>Bob: Hello\n> ```\n\n# Last\n"
	for _, width := range []int{14, 80} {
		rendered, headings, diagrams, err := renderMarkdownMode(source, "dark", width, true)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(ansi.Strip(rendered), "\n")
		if len(diagrams) != 2 || len(headings) != 3 || strings.Contains(rendered, "MDPEEKDIAGRAM") {
			t.Fatalf("expected two indexed diagrams and no internal markers:\n%s", rendered)
		}
		if strings.Count(rendered, "Mermaid") != 2 {
			t.Fatalf("each diagram should have exactly one label at width %d: %q", width, lines)
		}
		for index, diagram := range diagrams {
			if diagram.row <= headings[index].row || diagram.row >= headings[index+1].row ||
				!strings.Contains(lines[diagram.row], "Mermaid") {
				t.Errorf("diagram %d row %d should point to its label", index, diagram.row)
			}
		}
		if diagrams[0].source != "pie\n\"A\": 1\n" || diagrams[1].source != "sequenceDiagram\nAlice->>Bob: Hello\n" {
			t.Fatal("image mode must pass the intact source to the renderer")
		}
		p := preview{diagrams: diagrams, viewport: viewport.Model{YOffset: diagrams[1].row - 1, Height: 3}}
		p.inline.assets = make([]diagramAsset, len(diagrams))
		if got := p.nearestDiagram(); got != 1 {
			t.Fatalf("diagram visible in the viewport = %d", got)
		}
	}
}

func TestMermaidImagePreviewNavigation(t *testing.T) {
	p := preview{theme: "notty", mermaidImages: true, source: strings.Repeat("Paragraph.\n\n", 30) +
		"```mermaid\nsequenceDiagram\nA->>B: Test\n```"}
	next, _ := p.Update(tea.WindowSizeMsg{Width: 30, Height: 12})
	p = next.(preview)
	p.viewport.SetYOffset(p.diagrams[0].row - 2)
	offset := p.viewport.YOffset
	p.palette = paletteMermaid
	p.diagram = diagramPreview{loading: true}
	_, p.inline.cancel = context.WithCancel(context.Background())
	p.inline.request = 2
	img := image.NewRGBA(image.Rect(0, 0, 240, 1200))
	for row := range img.Bounds().Dy() {
		for column := range img.Bounds().Dx() {
			img.SetRGBA(column, row, color.RGBA{R: uint8(column), G: uint8(row), A: 255})
		}
	}
	next, _ = p.Update(diagramResult{request: 1, image: img})
	p = next.(preview)
	if !p.diagram.loading {
		t.Fatal("stale render should not update the preview")
	}
	next, _ = p.Update(diagramResult{request: 2, image: img})
	p = next.(preview)
	view := p.View()
	if !strings.Contains(view, "width=30;height=11;") || !strings.Contains(view, "FileEnd") ||
		strings.Count(view, "\n") != 11 || ansi.StringWidth(strings.Split(view, "\n")[11]) > 30 {
		t.Fatal("image and footer must stay inside the viewport")
	}
	if !strings.Contains(view, "FileEnd\a"+ansi.CursorPosition(1, 12)+"1/1 · 100% · Esc back") {
		t.Fatal("the footer must be painted after placing the image")
	}
	pngImage := decodeDiagramPicture(t, view)
	if got, want := pngImage.Bounds().Size(), diagramWindow(30, 11); got != want {
		t.Fatalf("image pixels = %v, want %v", got, want)
	}
	window := diagramWindow(30, 11)
	if size := p.diagram.scaledSize(window); size.X > window.X || size.Y != window.Y {
		t.Fatalf("a tall diagram should open fully in view: image %v, window %v", size, window)
	}
	next, _ = p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'w'}})
	p = next.(preview)
	view = p.View()
	next, _ = p.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	p = next.(preview)
	if p.diagram.y <= 0 || p.View() == view {
		t.Fatal("paging should display a different crop")
	}
	next, _ = p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'+'}})
	p = next.(preview)
	if p.diagram.level != 1 {
		t.Fatal("zoom should increase the diagram scale")
	}
	next, _ = p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'0'}})
	p = next.(preview)
	if p.diagram.level != 0 || p.diagram.x != 0 || p.diagram.y != 0 || p.diagram.fitWidth {
		t.Fatal("0 should reset zoom and show the entire diagram")
	}
	next, _ = p.Update(tea.KeyMsg{Type: tea.KeyEsc})
	p = next.(preview)
	if p.palette != paletteClosed || p.viewport.YOffset != offset || !strings.Contains(p.View(), "FileEnd") {
		t.Fatal("escape should restore the document and its inline image")
	}
}

func TestMermaidPreviewWheelPans(t *testing.T) {
	view := viewport.New(40, 13)
	img := image.NewRGBA(image.Rect(0, 0, 240, 1200))
	for row := range img.Bounds().Dy() {
		for column := range img.Bounds().Dx() {
			img.SetRGBA(column, row, color.RGBA{R: uint8(column), G: uint8(row / 5), A: 255})
		}
	}
	p := preview{ready: true, showFooter: true, viewport: view, mermaidImages: true,
		diagrams: []mermaidBlock{{row: 0}}, inline: inlineDiagrams{assets: []diagramAsset{{image: img}}}}
	press := func(msg tea.Msg) {
		next, _ := p.Update(msg)
		p = next.(preview)
	}
	press(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	press(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'w'}})
	before := p.diagram.picture
	press(tea.MouseMsg{Button: tea.MouseButtonWheelDown})
	if p.diagram.y <= 0 || p.diagram.picture == before {
		t.Fatal("scrolling down in the enlarged preview should reveal a lower part of the image")
	}
	press(tea.MouseMsg{Button: tea.MouseButtonWheelUp})
	if p.diagram.y != 0 || p.diagram.picture != before {
		t.Fatal("scrolling back up should restore the same crop")
	}
	press(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'+'}})
	press(tea.MouseMsg{Button: tea.MouseButtonWheelRight})
	if p.diagram.x <= 0 {
		t.Fatal("horizontal scrolling should pan a zoomed image")
	}
	press(tea.MouseMsg{Button: tea.MouseButtonWheelUp, Shift: true})
	if p.diagram.x != 0 || p.diagram.y != 0 {
		t.Fatal("shift plus wheel should also pan horizontally")
	}
}

func decodeDiagramPicture(t *testing.T, view string) image.Image {
	t.Helper()
	var data bytes.Buffer
	for _, part := range strings.Split(view, "\x1b]1337;FilePart=")[1:] {
		payload, _, _ := strings.Cut(part, "\a")
		decoded, err := base64.StdEncoding.DecodeString(payload)
		if err != nil {
			t.Fatal(err)
		}
		data.Write(decoded)
	}
	img, err := png.Decode(&data)
	if err != nil {
		t.Fatal(err)
	}
	return img
}
