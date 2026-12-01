package main

import (
	"html"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
	"github.com/spacedock-dev/mermaidtext"
)

var (
	mermaidLineBreak = regexp.MustCompile(`(?i)<br\s*/?>`)
	sequenceArrow    = regexp.MustCompile(`-->>|->>|--x|-x|--\)|-\)|-->|->`)
	sequenceMarker   = regexp.MustCompile(`\[[0-9]+\]_*`)
)

type sequenceLabelKind uint8

const (
	sequenceMessageLabel sequenceLabelKind = iota
	sequenceSelfLabel
	sequenceNoteLabel
	sequenceDividerLabel
	sequenceParticipantLabel
)

type sequenceReference struct {
	marker string
	text   string
	kind   sequenceLabelKind
}

type sequenceCompactor struct {
	source       string
	labelWidth   int
	boxWidth     int
	nextLabel    int
	references   map[string]sequenceReference
	knownIDs     map[string]bool
	participants []string
	hasAlias     map[string]bool
}

func compactSequenceRows(source string, width int) []string {
	statements := mermaidStatements(source)
	reserved := html.UnescapeString(source)
	for _, size := range [...]struct{ label, box int }{{12, 10}, {4, 9}, {0, 8}, {0, 6}, {0, 3}} {
		compact := sequenceCompactor{
			source:     reserved,
			labelWidth: size.label,
			boxWidth:   size.box,
			references: make(map[string]sequenceReference),
			knownIDs:   make(map[string]bool),
			hasAlias:   make(map[string]bool),
		}
		var rewritten strings.Builder
		for _, statement := range statements {
			rewritten.WriteString(compact.rewrite(statement) + "\n")
		}
		for _, id := range compact.participants {
			if !compact.hasAlias[id] {
				if label := compact.label(id, sequenceParticipantLabel); label != id {
					rewritten.WriteString("participant " + id + " as " + label + "\n")
				}
			}
		}
		art, ok := mermaidtext.Render(rewritten.String(), mermaidtext.Options{MaxWidth: width})
		if ok && !art.Fallback && mermaidRowsFit(art.PlainLines, width) {
			rows := compact.expand(art, width)
			if len(rows) != 0 && mermaidRowsFit(rows, width) {
				return rows
			}
		}
	}
	if rows := stackedSequenceRows(statements, width); len(rows) != 0 && mermaidRowsFit(rows, width) {
		return rows
	}
	return wrapSequenceText(strings.TrimRight(source, "\r\n"), width)
}

func mermaidRowsFit(rows []string, width int) bool {
	for _, row := range rows {
		if ansi.StringWidth(row) > width {
			return false
		}
	}
	return true
}

func wrapSequenceText(text string, width int) []string {
	text = strings.ReplaceAll(cleanText(text), "\t", " ")
	return strings.Split(ansi.Hardwrap(ansi.Wordwrap(text, width, ""), width, false), "\n")
}

func sequenceLabelText(raw string) string {
	return strings.TrimSpace(cleanText(mermaidLineBreak.ReplaceAllString(html.UnescapeString(raw), "\n")))
}

func sequenceParticipantName(label string) string {
	for _, quote := range []string{`"`, "'", "`"} {
		if inner, found := strings.CutPrefix(label, quote); found {
			if inner, found = strings.CutSuffix(inner, quote); found {
				return inner
			}
		}
	}
	return label
}

func (compact *sequenceCompactor) label(raw string, kind sequenceLabelKind) string {
	raw = strings.TrimSpace(raw)
	limit := compact.labelWidth
	if kind == sequenceParticipantLabel {
		limit = compact.boxWidth
	}
	if raw == "" || (ansi.StringWidth(raw) <= limit && !mermaidLineBreak.MatchString(raw)) {
		return raw
	}
	display := sequenceLabelText(raw)
	var marker string
	for {
		compact.nextLabel++
		marker = "[" + strconv.Itoa(compact.nextLabel) + "]"
		if !strings.Contains(compact.source, marker) {
			break
		}
	}
	if kind == sequenceParticipantLabel {
		display = sequenceParticipantName(display)
		marker += strings.Repeat("_", max(0, limit-len(marker)))
	}
	compact.references[marker] = sequenceReference{marker: marker, text: display, kind: kind}
	return marker
}

func (compact *sequenceCompactor) remember(id string) {
	id = strings.TrimSpace(id)
	if id != "" && !compact.knownIDs[id] {
		compact.knownIDs[id] = true
		compact.participants = append(compact.participants, id)
	}
}

func (compact *sequenceCompactor) rewrite(statement string) string {
	word, rest := sequenceKeyword(statement)
	switch strings.ToLower(word) {
	case "participant", "actor":
		id, alias, found := strings.Cut(rest, " as ")
		compact.remember(id)
		if found {
			compact.hasAlias[strings.TrimSpace(id)] = true
			return word + " " + id + " as " + compact.label(alias, sequenceParticipantLabel)
		}
	case "loop", "alt", "opt", "par", "critical", "break", "else", "and", "option":
		return word + " " + compact.label(rest, sequenceDividerLabel)
	case "note":
		anchor, label, found := strings.Cut(rest, ":")
		if found {
			_, participants := sequenceNoteAnchor(anchor)
			for _, id := range participants {
				compact.remember(id)
			}
			return word + " " + anchor + ": " + compact.label(label, sequenceNoteLabel)
		}
	case "sequencediagram", "autonumber", "activate", "deactivate", "create", "destroy",
		"title", "acctitle", "accdescr", "links", "link", "properties", "rect", "box", "end":
	default:
		if message, ok := parseSequenceMessage(statement); ok {
			compact.remember(message.from)
			compact.remember(message.to)
			if message.hasLabel {
				kind := sequenceMessageLabel
				if message.from == message.to {
					kind = sequenceSelfLabel
				}
				return message.prefix + ": " + compact.label(message.label, kind)
			}
		}
	}
	return statement
}

func sequenceKeyword(statement string) (string, string) {
	word := strings.Fields(statement)[0]
	return word, strings.TrimSpace(statement[len(word):])
}

func sequenceNoteAnchor(anchor string) (string, []string) {
	for _, prefix := range []string{"over ", "left of ", "right of "} {
		if !strings.HasPrefix(strings.ToLower(anchor), prefix) {
			continue
		}
		limit := 1
		if prefix == "over " {
			limit = 2
		}
		var ids []string
		for _, id := range strings.Split(anchor[len(prefix):], ",") {
			if id = strings.TrimSpace(id); id != "" {
				ids = append(ids, id)
				if len(ids) == limit {
					break
				}
			}
		}
		return prefix, ids
	}
	return "", nil
}

type sequenceMessage struct {
	from, to, arrow, label, prefix string
	hasLabel                       bool
}

func parseSequenceMessage(statement string) (sequenceMessage, bool) {
	arrow := sequenceArrow.FindStringIndex(statement)
	if arrow == nil {
		return sequenceMessage{}, false
	}
	target, label, found := strings.Cut(statement[arrow[1]:], ":")
	from := strings.TrimSpace(statement[:arrow[0]])
	to := strings.TrimSpace(strings.TrimLeft(strings.TrimLeftFunc(target, unicode.IsSpace), "+-"))
	return sequenceMessage{
		from: from, to: to, arrow: statement[arrow[0]:arrow[1]],
		label: label, prefix: statement[:arrow[1]] + target, hasLabel: found,
	}, from != "" && to != ""
}

func mermaidStatements(source string) []string {
	var statements []string
	for line := range strings.SplitSeq(source, "\n") {
		start, quoted := 0, false
		for index := 0; index < len(line); index++ {
			switch {
			case line[index] == '"':
				quoted = !quoted
			case !quoted && strings.HasPrefix(line[index:], "%%"):
				line = line[:index]
			case !quoted && line[index] == ';':
				if part := strings.TrimSpace(line[start:index]); part != "" {
					statements = append(statements, part)
				}
				start = index + 1
			}
		}
		if part := strings.TrimSpace(line[start:]); part != "" {
			statements = append(statements, part)
		}
	}
	return statements
}
