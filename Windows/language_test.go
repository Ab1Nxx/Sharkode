package main

import (
	"bytes"
	"html/template"
	"strings"
	"testing"
)

func TestPanelLanguages(t *testing.T) {
	tmpl, err := template.New("panel").Funcs(template.FuncMap{"tr": panelText}).Parse(page)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range panelLanguages {
		state := map[string]any{"View": "settings", "Language": l.Code, "Languages": panelLanguages, "User": "<admin>", "Wake": "ac", "Allowed": true}
		var out bytes.Buffer
		if err := tmpl.Execute(&out, state); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), panelText(l.Code, "个性化")) || !strings.Contains(out.String(), `lang="`+l.Code+`"`) || !strings.Contains(out.String(), "&lt;admin&gt;") {
			t.Fatal(l.Code)
		}
		for key, translations := range interfaceCatalog {
			if translations[l.Code] == "" || strings.Count(translations[l.Code], "%@") != strings.Count(key, "%@") {
				t.Fatalf("%s: %s", l.Code, key)
			}
		}
	}
	if supportsLanguage("../") {
		t.Fatal("invalid language accepted")
	}
}
