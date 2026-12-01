package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"golang.org/x/image/draw"
)

type diagramPreview struct {
	index, level int
	x, y         int
	fitWidth     bool
	image        image.Image
	err          error
	loading      bool
	picture      string
}

func (p *preview) openDiagram() tea.Cmd {
	if !p.mermaidImages {
		p.status = "Mermaid images need iTerm2 (see -mermaid-images)"
		return nil
	}
	if len(p.diagrams) == 0 {
		p.status = "No Mermaid diagrams in this document"
		return nil
	}
	return p.loadDiagram(p.nearestDiagram())
}

func (p preview) nearestDiagram() int {
	nearest, distance := 0, int(^uint(0)>>1)
	for index, block := range p.diagrams {
		if block.row < 0 {
			continue
		}
		delta := p.diagramDistance(index)
		if delta < distance {
			nearest, distance = index, delta
		}
	}
	return nearest
}

func (p *preview) loadDiagram(index int) tea.Cmd {
	p.palette = paletteMermaid
	p.diagram = diagramPreview{index: index}
	p.refreshDiagramPreview()
	return tea.ClearScreen
}

func (p *preview) refreshDiagramPreview() {
	asset := p.inline.assets[p.diagram.index]
	p.diagram.image, p.diagram.err = asset.image, asset.err
	p.diagram.loading = asset.image == nil && asset.err == nil
	p.diagram.refresh(p.viewport.Width, p.diagramHeight())
}

func (p *preview) handleDiagramKey(key tea.KeyMsg) tea.Cmd {
	diagram := &p.diagram
	width, height := p.viewport.Width, p.diagramHeight()
	switch key.String() {
	case "esc", "ctrl+g", "q":
		p.diagram = diagramPreview{}
		p.palette = paletteClosed
		return tea.ClearScreen
	case "[":
		return p.loadDiagram((diagram.index + len(p.diagrams) - 1) % len(p.diagrams))
	case "]":
		return p.loadDiagram((diagram.index + 1) % len(p.diagrams))
	}
	if diagram.image == nil || height == 0 {
		return nil
	}
	window := diagramWindow(width, height)
	switch key.String() {
	case "up", "k":
		diagram.y -= window.Y / 8
	case "down", "j":
		diagram.y += window.Y / 8
	case "left", "h":
		diagram.x -= window.X / 8
	case "right", "l":
		diagram.x += window.X / 8
	case "pgup":
		diagram.y -= window.Y * 7 / 8
	case "pgdown":
		diagram.y += window.Y * 7 / 8
	case "+", "=", "-":
		step := 1
		if key.String() == "-" {
			step = -1
		}
		level := max(-4, min(10, diagram.level+step))
		ratio := math.Pow(1.25, float64(level-diagram.level))
		diagram.x = int(math.Round(float64(diagram.x) * ratio))
		diagram.y = int(math.Round(float64(diagram.y) * ratio))
		diagram.level = level
	case "0", "home", "w":
		diagram.x, diagram.y, diagram.level = 0, 0, 0
		diagram.fitWidth = key.String() == "w"
	default:
		return nil
	}
	diagram.refresh(width, height)
	return nil
}

func (p *preview) handleDiagramMouse(mouse tea.MouseMsg) {
	diagram := &p.diagram
	width, height := p.viewport.Width, p.diagramHeight()
	if diagram.image == nil || height == 0 || mouse.Action != tea.MouseActionPress ||
		!tea.MouseEvent(mouse).IsWheel() {
		return
	}
	window := diagramWindow(width, height)
	columns := max(1, window.X*3/width)
	rows := max(1, window.Y*3/height)
	delta := image.Point{}
	switch mouse.Button {
	case tea.MouseButtonWheelUp, tea.MouseButtonWheelDown:
		direction := 1
		if mouse.Button == tea.MouseButtonWheelUp {
			direction = -1
		}
		if mouse.Shift {
			delta.X = direction * columns
		} else {
			delta.Y = direction * rows
		}
	case tea.MouseButtonWheelLeft:
		delta.X = -columns
	case tea.MouseButtonWheelRight:
		delta.X = columns
	}
	size := diagram.scaledSize(window)
	position := image.Pt(diagram.x, diagram.y)
	if next := clampDiagramPan(position.Add(delta), size, window); next != position {
		diagram.x, diagram.y = next.X, next.Y
		diagram.refresh(width, height)
	}
}

func (p preview) diagramHeight() int {
	if !p.showFooter {
		return 0
	}
	return p.viewport.Height
}

func (p preview) diagramView() string {
	width, height := p.viewport.Width, p.diagramHeight()
	diagram := p.diagram
	header := fmt.Sprintf("Mermaid %d/%d · Esc back", diagram.index+1, len(p.diagrams))
	line := func(s string) string { return ansi.Truncate(s, width, "…") }
	switch {
	case height == 0:
		return line(header)
	case diagram.loading:
		return line(header) + "\n" + line("Rendering diagram…")
	case diagram.err != nil:
		message := strings.Join(strings.Fields(cleanText(diagram.err.Error())), " ")
		rows := wrapSequenceText(message, width)
		return line(header) + "\n" + strings.Join(rows[:min(height, len(rows))], "\n")
	case diagram.picture == "":
		return line(header)
	default:
		footer := fmt.Sprintf("%d/%d · %d%% · Esc back · Wheel/↑↓ pan · +/- zoom · 0 fit · w width · [ ] diagrams",
			diagram.index+1, len(p.diagrams), int(math.Round(math.Pow(1.25, float64(diagram.level))*100)))
		return strings.Repeat("\n", height) + ansi.CursorHomePosition + diagram.picture +
			ansi.CursorPosition(1, height+1) + line(footer)
	}
}

const diagramPixelsPerColumn = 16

func diagramWindow(cols, rows int) image.Point {
	cols, rows = max(1, cols), max(1, rows)
	pixelsPerColumn := min(diagramPixelsPerColumn, 2560/float64(cols), 1536/float64(rows))
	return image.Pt(
		max(1, int(math.Round(float64(cols)*pixelsPerColumn))),
		max(1, int(math.Round(float64(rows)*pixelsPerColumn*2))),
	)
}

func (diagram diagramPreview) scaledSize(window image.Point) image.Point {
	bounds := diagram.image.Bounds()
	scale := float64(window.X) / float64(bounds.Dx())
	if !diagram.fitWidth {
		scale = min(scale, float64(window.Y)/float64(bounds.Dy()))
	}
	scale *= math.Pow(1.25, float64(diagram.level))
	return image.Pt(
		max(1, int(math.Round(float64(bounds.Dx())*scale))),
		max(1, int(math.Round(float64(bounds.Dy())*scale))),
	)
}

func clampDiagramPan(position, size, window image.Point) image.Point {
	return image.Pt(max(0, min(position.X, size.X-window.X)), max(0, min(position.Y, size.Y-window.Y)))
}

func (diagram *diagramPreview) refresh(cols, rows int) {
	diagram.picture = ""
	if diagram.image == nil || rows <= 0 {
		return
	}
	window := diagramWindow(cols, rows)
	bounds := diagram.image.Bounds()
	size := diagram.scaledSize(window)
	position := clampDiagramPan(image.Pt(diagram.x, diagram.y), size, window)
	diagram.x, diagram.y = position.X, position.Y

	canvas := image.NewRGBA(image.Rectangle{Max: window})
	background := color.RGBAModel.Convert(diagram.image.At(bounds.Min.X, bounds.Min.Y)).(color.RGBA)
	background.A = 255
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(background), image.Point{}, draw.Src)
	origin := image.Pt(max(0, (window.X-size.X)/2), max(0, (window.Y-size.Y)/2)).Sub(position)
	target := image.Rectangle{Min: origin, Max: origin.Add(size)}
	draw.ApproxBiLinear.Scale(canvas, target, diagram.image, bounds, draw.Over, nil)

	picture, err := encodeTerminalPicture(canvas, cols, rows, true)
	if err != nil {
		diagram.err = err
		return
	}
	diagram.picture = picture
}

func encodeTerminalPicture(img image.Image, cols, rows int, preserveAspectRatio bool) (string, error) {
	var data bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&data, img); err != nil {
		return "", err
	}
	return itermPicture(data.Bytes(), cols, rows, preserveAspectRatio), nil
}

func itermPicture(pngBytes []byte, cols, rows int, preserveAspectRatio bool) string {
	aspectRatio := 0
	if preserveAspectRatio {
		aspectRatio = 1
	}
	var picture strings.Builder
	fmt.Fprintf(&picture, "\x1b]1337;MultipartFile=inline=1;size=%d;width=%d;height=%d;preserveAspectRatio=%d\a",
		len(pngBytes), cols, rows, aspectRatio)
	const partBytes = 24 << 10
	for offset := 0; offset < len(pngBytes); offset += partBytes {
		picture.WriteString("\x1b]1337;FilePart=")
		picture.WriteString(base64.StdEncoding.EncodeToString(pngBytes[offset:min(len(pngBytes), offset+partBytes)]))
		picture.WriteByte('\a')
	}
	picture.WriteString("\x1b]1337;FileEnd\a")
	return picture.String()
}
