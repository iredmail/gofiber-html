package gofiber_html

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
)

func newTestEngine(t *testing.T) *Engine {
	t.Helper()

	fsys := fstest.MapFS{
		"layout.gohtml": {Data: []byte(`<html><title>{{block "title" .}}{{end}}</title><body>{{block "content" .}}{{end}}</body></html>`)},
		"macros.gohtml": {Data: []byte(`{{define "msg"}}<div>{{.}}</div>{{end}}`)},
		"page.gohtml":   {Data: []byte(`{{template "layout.gohtml" .}}{{define "title"}}T{{end}}{{define "content"}}C{{end}}`)},
	}

	engine := NewFileSystem(fsys, ".gohtml")
	engine.AddLayouts("layout", "macros")

	return engine
}

// TestConcurrentFirstRender 确保不同页面并发首次渲染时没有数据竞争。
func TestConcurrentFirstRender(t *testing.T) {
	const numPages = 32

	fsys := fstest.MapFS{
		"layout.gohtml": {Data: []byte(`<html><body>{{block "content" .}}{{end}}</body></html>`)},
	}
	for i := 0; i < numPages; i++ {
		name := fmt.Sprintf("page%d.gohtml", i)
		fsys[name] = &fstest.MapFile{Data: []byte(
			`{{template "layout.gohtml" .}}{{define "content"}}` + name + `{{end}}`)}
	}

	engine := NewFileSystem(fsys, ".gohtml")
	engine.AddLayouts("layout")

	var wg sync.WaitGroup
	for i := 0; i < numPages; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()

			var buf bytes.Buffer
			name := fmt.Sprintf("page%d", i)
			if err := engine.Render(&buf, name, nil); err != nil {
				t.Errorf("failed in rendering %s: %v", name, err)

				return
			}
			if !strings.Contains(buf.String(), name+".gohtml") {
				t.Errorf("unexpected output for %s: %s", name, buf.String())
			}
		}(i)
	}
	wg.Wait()
}

// TestWarmUp 确保 WarmUp 预解析后模板已缓存且可正常渲染。
func TestWarmUp(t *testing.T) {
	engine := newTestEngine(t)

	if err := engine.WarmUp("page"); err != nil {
		t.Fatalf("failed in warming up: %v", err)
	}

	if len(engine.templates) != 1 {
		t.Fatalf("expected 1 cached template, got %d", len(engine.templates))
	}

	// 再次预热不应重复解析，也不应报错。
	if err := engine.WarmUp("page"); err != nil {
		t.Fatalf("failed in warming up twice: %v", err)
	}

	var buf bytes.Buffer
	if err := engine.Render(&buf, "page", nil); err != nil {
		t.Fatalf("failed in rendering: %v", err)
	}
	if !strings.Contains(buf.String(), "<title>T</title>") {
		t.Fatalf("unexpected output: %s", buf.String())
	}
}

// TestWarmUpReportsSyntaxError 确保 WarmUp 能在启动期报告语法错误。
func TestWarmUpReportsSyntaxError(t *testing.T) {
	fsys := fstest.MapFS{
		"broken.gohtml": {Data: []byte(`{{if .a}}missing end`)},
	}

	engine := NewFileSystem(fsys, ".gohtml")
	if err := engine.WarmUp("broken"); err == nil {
		t.Fatal("expected a syntax error, got nil")
	}
}

// TestWarmUpReportsMissingFile 确保 WarmUp 能报告缺失的 layout/宏文件。
func TestWarmUpReportsMissingFile(t *testing.T) {
	fsys := fstest.MapFS{
		"page.gohtml": {Data: []byte(`page`)},
	}

	engine := NewFileSystem(fsys, ".gohtml")
	engine.AddLayouts("layout")

	if err := engine.WarmUp("page"); err == nil {
		t.Fatal("expected a missing file error, got nil")
	}
}
