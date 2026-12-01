package main

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestSequenceLabelWrapMixedScripts(t *testing.T) {
	rows := wrapSequenceText("一二三四五abcdefghijklmnopqrstuvwxyz\n\nNext", 10)
	want := []string{"一二三四五", "abcdefghij", "klmnopqrst", "uvwxyz", "", "Next"}
	if !slices.Equal(rows, want) {
		t.Fatalf("mixed-script text should wrap without extra blank rows: got %q, want %q", rows, want)
	}
}

func TestRenderDirectoryTreeCodeBlock(t *testing.T) {
	const tree = "example/branches/1060.1.x/\n" +
		"├── example.pro        # qmake SUBDIRS 顶层项目\n" +
		"├── build_x86_64.sh    # 指定 common/tags/1.45.1 + client/tags/1.0 ENDNOTE\n" +
		"├── include/\n" +
		"│   └── types.h\n" +
		"└── src/\n" +
		"    └── main.cpp\n"
	for _, test := range []struct{ name, block string }{
		{"untagged", "```\n" + tree + "```\n"},
		{"python", "```python\n" + tree + "```\n"},
		{"text", "```text\n" + tree + "```\n"},
		{"indented", "    " + strings.ReplaceAll(strings.TrimSuffix(tree, "\n"), "\n", "\n    ") + "\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			const width = 48
			source := "### 目录树\n\n" + test.block + "\n## After\n"
			model := preview{source: source, theme: "dark"}
			next, _ := model.Update(tea.WindowSizeMsg{Width: width, Height: 20})
			model = next.(preview)
			rendered := strings.Join(model.rendered, "\n")
			plain := ansi.Strip(rendered)
			for _, line := range strings.Split(strings.TrimSuffix(tree, "\n"), "\n") {
				if !strings.Contains(plain, line) {
					t.Errorf("tree line was changed or cut: %q", line)
				}
			}
			for _, line := range model.rendered {
				if strings.ContainsAny(line, "├└") && strings.Contains(line, "\x1b[48;5;") {
					t.Errorf("tree line received a syntax-highlighting background: %q", line)
				}
			}
			if strings.Contains(plain, "MDPEEKBLOCK") {
				t.Error("rendering marker leaked into the document")
			}
			if row := model.headings[1].row; row < 0 || !strings.Contains(model.rendered[row], "After") {
				t.Fatal("the outline should point to the heading after the tree")
			}
			if !mermaidRowsFit(strings.Split(model.View(), "\n"), width) {
				t.Fatal("visible lines must fit the viewport")
			}
			for range 20 {
				next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRight})
				model = next.(preview)
			}
			if !strings.Contains(model.View(), "ENDNOTE") {
				t.Error("the end of a long tree line should be accessible by scrolling right")
			}
		})
	}
}

func TestDirectoryTreeKeepsMermaidPreviewOrder(t *testing.T) {
	source := "> ```\n> example/\n> └── main.go\n> ```\n\n```mermaid\nflowchart LR\nA --> B\n```\n"
	rendered, _, diagrams, err := renderMarkdownMode(source, "dark", 64, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(diagrams) != 1 || diagrams[0].row < 0 {
		t.Fatalf("expected a single Mermaid preview: %+v", diagrams)
	}
	lines := strings.Split(ansi.Strip(rendered), "\n")
	tree := strings.Join(lines[:diagrams[0].row], "\n")
	if !strings.Contains(lines[diagrams[0].row], "Mermaid 1 · m preview") ||
		!strings.Contains(tree, "│") || !strings.Contains(tree, "└── main.go") {
		t.Fatalf("expected the quoted directory tree before the first preview:\n%s", ansi.Strip(rendered))
	}
}

func TestRenderMermaidDiagrams(t *testing.T) {
	source := "# Overview\n\n" +
		"```mermaid\nflowchart LR\n  A[草稿] --> B[发布]\n```\n\n" +
		"> ~~~Mermaid\n> sequenceDiagram\n> Alice->>Bob: Hello there\n> ~~~\n\n" +
		"```text\nflowchart LR\n  A --> B\n```\n\n# Finish\n"
	for _, theme := range themes {
		t.Run(theme, func(t *testing.T) {
			rendered, headings, err := renderMarkdown(source, theme, 80)
			if err != nil {
				t.Fatal(err)
			}
			plain := ansi.Strip(rendered)
			for _, wanted := range []string{"┌", "草稿", "发布", "Hello there", "A --> B"} {
				if !strings.Contains(plain, wanted) {
					t.Fatalf("missing %q in rendered Markdown:\n%s", wanted, plain)
				}
			}
			for _, unwanted := range []string{"A[草稿]", "Alice->>Bob", "MDPEEKBLOCK", headingMarker} {
				if strings.Contains(rendered, unwanted) {
					t.Fatalf("unexpected %q in rendered Markdown:\n%s", unwanted, plain)
				}
			}
			if len(headings) != 2 || headings[0].row < 0 || headings[1].row <= headings[0].row ||
				!strings.Contains(strings.Split(plain, "\n")[headings[1].row], "Finish") {
				t.Fatalf("outline should still point to the heading after the diagrams: %+v", headings)
			}
		})
	}
}

func TestRenderMermaidFallback(t *testing.T) {
	source := "```mermaid\npie\n  \"Dogs\": 42\n```\n\n" +
		"```mermaid\nclassDiagram\nnot valid syntax!\n```\n\n" +
		"```mermaid\n```\n\nStill readable.\n"
	rendered, _, err := renderMarkdown(source, "notty", 80)
	if err != nil {
		t.Fatal(err)
	}
	for _, wanted := range []string{`"Dogs": 42`, "not valid syntax!", "Still readable."} {
		if !strings.Contains(ansi.Strip(rendered), wanted) {
			t.Fatalf("fallback did not preserve %q:\n%s", wanted, rendered)
		}
	}
}

func TestRenderMermaidFlowchartQuotedEdgeLabels(t *testing.T) {
	for _, test := range []struct {
		name  string
		link  string
		label string
	}{
		{"WebSocket URL", `-- "ws://127.0.0.1:24388" -->`, "ws://127.0.0.1:24388"},
		{"pipe label", `-->|"ws://127.0.0.1:24388"|`, "ws://127.0.0.1:24388"},
		{"literal pipe", `--> | "read | write" |`, "read | write"},
		{"dotted", `-. "检查 v1.2 | a-b" .->`, "检查 v1.2 | a-b"},
		{"thick", `== "v1.2; a=b %% ready" ==>`, "v1.2; a=b %% ready"},
		{"two-way", `<-- "a-->b" -->`, "a-->b"},
	} {
		t.Run(test.name, func(t *testing.T) {
			diagram := "%% Header comment\nflowchart LR; subgraph PC[\"运维终端\"]\n" +
				"Browser[\"Web 前端\"] " + test.link + " Gateway[WebSocketServer] --> R[Router] %% trailing comment\nend\n"
			source := "```mermaid\n" + diagram + "```\n"
			for _, width := range []int{120, 54} {
				rendered, _, err := renderMarkdown(source, "notty", width)
				if err != nil {
					t.Fatal(err)
				}
				plain := ansi.Strip(rendered)
				if !mermaidRowsFit(strings.Split(plain, "\n"), width) {
					t.Fatalf("flowchart overflows at width %d:\n%s", width, plain)
				}
				for _, wanted := range []string{"运维终端", "Web 前端", "WebSocketServer", "Router", test.label} {
					if !strings.Contains(plain, wanted) {
						t.Errorf("missing %q at width %d:\n%s", wanted, width, plain)
					}
				}
				for _, unwanted := range []string{"│ 0 │", "│ 1 │", "flowchart LR", "trailing comment"} {
					if strings.Contains(plain, unwanted) {
						t.Errorf("unexpected %q at width %d:\n%s", unwanted, width, plain)
					}
				}
			}
			_, _, blocks, err := renderMarkdownMode(source, "notty", 120, true)
			if err != nil || len(blocks) != 1 || blocks[0].source != diagram {
				t.Fatalf("image preview must receive the original Mermaid source: %+v, %v", blocks, err)
			}
		})
	}
}

func TestNormalizeFlowchartLabelsPreservesOtherText(t *testing.T) {
	for _, statement := range []string{
		`A[Text -- "example" --> target] --> B`,
		`A>"text ] -- example --> target"] --> B`,
		`A -->|example -- text --> target| B`,
		`A["quoted; 100%%"] --> B`,
	} {
		if got := normalizeFlowchartLabels(statement); got != statement {
			t.Errorf("unexpected rewrite of %q: %q", statement, got)
		}
	}
}

func TestWideMermaidSequenceFitsViewport(t *testing.T) {
	sequence := `sequenceDiagram
    participant C as 发起远程连接的桌面客户端
    participant G as 调度与鉴权网关
    participant B as 后端会话管理服务
    participant W as 负责实际连接的工作进程
    participant S as 保存连接和会话状态的存储服务
    autonumber
    C->>+G: 发起连接 读取会话配置以及上次连接保留的数据<br/>确认请求参数
    G->>B: 创建会话 检查请求是否符合服务端策略且仍在有效期内
    Note over B,W: 工作进程准备连接时需要完成初始化<BR />然后报告准备就绪
    alt 成功建立连接
        B->>W: 启动连接 根据当前会话配置准备工作进程的运行环境
        W->>W: 检查工作进程的配置和运行环境<br/>自检完成
        W->>S: 保存状态 更新会话记录并写入完整的连接结果
    else 未建立连接
        G-->>-C: 返回错误
    end
`
	for _, width := range []int{64, 80, 100, 120} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			source := "> ```mermaid\n> " + strings.ReplaceAll(strings.TrimSuffix(sequence, "\n"), "\n", "\n> ") + "\n> ```\n\n## After\n"
			rendered, headings, err := renderMarkdown(source, "dark", width)
			if err != nil {
				t.Fatal(err)
			}
			for _, line := range strings.Split(rendered, "\n") {
				if got := ansi.StringWidth(line); got > width {
					t.Fatalf("rendered %d columns in a %d-column viewport", got, width)
				}
			}
			plain := ansi.Strip(rendered)
			for _, wanted := range []string{"▶", "◄", "2. 创建会话", "然后报告准备就绪", "未建立连接", "返回错误"} {
				if !strings.Contains(plain, wanted) {
					t.Errorf("missing %q in rendered sequence:\n%s", wanted, plain)
				}
			}
			for _, unwanted := range []string{"sequenceDiagram", "<br", "<BR", "Sequence labels:", "[1]", "MDPEEKBLOCK"} {
				if strings.Contains(plain, unwanted) {
					t.Errorf("unexpected %q in rendered sequence", unwanted)
				}
			}
			rows := strings.Split(plain, "\n")
			for _, adjacent := range []struct{ text, next string }{
				{"确认请求参数", "▶"},
				{"然后报告准备就绪", "└"},
				{"自检完成", "╮"},
			} {
				found := false
				for row := 0; row+1 < len(rows); row++ {
					if strings.Contains(rows[row], adjacent.text) && strings.Contains(rows[row+1], adjacent.next) {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("%q is not next to its diagram element:\n%s", adjacent.text, plain)
				}
			}
			if len(headings) != 1 || headings[0].row < 0 ||
				!strings.Contains(strings.Split(plain, "\n")[headings[0].row], "After") {
				t.Fatalf("outline should still point to the heading after the diagram: %+v", headings)
			}
		})
	}
}

func TestMermaidSequenceReflowsOnResize(t *testing.T) {
	model := preview{
		theme: "notty",
		source: "```mermaid\nsequenceDiagram; VeryLongParticipantName->>Receiver: " +
			`"a long message; 100%% ready to send"` + " %% comment\n```",
	}
	for _, scenario := range []struct {
		width  int
		wanted []string
		absent string
	}{
		{72, []string{"▶", "VeryLongParticipantName", "a long message; 100%% ready to send"}, "Sequence labels:"},
		{44, []string{"▶", "a long message; 100%%"}, "Sequence labels:"},
		{18, []string{"▶", "100%%"}, "sequenceDiagram"},
		{72, []string{"▶", "VeryLongParticipantName", "a long message; 100%% ready to send"}, "Sequence labels:"},
	} {
		next, _ := model.Update(tea.WindowSizeMsg{Width: scenario.width, Height: 20})
		model = next.(preview)
		if !mermaidRowsFit(model.rendered, scenario.width) {
			t.Fatalf("rendered past %d columns", scenario.width)
		}
		plain := ansi.Strip(strings.Join(model.rendered, "\n"))
		if got := strings.Count(plain, "▶"); got != 1 {
			t.Errorf("expected one arrow at %d columns, got %d:\n%s", scenario.width, got, plain)
		}
		for _, wanted := range scenario.wanted {
			if !strings.Contains(plain, wanted) {
				t.Errorf("missing %q at %d columns:\n%s", wanted, scenario.width, plain)
			}
		}
		if strings.Contains(plain, scenario.absent) {
			t.Errorf("unexpected %q at %d columns:\n%s", scenario.absent, scenario.width, plain)
		}
		if scenario.width == 44 {
			var participant strings.Builder
			body := false
			for row := range strings.SplitSeq(plain, "\n") {
				if strings.Contains(row, "┌") {
					body = true
				} else if strings.Contains(row, "└") {
					break
				} else if body {
					parts := strings.Split(row, "│")
					if len(parts) >= 3 {
						participant.WriteString(strings.TrimSpace(parts[1]))
					}
				}
			}
			if got := participant.String(); got != "VeryLongParticipantName" {
				t.Errorf("participant label wasn't fully wrapped inside the box: %q", got)
			}
		}
	}
}

func TestMermaidSequenceNarrowViewport(t *testing.T) {
	source := "# Example\n\n```mermaid\n" + `sequenceDiagram
participant A as Client
participant B as Gateway
participant C as Manager
participant D as Worker
participant E as Store
participant F as Logger
participant G as Audit
autonumber
A->>B: Open a connection<br>Follow the policy
Note right of B: Verify account
alt Accepted
    B-->>A: Connection ready
else Rejected
    B--xA: Permission denied
end
` + "```"
	for _, width := range []int{40, 48} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			view, _, err := renderMarkdown(source, "dark", width)
			if err != nil {
				t.Fatal(err)
			}
			plain := ansi.Strip(view)
			rows := strings.Split(plain, "\n")
			if !mermaidRowsFit(rows, width) || strings.Contains(view, "sequenceDiagram") {
				t.Fatalf("expected a bounded diagram, not raw Mermaid:\n%s", plain)
			}
			position := 0
			for _, ordered := range []string{
				"Client ──▶ Gateway", "1. Open a connection", "Follow the policy",
				"right of Gateway", "Verify account", "alt Accepted", "Gateway ╌╌▶ Client",
				"2. Connection ready", "else Rejected", "Gateway ╌╌× Client", "3. Permission denied",
			} {
				for position < len(rows) && !strings.Contains(rows[position], ordered) {
					position++
				}
				if position == len(rows) {
					t.Fatalf("missing %q in event order:\n%s", ordered, strings.Join(rows, "\n"))
				}
				position++
			}
		})
	}
}

func TestWideMermaidFlowchartReflowsOnResize(t *testing.T) {
	model := preview{theme: "notty", source: "> ```mermaid\n" +
		"> %% A grouped chart with a comment before the header.\n" +
		"> flowchart LR; subgraph Client[\"Windows 终端\"]\n" +
		"> A[桌面客户端] --> B[会话网关] --> C[浏览器控件] --> D[管理页面]\n" +
		"> B --> W[中转服务]\n" +
		"> end\n> Client -->|检查状态| S[SUPPORT]\n> ```\n\n## After\n"}
	var original string
	for _, width := range []int{180, 65, 180} {
		next, _ := model.Update(tea.WindowSizeMsg{Width: width, Height: 20})
		model = next.(preview)
		if !mermaidRowsFit(model.rendered, width) {
			t.Fatalf("flowchart overflows a %d-column viewport", width)
		}
		plain := ansi.Strip(strings.Join(model.rendered, "\n"))
		for _, label := range []string{"桌面客户端", "会话网关", "浏览器控件", "管理页面", "中转服务", "检查状态", "SUPPORT", "┌"} {
			if !strings.Contains(plain, label) {
				t.Errorf("missing flowchart element %q at width %d", label, width)
			}
		}
		if strings.Contains(plain, "flowchart LR") || strings.Contains(plain, "MDPEEKBLOCK") {
			t.Fatalf("expected a diagram rather than source or markers at width %d", width)
		}
		if original == "" {
			original = plain
		} else if (width == 180) != (plain == original) {
			t.Fatalf("expected the original layout to return when restoring the wide window, got width %d", width)
		}
		if row := model.headings[0].row; row < 0 || !strings.Contains(model.rendered[row], "After") {
			t.Fatalf("heading position was not updated after laying out the diagram at width %d", width)
		}
	}
}

func TestMermaidTooWideForEitherDirectionWrapsSource(t *testing.T) {
	source := "```mermaid\ngraph TB\nA[一段足够长的中文节点标签] --> B[ENDMARK]\n```\n"
	rendered, _, err := renderMarkdown(source, "notty", 15)
	if err != nil {
		t.Fatal(err)
	}
	if !mermaidRowsFit(strings.Split(rendered, "\n"), 15) || !strings.Contains(ansi.Strip(rendered), "ENDMARK") {
		t.Fatal("fallback must fit the viewport without hiding the last node")
	}
}
