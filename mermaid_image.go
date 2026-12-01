package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func defaultMermaidImages() bool {
	return os.Getenv("TERM_PROGRAM") == "iTerm.app" && os.Getenv("TMUX") == ""
}

func renderMermaidImage(ctx context.Context, renderer, source, theme string) (image.Image, error) {
	const maxSource = 64 << 10
	if len(source) > maxSource {
		return nil, errors.New("Mermaid source exceeds 64 KiB")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	directory, err := os.MkdirTemp("", "mdpeek-mermaid-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(directory)

	config := `{
		"securityLevel":"strict",
		"secure":["secure","securityLevel","startOnLoad","maxTextSize","maxEdges","themeCSS"],
		"maxTextSize":65536,
		"fontFamily":"Arial, PingFang SC, Noto Sans CJK SC, sans-serif",
		"sequence":{"wrap":true}
	}`
	if err := os.WriteFile(filepath.Join(directory, "config.json"), []byte(config), 0600); err != nil {
		return nil, err
	}
	browserConfig := `{"args":["--disable-background-networking","--proxy-server=http://127.0.0.1:9","--proxy-bypass-list=<-loopback>","--host-resolver-rules=MAP * ~NOTFOUND"]}`
	if err := os.WriteFile(filepath.Join(directory, "browser.json"), []byte(browserConfig), 0600); err != nil {
		return nil, err
	}
	background, mermaidTheme := "#ffffff", "default"
	if theme == "dark" {
		background, mermaidTheme = "#1e1e1e", "dark"
	}
	cmd := exec.CommandContext(ctx, renderer, "-i", "-", "-o", "diagram.png", "-c", "config.json",
		"-p", "browser.json", "-t", mermaidTheme, "-b", background, "-s", "2", "-q")
	cmd.Dir = directory
	cmd.Stdin = strings.NewReader(source)
	cmd.WaitDelay = 2 * time.Second
	if runtime.GOOS != "windows" {
		cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	}
	if runtime.GOOS == "darwin" && os.Getenv("PUPPETEER_EXECUTABLE_PATH") == "" {
		const chrome = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
		if _, err := os.Stat(chrome); err == nil {
			cmd.Env = append(cmd.Environ(), "PUPPETEER_EXECUTABLE_PATH="+chrome)
		}
	}
	var diagnostics bytes.Buffer
	cmd.Stderr = &diagnostics
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("Mermaid rendering: %w", ctx.Err())
		}
		text := strings.TrimSpace(diagnostics.String())
		for _, line := range strings.Split(text, "\n") {
			if strings.Contains(line, "Error:") {
				text = strings.TrimSpace(line)
				break
			}
		}
		if text != "" {
			return nil, fmt.Errorf("mmdc: %.300s", text)
		}
		return nil, fmt.Errorf("mmdc: %w", err)
	}
	file, err := os.Open(filepath.Join(directory, "diagram.png"))
	if err != nil {
		return nil, err
	}
	defer file.Close()

	metadata, err := png.DecodeConfig(file)
	if err != nil {
		return nil, fmt.Errorf("invalid Mermaid PNG: %w", err)
	}
	const maxPixels = 48_000_000
	if metadata.Height <= 0 || metadata.Width > maxPixels/metadata.Height {
		return nil, errors.New("Mermaid image exceeds 48 megapixels")
	}
	if _, err := file.Seek(0, 0); err != nil {
		return nil, err
	}
	return png.Decode(file)
}
