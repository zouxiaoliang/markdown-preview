package main

import (
	"strconv"
	"strings"
)

func stackedSequenceRows(statements []string, width int) []string {
	const margin = 3
	if width < margin+2 {
		return nil
	}
	participants := make(map[string]string)
	for _, statement := range statements {
		word, rest := sequenceKeyword(statement)
		if strings.EqualFold(word, "actor") || strings.EqualFold(word, "participant") {
			id, alias, found := strings.Cut(rest, " as ")
			if found {
				label := sequenceParticipantName(sequenceLabelText(alias))
				participants[strings.TrimSpace(id)] = strings.Join(strings.Fields(label), " ")
			}
		}
	}
	name := func(id string) string {
		if label := participants[id]; label != "" {
			return label
		}
		return id
	}
	var rows []string
	event := func(title, label string) {
		for index, line := range wrapSequenceText(title, width-margin) {
			prefix := "│  "
			if index == 0 {
				prefix = "├─ "
				if len(rows) == 0 {
					prefix = "┌─ "
				}
			}
			rows = append(rows, prefix+line)
		}
		if label != "" {
			for _, line := range wrapSequenceText(label, width-margin) {
				rows = append(rows, "│  "+line)
			}
		}
	}
	var blocks []bool
	numbered, messageCount := false, 0
	for _, statement := range statements {
		word, rest := sequenceKeyword(statement)
		switch strings.ToLower(word) {
		case "autonumber":
			numbered = true
		case "note":
			anchor, label, found := strings.Cut(rest, ":")
			if found {
				side, ids := sequenceNoteAnchor(anchor)
				for index, id := range ids {
					ids[index] = name(id)
				}
				event("Note "+side+strings.Join(ids, ", "), sequenceLabelText(label))
			}
		case "loop", "alt", "opt", "par", "critical", "break":
			blocks = append(blocks, true)
			event(sequenceLabelText(statement), "")
		case "else", "and", "option":
			if len(blocks) != 0 && blocks[len(blocks)-1] {
				event(sequenceLabelText(statement), "")
			}
		case "rect", "box":
			blocks = append(blocks, false)
		case "end":
			if len(blocks) != 0 {
				if blocks[len(blocks)-1] {
					event("end", "")
				}
				blocks = blocks[:len(blocks)-1]
			}
		case "sequencediagram", "participant", "actor", "activate", "deactivate", "create", "destroy",
			"title", "acctitle", "accdescr", "links", "link", "properties":
		default:
			message, ok := parseSequenceMessage(statement)
			if !ok {
				continue
			}
			shaft, head := "──", "▶"
			if strings.HasPrefix(message.arrow, "--") {
				shaft = "╌╌"
			}
			if strings.HasSuffix(message.arrow, "x") {
				head = "×"
			}
			label := sequenceLabelText(message.label)
			if numbered {
				messageCount++
				label = strings.TrimSpace(strconv.Itoa(messageCount) + ". " + label)
			}
			event(name(message.from)+" "+shaft+head+" "+name(message.to), label)
		}
	}
	if len(rows) == 0 {
		return nil
	}
	return append(rows, "└─")
}
