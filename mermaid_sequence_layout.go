package main

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/spacedock-dev/mermaidtext"
)

type sequenceLabelPosition struct {
	sequenceReference
	column int
}

func (compact sequenceCompactor) expand(art mermaidtext.Art, width int) []string {
	if len(art.PlainLines) < 4 {
		return nil
	}
	rows := make([]string, 0, len(art.PlainLines))
	lifelines := art.PlainLines[3]
	for index := 0; index < len(art.PlainLines); index++ {
		row := art.PlainLines[index]
		labels := compact.labelsOnRow(row)
		if len(labels) == 0 {
			rows = append(rows, row)
			continue
		}
		label := labels[0]
		switch label.kind {
		case sequenceParticipantLabel:
			header := sequenceParticipantRows(row, art.Lines[index], labels)
			const maxParticipantRows = 8
			if len(header) > maxParticipantRows {
				return nil
			}
			rows = append(rows, header...)
		case sequenceNoteLabel:
			if len(rows) == 0 || index+1 == len(art.PlainLines) {
				return nil
			}
			top, bottom := art.PlainLines[index-1], art.PlainLines[index+1]
			note := sequenceNoteRows(top, row, bottom, label.text, width)
			if len(note) == 0 {
				return nil
			}
			rows = append(rows[:len(rows)-1], note...)
			index++
		case sequenceDividerLabel:
			text := sequenceInlineLabel(art.Lines[index], label.sequenceReference)
			rule := strings.Repeat("─", width)
			for lineIndex, line := range wrapSequenceText(text, width-4) {
				base := lifelines
				if lineIndex == 0 {
					base = rule
				}
				rows = append(rows, paintSequenceRow(base, 2, " "+line+" "))
			}
		default:
			text := sequenceInlineLabel(art.Lines[index], label.sequenceReference)
			message := sequenceMessageRows(lifelines, text, label.column, width)
			if label.kind == sequenceSelfLabel {
				if len(rows) == 0 {
					return nil
				}
				top := rows[len(rows)-1]
				rows = append(rows[:len(rows)-1], message...)
				rows = append(rows, top, sequenceRowWithoutText(art.Lines[index]))
			} else {
				rows = append(rows, message...)
			}
		}
	}
	return rows
}

func (compact sequenceCompactor) labelsOnRow(row string) []sequenceLabelPosition {
	var labels []sequenceLabelPosition
	for _, match := range sequenceMarker.FindAllStringIndex(row, -1) {
		if ref, found := compact.references[row[match[0]:match[1]]]; found {
			labels = append(labels, sequenceLabelPosition{sequenceReference: ref, column: ansi.StringWidth(row[:match[0]])})
		}
	}
	return labels
}

func sequenceInlineLabel(line mermaidtext.Line, ref sequenceReference) string {
	for _, span := range line {
		if (span.Role == mermaidtext.RoleNodeText || span.Role == mermaidtext.RoleEdgeLabel) &&
			strings.Contains(span.Text, ref.marker) {
			return strings.TrimSpace(strings.Replace(span.Text, ref.marker, ref.text, 1))
		}
	}
	return ref.text
}

func sequenceParticipantRows(first string, line mermaidtext.Line, labels []sequenceLabelPosition) []string {
	empty := sequenceRowWithoutText(line)
	rows := []string{first}
	for _, label := range labels {
		width := len(label.marker)
		for index, text := range wrapSequenceText(label.text, width) {
			if index == len(rows) {
				rows = append(rows, empty)
			}
			padding := max(0, width-ansi.StringWidth(text))
			fill := strings.Repeat(" ", padding/2) + text + strings.Repeat(" ", padding-padding/2)
			rows[index] = paintSequenceRow(rows[index], label.column, fill)
		}
	}
	return rows
}

func sequenceRowWithoutText(line mermaidtext.Line) string {
	var row strings.Builder
	for _, span := range line {
		if span.Role == mermaidtext.RoleNodeText {
			row.WriteString(strings.Repeat(" ", ansi.StringWidth(span.Text)))
		} else {
			row.WriteString(span.Text)
		}
	}
	return row.String()
}

func sequenceMessageRows(lifelines, text string, anchor, width int) []string {
	rows := wrapSequenceText(text, width-2)
	widest := 0
	for _, row := range rows {
		widest = max(widest, ansi.StringWidth(row))
	}
	column := max(0, min(anchor-1, width-widest-2))
	for index, row := range rows {
		rows[index] = paintSequenceRow(lifelines, column, " "+row+" ")
	}
	return rows
}

func sequenceNoteRows(top, body, bottom, text string, width int) []string {
	left, right := strings.Index(top, "┌"), strings.Index(top, "┐")
	if left < 0 || right <= left {
		return nil
	}
	start := ansi.StringWidth(top[:left])
	boxWidth := ansi.StringWidth(top[left:right]) + 1
	for line := range strings.SplitSeq(text, "\n") {
		boxWidth = max(boxWidth, min(width, ansi.StringWidth(line)+4))
	}
	start = min(start, width-boxWidth)
	border := strings.Repeat("─", boxWidth-2)
	rows := []string{paintSequenceRow(top, start, "┌"+border+"┐")}
	for _, line := range wrapSequenceText(text, boxWidth-4) {
		padding := strings.Repeat(" ", max(0, boxWidth-4-ansi.StringWidth(line)))
		rows = append(rows, paintSequenceRow(body, start, "│ "+line+padding+" │"))
	}
	return append(rows, paintSequenceRow(bottom, start, "└"+border+"┘"))
}

func paintSequenceRow(row string, column int, text string) string {
	before := ansi.Cut(row, 0, column)
	padding := strings.Repeat(" ", max(0, column-ansi.StringWidth(before)))
	after := ansi.Cut(row, column+ansi.StringWidth(text), ansi.StringWidth(row))
	return before + padding + text + after
}
