package review

import "testing"

func TestTemplatesAreBuiltIn(t *testing.T) {
	templates := Templates()
	if len(templates) < 2 {
		t.Fatalf("got %d templates, want a small built-in set", len(templates))
	}
	seen := make(map[string]bool, len(templates))
	for _, tmpl := range templates {
		if tmpl.Label == "" || tmpl.Body == "" {
			t.Errorf("template with empty label or body: %+v", tmpl)
		}
		if seen[tmpl.Label] {
			t.Errorf("duplicate template label %q", tmpl.Label)
		}
		seen[tmpl.Label] = true
	}
	templates[0].Body = "mutated"
	if Templates()[0].Body == "mutated" {
		t.Error("Templates returned the saved set; callers can change it")
	}
}
