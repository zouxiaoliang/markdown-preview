# Markdown Preview (`mdpeek`)

[![Go](https://img.shields.io/badge/Go-1.24%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Release](https://img.shields.io/github/v/release/zouxiaoliang/markdown-preview)](https://github.com/zouxiaoliang/markdown-preview/releases/latest)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

A TUI Markdown previewer for the terminal. Read agent-generated Markdown docs on remote Linux via SSH—without downloading files or opening a browser. Built with [Bubble Tea](https://github.com/charmbracelet/bubbletea) and [Glamour](https://github.com/charmbracelet/glamour).

![mdpeek preview](docs/demo-preview.png)

**Features:** headings, lists, tables, fenced code blocks · outline jump (`o`) · reload (`r`) · themes `dark` (default) / `light` / `notty` via `-theme` or `/theme` · slash commands

<details>
<summary>Demo: outline, scroll, search | 演示：大纲、滚动、搜索</summary>

![mdpeek demo](docs/demo.gif)

</details>

## Install

```sh
go install github.com/zouxiaoliang/markdown-preview@latest
```

Or download a prebuilt binary from the [releases page](https://github.com/zouxiaoliang/markdown-preview/releases).

Cross-compile via Makefile: `make linux-amd64`, `make darwin-arm64`, etc. Build the short alias with `make mdpeek`.

---

**在终端直接阅读远程 Linux 上由 AI agent 生成的 Markdown 文档。** 用 iTerm2 等终端通过 SSH 登录远程机器后，可以直接打开 agent 写好的计划、分析报告或运行记录，不必把文件下载到本地，也不必打开浏览器。

![Mermaid 流程图与目录树渲染](docs/demo-mermaid.png)

`mdpeek`（Markdown Peek）支持渲染标题、列表、表格和围栏代码块，并随终端宽度调整换行。长文档可以按 `o` 搜索并跳转到标题；agent 更新文件后，按 `r` 就能重新读取。

代码块里的 Unicode 目录树保留原有缩进和对齐，不做语法高亮。注释超出屏幕时，可用 `←` / `→` 横向查看。

## 通过 SSH 快速上手

如果远程 Linux 已安装 Go 1.24+，可以直接用 `go install` 安装，无需克隆仓库。在 iTerm2 等终端里运行：

```sh
ssh user@linux-host
go install github.com/zouxiaoliang/markdown-preview@latest
markdown-preview ~/project/docs/agent-report.md
```

把示例中的主机和文档路径换成你的实际值。预览程序在远程 Linux 上运行，读取的是远程文件。按 `q` 退出预览后会回到远程 shell。

再次运行 `go install` 命令即可更新。如果安装后找不到 `markdown-preview`，请确认 `GOBIN`（未设置时默认为 `$(go env GOPATH)/bin`）已加入远程 shell 的 `PATH`。

### 远程机器没有 Go

在本地仓库目录交叉编译，只把可执行文件传到远程机器：

```sh
make linux-amd64
scp dist/markdown-preview-linux-amd64 user@linux-host:~/mdpeek
ssh -t user@linux-host '~/mdpeek ~/project/docs/agent-report.md'
```

在远程机器上用 `uname -m` 确认架构：`x86_64` 用 `linux-amd64`；`aarch64` 用 `linux-arm64`，并将上传的文件改为 `dist/markdown-preview-linux-arm64`。上面的 `ssh -t` 为交互式预览分配终端；如果已经登录远程 shell，直接运行 `~/mdpeek` 并传入文件路径即可。

## 本地使用与主题

也可以在本地交互式终端里直接运行：

```sh
go run . README.md
go run . -theme light README.md
go run . .
```

选项放在路径之前。主题支持 `dark`（默认）、`light` 和 `notty`（无颜色，仍可交互）。在预览中可用 `/theme` 打开选择器，或用 `/theme light` 直接切换。

在仓库目录执行 `go install .` 安装的命令名是 `markdown-preview`；如果想构建短名称，执行 `make mdpeek`，产物为 `dist/mdpeek`（Windows 上为 `dist/mdpeek.exe`）。

## 常用操作

| 快捷键 | 操作 |
| --- | --- |
| `↑` / `↓`、`k` / `j` 或鼠标滚轮 | 滚动 |
| `←` / `→` 或 `h` / `l` | 横向滚动宽图表或长行 |
| `PgUp` / `PgDn` | 翻页 |
| `Home` / `End` 或 `g` / `G` | 跳到开头 / 末尾 |
| `r` | 重新读取文件 |
| `o` | 打开文档大纲 |
| `s` | 搜索当前文档正文 |
| `n` / `N` | 跳到下一个 / 上一个命中 |
| `/` | 打开命令栏 |
| `q` 或 `Ctrl+C` | 退出 |

按 `o` 或输入 `/outline` 打开大纲，输入文字筛选标题，用 `↑` / `↓` 或 `PgUp` / `PgDn` 选择，按 `Enter` 跳转。若面板显示了章节预览，可用 `Alt+↑` / `Alt+↓` 或 `Alt+PgUp` / `Alt+PgDn` 单独滚动它；按 `Esc` 返回原阅读位置。

按 `s` 或输入 `/search` 搜索正文。搜索匹配渲染后的文字，不区分大小写，输入时即时高亮。用 `↑` / `↓` 切换命中，`Enter` 确认并继续阅读，之后可按 `n` / `N` 循环跳转。按 `Esc` 取消并返回原阅读位置；用空查询按 `Enter` 可清除高亮。

命令栏支持 `/theme`、`/outline`、`/search`、`/reload`、`/top`、`/bottom` 和 `/quit`。用 `↑` / `↓`（或 `Ctrl+P` / `Ctrl+N`）选择建议，`Tab` 补全，`Enter` 执行。按 `Esc` 隐藏建议，再按一次返回预览；也可用 `Ctrl+G` 直接返回。

## 浏览目录

传入目录时，启动后会弹出目录树。树中保留子目录，文件只显示常见 Markdown 后缀（如 `.md`、`.markdown`、`.mdown`、`.mkd`，不区分大小写），不跟随树内的符号链接。显式传入单个文件时，仍直接预览，不限制后缀。

用鼠标滚轮、触控板、`↑` / `↓` 或 `k` / `j` 上下浏览。按 `空格` 展开或折叠目录；`Enter` 也可以切换目录展开状态，选中文件时则打开文件。`→` / `l` 展开或移入子目录，`←` / `h` 折叠或返回上级，`Esc` 关闭弹窗，`r` 刷新目录树。

在目录树里按 `/` 搜索整个传入目录，包括未展开的子目录。输入文件名或相对路径的一部分即可模糊匹配，文件名命中优先。用滚轮或 `↑` / `↓` 浏览结果，`Enter` 打开，`Esc` 回到原来的树位置。

预览时按 `e` 或输入 `/explorer` 可重新打开目录树并定位到当前文件。切换文件后从新文件顶部开始阅读；只关闭弹窗不会改变阅读位置。

## Mermaid 图表

在直连的 **iTerm2 3.5+** 中，Mermaid 代码块会用官方渲染器生成图片，显示在正文的原位置。滚动到图表时自动渲染，长图可以随正文逐段滚动，不会盖住前后的文字。

按 `m`（或输入 `/mermaid`）打开最近的图，默认让整张图适应窗口。`+` / `-` 缩放，`w` 适应宽度，`0` 恢复整图。放大后可用滚轮、触控板或方向键平移，`Shift` + 滚轮横向移动，`PgUp` / `PgDn` 翻页。`[` / `]` 切图，`Esc` 回到原来的阅读位置。

如果 iTerm2 弹出 “Allow Terminal-Initiated Display?”，需允许显示图片。

图像模式在运行 `mdpeek` 的机器上调用 `mmdc`，需要 Node.js 和 Chromium，但不会打开浏览器窗口或将文档上传到在线渲染服务。请把 `mmdc` 安装到 `PATH`：

```sh
npm install -g @mermaid-js/mermaid-cli
```

如果使用系统已有的 Chrome，可通过 `PUPPETEER_EXECUTABLE_PATH` 指定路径；macOS 上会自动尝试 `/Applications` 中的 Google Chrome。直连 SSH 到远程主机时，如没有传递 `TERM_PROGRAM`，可以在 iTerm2 内用 `mdpeek -mermaid-images 文件.md` 开启，且渲染器须装在远程主机。普通 `tmux` 会话默认不启用。

其他终端（或使用 `-mermaid-images=false`）保留无依赖的 Unicode 预览，不完全兼容 Mermaid.js；无法绘制的图仍显示源码。

````markdown
```mermaid
flowchart LR
    A[草稿] --> B[审核] --> C[发布]
```
````

在 Unicode 模式下，超宽时序图会紧凑排版；泳道放不下时，改为从上到下排列消息和注释。流程图放不下时会尝试换方向重排；仍放不下的图会换行显示 Mermaid 源码，不截掉右侧内容。

## 从源码构建

本项目使用 Go、Bubble Tea 和 Glamour。Makefile 构建需要 Go 1.24+、GNU Make 和 POSIX shell（Windows 可用 MSYS2）。`just` 为可选工具，其任务调用 Makefile。交叉编译不需要 C 工具链。

| 任务 | Make | Just |
| --- | --- | --- |
| 构建当前系统和架构 | `make build` | `just build` |
| 运行测试 | `make test` | `just test` |
| 构建全部六个目标 | `make release` | `just release` |
| 构建单个平台的两种架构 | `make windows`、`make linux`、`make macos` | `just windows`、`just linux`、`just macos` |
| 构建单个目标，例如 Linux ARM64 | `make linux-arm64` | `just target linux-arm64` |
| 清理构建产物 | `make clean` | `just clean` |

构建目标覆盖 Linux、macOS（Go 中的 `darwin`）和 Windows 的 `amd64` / `arm64`。产物位于 `dist/markdown-preview-<os>-<arch>`，Windows 文件带 `.exe` 后缀。
