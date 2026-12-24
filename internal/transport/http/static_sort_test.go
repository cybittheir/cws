package http

import (
	"strings"
	"testing"
)

func TestAllDropdownsUseGlobalAlphabeticalSorting(t *testing.T) {
	script, err := assets.ReadFile("web/static/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	for _, fragment := range []string{
		"sortSelectOptions",
		"Intl.Collator",
		"DOMContentLoaded",
		"document.querySelectorAll(\"select\")",
	} {
		if !strings.Contains(string(script), fragment) {
			t.Errorf("app.js does not contain dropdown sorting fragment %q", fragment)
		}
	}

	for _, file := range []string{
		"web/templates/layout_head.html",
		"web/templates/account_link.html",
		"web/templates/accounts.html",
	} {
		templateData, err := assets.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		if !strings.Contains(string(templateData), `src="/static/app.js" defer`) {
			t.Errorf("%s does not load app.js globally", file)
		}
	}

	directory, err := assets.ReadFile("web/templates/directory.html")
	if err != nil {
		t.Fatalf("read directory template: %v", err)
	}
	if strings.Count(string(directory), `src="/static/app.js"`) != 0 {
		t.Error("directory template must not include app.js a second time")
	}
}
