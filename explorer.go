package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type explorerEntry struct {
	path                string
	depth               int
	directory, expanded bool
}

type fileExplorer struct {
	root, status string
	entries      []explorerEntry
	selected     int
	search       *explorerSearch
}

func isMarkdownFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown", ".mdown", ".mkd", ".mkdn", ".mkdown", ".mdwn":
		return true
	default:
		return false
	}
}

func readExplorerDirectory(path string, depth int) ([]explorerEntry, error) {
	children, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	var directories, files []explorerEntry
	for _, child := range children {
		entry := explorerEntry{path: filepath.Join(path, child.Name()), depth: depth, directory: child.IsDir()}
		if entry.directory {
			directories = append(directories, entry)
		} else if child.Type().IsRegular() && isMarkdownFile(child.Name()) {
			files = append(files, entry)
		}
	}
	return append(directories, files...), nil
}

func (model *preview) openExplorer() {
	explorer := &model.explorer
	model.palette = paletteExplorer
	explorer.selected, explorer.status = 0, ""
	entries, err := readExplorerDirectory(explorer.root, 0)
	explorer.entries = entries
	if err != nil {
		explorer.status = "Cannot read directory: " + err.Error()
		return
	}
	for index := 0; model.path != "" && index < len(explorer.entries); index++ {
		entry := explorer.entries[index]
		if entry.path == model.path {
			explorer.selected = index
			break
		}
		if entry.directory && strings.HasPrefix(model.path, entry.path+string(filepath.Separator)) {
			explorer.selected = index
			if !explorer.expand(index) {
				break
			}
		}
	}
}

func (explorer *fileExplorer) expand(index int) bool {
	entry := explorer.entries[index]
	children, err := readExplorerDirectory(entry.path, entry.depth+1)
	if err != nil {
		explorer.status = "Cannot read directory: " + err.Error()
		return false
	}
	explorer.entries[index].expanded = true
	explorer.entries = slices.Insert(explorer.entries, index+1, children...)
	return true
}

func (explorer *fileExplorer) collapse(index int) {
	end := index + 1
	for end < len(explorer.entries) && explorer.entries[end].depth > explorer.entries[index].depth {
		end++
	}
	explorer.entries[index].expanded = false
	explorer.entries = slices.Delete(explorer.entries, index+1, end)
}

func (model *preview) handleExplorerKey(key tea.KeyMsg) tea.Cmd {
	if model.explorer.search != nil {
		model.handleExplorerSearchKey(key)
		return nil
	}
	if key.Paste {
		return nil
	}
	explorer := &model.explorer
	action := key.String()
	switch action {
	case "esc", "ctrl+g":
		model.palette = paletteClosed
		return nil
	case "r":
		model.openExplorer()
		return nil
	case "/":
		return model.startExplorerSearch()
	}
	if len(explorer.entries) == 0 {
		return nil
	}
	selected := explorer.selected
	entry := explorer.entries[selected]
	last := len(explorer.entries) - 1
	_, rows, _ := model.explorerLayout()
	switch action {
	case "up", "k", "ctrl+p":
		explorer.selected = max(0, selected-1)
	case "down", "j", "ctrl+n":
		explorer.selected = min(last, selected+1)
	case "pgup":
		explorer.selected = max(0, selected-rows)
	case "pgdown":
		explorer.selected = min(last, selected+rows)
	case "home":
		explorer.selected = 0
	case "end":
		explorer.selected = last
	case "left", "h", "backspace":
		explorer.status = ""
		if entry.expanded {
			explorer.collapse(selected)
		} else if entry.depth > 0 {
			for index := selected - 1; index >= 0; index-- {
				if explorer.entries[index].depth < entry.depth {
					explorer.selected = index
					break
				}
			}
		}
	case "right", "l", "enter", " ":
		if entry.directory {
			explorer.status = ""
			switch {
			case !entry.expanded:
				explorer.expand(selected)
			case action == "enter" || action == " ":
				explorer.collapse(selected)
			case selected < last && explorer.entries[selected+1].depth > entry.depth:
				explorer.selected++
			}
		} else if action == "enter" {
			explorer.status = ""
			if err := model.selectExplorerFile(entry.path); err != nil {
				explorer.status = err.Error()
			}
		}
	}
	if explorer.selected != selected {
		explorer.status = ""
	}
	return nil
}

func (model *preview) handleExplorerMouse(mouse tea.MouseMsg) {
	if mouse.Action != tea.MouseActionPress {
		return
	}
	step := model.viewport.MouseWheelDelta
	switch mouse.Button {
	case tea.MouseButtonWheelUp:
		step = -step
	case tea.MouseButtonWheelDown:
	default:
		return
	}
	explorer := &model.explorer
	selected, status, count := &explorer.selected, &explorer.status, len(explorer.entries)
	if search := explorer.search; search != nil {
		selected, status, count = &search.selected, &search.status, len(search.matches)
	}
	if next := clampChoice(*selected+step, count-1); next != *selected {
		*selected, *status = next, ""
	}
}

func (model *preview) selectExplorerFile(path string) error {
	if path != model.path {
		info, err := os.Lstat(path)
		switch {
		case err != nil:
			return fmt.Errorf("Cannot open file: %w", err)
		case !info.Mode().IsRegular():
			return fmt.Errorf("Cannot open file: not a regular file")
		}
		if err := model.openFile(path); err != nil {
			return fmt.Errorf("Cannot open file: %w", err)
		}
	}
	model.palette = paletteClosed
	return nil
}

func (model preview) explorerLayout() (width, rows int, framed bool) {
	width, height := model.viewport.Width, model.viewport.Height
	if model.showFooter {
		height++
	}
	if width >= 30 && height >= 8 {
		return min(80, width-4), min(20, height-2) - 4, true
	}
	return width, max(1, height-2), false
}

func (model preview) explorerView() string {
	explorer := model.explorer
	width, rows, framed := model.explorerLayout()
	contentWidth := width
	if framed {
		contentWidth -= 4
	}
	root := fitExplorerSuffix(explorerText(explorer.root), contentWidth)
	title := "Files"
	footer := "/ Search · Wheel/↑↓ Move · Space Toggle · Enter Open · Esc Back"
	if explorer.status != "" {
		footer = explorerText(explorer.status)
	}
	lines := []string{root}
	visible := min(rows, len(explorer.entries))
	start := clampChoice(explorer.selected-visible/2, len(explorer.entries)-visible)
	switch {
	case explorer.search != nil:
		title = "Find Markdown"
		lines, footer = explorer.search.view(rows, contentWidth)
	case visible == 0:
		message := "No Markdown files or directories"
		if explorer.status != "" {
			message = footer
			footer = "r Refresh · Esc Back"
		}
		lines = append(lines, message)
	default:
		for index := start; index < start+visible; index++ {
			entry := explorer.entries[index]
			cursor, marker := "  ", "  "
			if index == explorer.selected {
				cursor = "› "
			}
			switch {
			case entry.expanded:
				marker = "▾ "
			case entry.directory:
				marker = "▸ "
			case entry.path == model.path:
				marker = "* "
			}
			indent := strings.Repeat("  ", min(entry.depth, max(0, (contentWidth-8)/2)))
			lines = append(lines, cursor+indent+marker+explorerText(filepath.Base(entry.path)))
		}
	}
	for len(lines) < rows+1 {
		lines = append(lines, "")
	}
	lines = append(lines, footer)
	if !framed {
		if model.viewport.Height == 1 {
			if model.showFooter {
				lines = lines[:2]
			} else if explorer.search != nil {
				lines = lines[:1]
			} else {
				lines = lines[1:2]
			}
		}
		for index := range lines {
			lines[index] = ansi.Truncate(lines[index], width, "…")
		}
		return strings.Join(lines, "\n")
	}
	panel := []string{"╭─ " + title + " " + strings.Repeat("─", width-ansi.StringWidth(title)-5) + "╮"}
	for _, line := range lines {
		line = ansi.Truncate(line, contentWidth, "…")
		panel = append(panel, "│ "+padExplorerLine(line, contentWidth)+" │")
	}
	panel = append(panel, "╰"+strings.Repeat("─", width-2)+"╯")
	return model.overlayExplorer(panel, width)
}

func (model preview) overlayExplorer(panel []string, width int) string {
	screen := strings.Split(model.viewport.View(), "\n")
	if model.showFooter {
		screen = append(screen, "")
	}
	left := (model.viewport.Width - width) / 2
	top := (len(screen) - len(panel)) / 2
	rightWidth := model.viewport.Width - left - width
	for index, line := range panel {
		context := screen[top+index]
		before := ansi.Truncate(context, left, "")
		after := ansi.TruncateLeft(context, left+width, "")
		screen[top+index] = padExplorerLine(before, left) + line + ansi.Truncate(after, rightWidth, "")
	}
	return strings.Join(screen, "\n")
}

func padExplorerLine(line string, width int) string {
	return line + strings.Repeat(" ", max(0, width-ansi.StringWidth(line)))
}

func fitExplorerSuffix(line string, width int) string {
	if width <= 0 {
		return ""
	}
	if overflow := ansi.StringWidth(line) - width; overflow > 0 {
		return ansi.TruncateLeft(line, overflow+1, "…")
	}
	return line
}

func explorerText(text string) string {
	text = strings.ReplaceAll(cleanText(text), "\n", " ")
	return strings.ReplaceAll(text, "\t", " ")
}
