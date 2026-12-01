package main

import (
	"cmp"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type explorerSearchFile struct {
	path, lowerPath, lowerName string
}

type explorerMatch struct {
	index, score int
	nameMatch    bool
}

type explorerSearch struct {
	cancel        context.CancelFunc
	scanning      bool
	scanErr       error
	query, status string
	files         []explorerSearchFile
	matches       []explorerMatch
	selected      int
}

type explorerScanMsg struct {
	search *explorerSearch
	files  []explorerSearchFile
	err    error
}

func (model *preview) startExplorerSearch() tea.Cmd {
	root := model.explorer.root
	ctx, cancel := context.WithCancel(context.Background())
	search := &explorerSearch{cancel: cancel, scanning: true}
	model.explorer.search = search
	return func() tea.Msg {
		defer cancel()
		result := explorerScanMsg{search: search}
		err := fs.WalkDir(os.DirFS(root), ".", func(path string, entry fs.DirEntry, readErr error) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if readErr != nil {
				if result.err == nil {
					result.err = readErr
				}
			} else if entry.Type().IsRegular() && isMarkdownFile(entry.Name()) {
				result.files = append(result.files, explorerSearchFile{
					path:      path,
					lowerPath: strings.ToLower(path),
					lowerName: strings.ToLower(entry.Name()),
				})
			}
			return nil
		})
		if err != nil {
			result.err = err
		}
		return result
	}
}

func (model *preview) closeExplorerSearch() {
	if search := model.explorer.search; search != nil {
		search.cancel()
		model.explorer.search = nil
	}
}

func (model *preview) finishExplorerSearch(result explorerScanMsg) {
	search := model.explorer.search
	if search == nil || search != result.search {
		return
	}
	search.scanning = false
	search.files, search.scanErr = result.files, result.err
	search.filter()
}

func (search *explorerSearch) filter() {
	search.matches = search.matches[:0]
	search.selected, search.status = 0, ""
	tokens := strings.Fields(strings.ToLower(search.query))
	for index, file := range search.files {
		score, nameMatch := fuzzyScore(tokens, file.lowerName)
		if nameMatch {
			search.matches = append(search.matches, explorerMatch{index, score, true})
		} else if score, ok := fuzzyScore(tokens, file.lowerPath); ok {
			search.matches = append(search.matches, explorerMatch{index, score, false})
		}
	}
	if len(tokens) != 0 {
		slices.SortStableFunc(search.matches, func(left, right explorerMatch) int {
			if left.nameMatch != right.nameMatch {
				if left.nameMatch {
					return -1
				}
				return 1
			}
			return cmp.Compare(left.score, right.score)
		})
	}
}

func (model *preview) handleExplorerSearchKey(key tea.KeyMsg) {
	search := model.explorer.search
	before := search.query
	selected := search.selected
	_, rows, _ := model.explorerLayout()
	switch key.Type {
	case tea.KeyEsc, tea.KeyCtrlG:
		model.closeExplorerSearch()
		return
	case tea.KeyEnter:
		if len(search.matches) != 0 {
			path := search.files[search.matches[selected].index].path
			if err := model.selectExplorerFile(filepath.Join(model.explorer.root, filepath.FromSlash(path))); err != nil {
				search.status = err.Error()
			} else {
				model.closeExplorerSearch()
			}
		}
		return
	case tea.KeyUp, tea.KeyCtrlP:
		selected--
	case tea.KeyDown, tea.KeyCtrlN:
		selected++
	case tea.KeyPgUp:
		selected -= rows
	case tea.KeyPgDown:
		selected += rows
	case tea.KeyHome:
		selected = 0
	case tea.KeyEnd:
		selected = len(search.matches) - 1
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
	if search.query != before {
		search.filter()
	} else if next := clampChoice(selected, len(search.matches)-1); next != search.selected {
		search.selected, search.status = next, ""
	}
}

func (search *explorerSearch) view(rows, width int) ([]string, string) {
	prompt := "Search: "
	if width < 12 {
		prompt = "/"
	}
	lines := []string{prompt + fitExplorerSuffix(search.query+"▏", width-ansi.StringWidth(prompt))}
	footer := "Wheel/↑↓ Select · Enter Open · Esc Tree"
	if search.status != "" {
		footer = explorerText(search.status)
	} else if search.scanErr != nil {
		footer = "Search incomplete: " + explorerText(search.scanErr.Error())
	} else if len(search.matches) != 0 {
		footer += fmt.Sprintf(" · %d/%d", search.selected+1, len(search.matches))
	}
	switch {
	case search.scanning:
		return append(lines, "Scanning Markdown files…"), footer
	case search.scanErr != nil && len(search.files) == 0:
		return append(lines, "Cannot search directory: "+explorerText(search.scanErr.Error())), footer
	case len(search.files) == 0:
		return append(lines, "No Markdown files found"), footer
	case len(search.matches) == 0:
		return append(lines, "No matching Markdown files"), footer
	}
	visible := min(rows, len(search.matches))
	start := clampChoice(search.selected-visible/2, len(search.matches)-visible)
	for index := start; index < start+visible; index++ {
		cursor := "  "
		if index == search.selected {
			cursor = "› "
		}
		path := explorerText(search.files[search.matches[index].index].path)
		lines = append(lines, cursor+fitExplorerSuffix(path, width-2))
	}
	return lines, footer
}
