package main

import (
	"fmt"
	"html/template"
	"io/fs"
	"strings"
)

func loadTemplates(files fs.FS) (map[string]*template.Template, error) {
	base, err := template.ParseFS(files, "base.html")
	if err != nil {
		return nil, fmt.Errorf("parsing base template: %w", err)
	}

	cache := make(map[string]*template.Template)
	err = fs.WalkDir(files, "pages", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(name, ".html") {
			return nil
		}

		// Keep each page's block definitions independent.
		page, err := base.Clone()
		if err != nil {
			return fmt.Errorf("cloning base template for %q: %w", name, err)
		}
		page, err = page.ParseFS(files, name)
		if err != nil {
			return fmt.Errorf("parsing page template %q: %w", name, err)
		}

		cache[strings.TrimPrefix(name, "pages/")] = page
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("loading page templates: %w", err)
	}

	return cache, nil
}
