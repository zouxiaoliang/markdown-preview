package main

import (
	"strings"

	"github.com/spacedock-dev/mermaidtext"
)

func renderMermaidText(source string, options mermaidtext.Options) (mermaidtext.Art, bool) {
	if !strings.ContainsRune(source, '"') {
		return mermaidtext.Render(source, options)
	}
	statements := mermaidStatements(source)
	if len(statements) > 0 {
		switch strings.ToLower(strings.Fields(statements[0])[0]) {
		case "graph", "flowchart":
			changed := false
			for index := 1; index < len(statements); index++ {
				normalized := normalizeFlowchartLabels(statements[index])
				changed = changed || normalized != statements[index]
				statements[index] = normalized
			}
			if changed {
				source = strings.Join(statements, "\n")
			}
		}
	}
	return mermaidtext.Render(source, options)
}

func normalizeFlowchartLabels(statement string) string {
	var normalized strings.Builder
	start := 0
	for index := 0; index < len(statement); {
		rest := statement[index:]
		switch rest[0] {
		case '[', '(', '{', '>':
			closer := map[byte]byte{'[': ']', '(': ')', '{': '}', '>': ']'}[rest[0]]
			index += flowchartTextEnd(rest, closer)
		case '"', '|':
			index += flowchartTextEnd(rest, rest[0])
		case '-', '.', '=', '<':
			opEnd := flowchartOperatorEnd(rest)
			op := rest[:opEnd]
			label, trailingOp, consumed := quotedFlowchartLabel(op, rest[opEnd:])
			if consumed > 0 {
				normalized.WriteString(statement[start:index])
				normalized.WriteString(op)
				normalized.WriteString(trailingOp)
				normalized.WriteString(`|"`)
				normalized.WriteString(strings.ReplaceAll(label, "|", "&#124;"))
				normalized.WriteString(`"|`)
				start = index + opEnd + consumed
			}
			index += opEnd + consumed
		default:
			index++
		}
	}
	if start == 0 {
		return statement
	}
	normalized.WriteString(statement[start:])
	return normalized.String()
}

func quotedFlowchartLabel(op, rest string) (label, trailingOp string, consumed int) {
	text := strings.TrimLeft(rest, " \t")
	piped := strings.HasPrefix(text, "|")
	if piped {
		text = strings.TrimLeft(text[1:], " \t")
	}
	body, ok := strings.CutPrefix(text, `"`)
	if !ok {
		return "", "", 0
	}
	label, after, ok := strings.Cut(body, `"`)
	if !ok {
		return "", "", 0
	}
	after = strings.TrimLeft(after, " \t")
	if piped {
		if strings.HasPrefix(after, "|") {
			return label, "", len(rest) - len(after) + 1
		}
	} else if len(op) >= 2 && !strings.ContainsAny(op, ">ox") &&
		len(after) > 0 && strings.ContainsRune("-.=", rune(after[0])) {
		opEnd := flowchartOperatorEnd(after)
		if opEnd >= 2 {
			return label, after[:opEnd], len(rest) - len(after) + opEnd
		}
	}
	return "", "", 0
}

func flowchartOperatorEnd(text string) int {
	end := len(text) - len(strings.TrimLeft(text, "-.=<>"))
	if end > 0 && end < len(text) && (text[end] == 'o' || text[end] == 'x') &&
		(end+1 == len(text) || strings.ContainsRune(" \t|&;", rune(text[end+1]))) {
		end++
	}
	return end
}

func flowchartTextEnd(text string, closer byte) int {
	quoted := false
	for index := 1; index < len(text); index++ {
		if !quoted && text[index] == closer {
			return index + 1
		}
		if text[index] == '"' {
			quoted = !quoted
		}
	}
	return len(text)
}
