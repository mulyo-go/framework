package gbr

import (
	"embed"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreprocessorBasics(t *testing.T) {
	// Test escaping @{{ }}
	input := `Hello @{{ name }}!`
	expected := `Hello {{ "{{" }} name {{ "}}" }}!`
	res := preprocessGbr(input)
	if res != expected {
		t.Errorf("preprocess @{{ }} failed: got %q, want %q", res, expected)
	}

	// Test @if conditional
	input = `@if($isAdmin)<span>Admin</span>@endif`
	res = preprocessGbr(input)
	if !strings.Contains(res, `{{ if .IsAdmin }}`) || !strings.Contains(res, `{{ end }}`) {
		t.Errorf("preprocess @if failed: got %q", res)
	}

	// Test @foreach
	input = `@foreach($users as $user)<div>{{ $user.name }}</div>@endforeach`
	res = preprocessGbr(input)
	if !strings.Contains(res, `{{ range $user := .Users }}`) || !strings.Contains(res, `{{ end }}`) {
		t.Errorf("preprocess @foreach failed: got %q", res)
	}

	// Test @csrf
	input = `<form>@csrf</form>`
	res = preprocessGbr(input)
	if !strings.Contains(res, `<input type="hidden" name="_token" value="{{ .CsrfToken }}">`) {
		t.Errorf("preprocess @csrf failed: got %q", res)
	}
}

func TestStackUnescapesTabAndNewlines(t *testing.T) {
	stack := &templateStack{items: map[string]string{}}
	input := `\tvar $modal = $('#menuModal');\n\tvar regex = /^\d+$/;`
	stack.Set("js", input)
	res := string(stack.Render("js"))
	if strings.Contains(res, `\t`) {
		t.Errorf("rendered stack output should not contain literal \\t string, got:\n%s", res)
	}
	if !strings.Contains(res, "\tvar $modal") {
		t.Errorf("rendered stack output should contain actual tab byte, got:\n%s", res)
	}
}

func TestParseTemplateFilePreprocessesDirectives(t *testing.T) {
	dir := t.TempDir()
	layoutPath := filepath.Join(dir, "layout.gbr.html")
	layout := `<nav>@auth<span>{{ .UserName }}</span>@endauth@guest<a href="/login">Login</a>@endguest</nav>@stack('js')`
	if err := os.WriteFile(layoutPath, []byte(layout), 0644); err != nil {
		t.Fatalf("write layout: %v", err)
	}

	tmpl, err := parseTemplateFile(embed.FS{}, layoutPath, false)
	if err != nil {
		t.Fatalf("parseTemplateFile failed: %v", err)
	}

	var authOut strings.Builder
	if err := tmpl.Execute(&authOut, map[string]any{
		"LoggedIn": true,
		"UserName": "Admin",
		"__stacks": &templateStack{items: map[string]string{}},
	}); err != nil {
		t.Fatalf("execute auth layout: %v", err)
	}
	gotAuth := authOut.String()
	if strings.Contains(gotAuth, "@auth") || strings.Contains(gotAuth, "@guest") || !strings.Contains(gotAuth, "<span>Admin</span>") || strings.Contains(gotAuth, "/login") {
		t.Fatalf("unexpected auth layout output: %q", gotAuth)
	}

	var guestOut strings.Builder
	if err := tmpl.Execute(&guestOut, map[string]any{
		"LoggedIn": false,
		"__stacks": &templateStack{items: map[string]string{}},
	}); err != nil {
		t.Fatalf("execute guest layout: %v", err)
	}
	gotGuest := guestOut.String()
	if strings.Contains(gotGuest, "@auth") || strings.Contains(gotGuest, "@guest") || !strings.Contains(gotGuest, "/login") {
		t.Fatalf("unexpected guest layout output: %q", gotGuest)
	}
}
