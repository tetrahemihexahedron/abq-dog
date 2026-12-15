package main

import (
	"bytes"
	"testing"
	"testing/fstest"
)

func TestLoadTemplates(t *testing.T) {
	files := fstest.MapFS{
		"base.html": {
			Data: []byte(`<title>{{block "title" .}}Site title{{end}}</title>{{block "styles" .}}{{end}}<main>{{block "content" .}}{{end}}</main>`),
		},
		"pages/home/index.html": {
			Data: []byte(`{{define "title"}}Home{{end}}{{define "styles"}}home styles{{end}}{{define "content"}}Home: {{.}}{{end}}`),
		},
		"pages/gallery/index.html": {
			Data: []byte(`{{define "content"}}Gallery: {{.}}{{end}}`),
		},
	}

	templates, err := loadTemplates(files)
	if err != nil {
		t.Fatalf("loading templates: %v", err)
	}

	// Rendering from the cache must not need the source files.
	clear(files)

	want := map[string]string{
		"home/index.html":    `<title>Home</title>home styles<main>Home: dogs &amp; balloons</main>`,
		"gallery/index.html": `<title>Site title</title><main>Gallery: dogs &amp; balloons</main>`,
	}
	if len(templates) != len(want) {
		t.Fatalf("cached template count = %d, want %d", len(templates), len(want))
	}
	for name, want := range want {
		t.Run(name, func(t *testing.T) {
			page, ok := templates[name]
			if !ok {
				t.Fatalf("template %q not cached", name)
			}

			var output bytes.Buffer
			if err := page.ExecuteTemplate(&output, "base.html", "dogs & balloons"); err != nil {
				t.Fatalf("rendering cached template: %v", err)
			}
			if got := output.String(); got != want {
				t.Errorf("rendered template = %q, want %q", got, want)
			}
		})
	}
}

func TestLoadTemplatesErrors(t *testing.T) {
	for _, tt := range []struct {
		name  string
		files fstest.MapFS
	}{
		{
			name: "missing base",
			files: fstest.MapFS{
				"pages/home.html": {Data: []byte(`{{define "content"}}Home{{end}}`)},
			},
		},
		{
			name: "invalid base",
			files: fstest.MapFS{
				"base.html": {Data: []byte(`{{`)},
			},
		},
		{
			name: "missing pages",
			files: fstest.MapFS{
				"base.html": {Data: []byte(`{{block "content" .}}{{end}}`)},
			},
		},
		{
			name: "invalid page",
			files: fstest.MapFS{
				"base.html":       {Data: []byte(`{{block "content" .}}{{end}}`)},
				"pages/home.html": {Data: []byte(`{{`)},
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := loadTemplates(tt.files); err == nil {
				t.Fatal("load templates succeeded, want an error")
			}
		})
	}
}
