package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// sentences collects the errors that a file of the engine can make, each in
// both languages: osError{"en", "ko"} and errors.New(msg("en", "ko")). With
// all it takes every message.
func sentences(t *testing.T, file string, all bool) []words {
	t.Helper()
	tree, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var found []words
	add := func(args []ast.Expr) {
		if len(args) != 2 {
			return
		}
		var text [2]string
		for i, arg := range args {
			v, ok := arg.(*ast.BasicLit)
			if !ok {
				return
			}
			text[i], _ = strconv.Unquote(v.Value)
		}
		found = append(found, words{text[0], text[1]})
	}
	named := func(e ast.Expr, name string) bool {
		id, ok := e.(*ast.Ident)
		return ok && id.Name == name
	}
	ast.Inspect(tree, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CompositeLit:
			if named(n.Type, "osError") {
				add(n.Elts)
			}
		case *ast.CallExpr:
			if all && named(n.Fun, "msg") {
				add(n.Args)
			}
			if f, ok := n.Fun.(*ast.SelectorExpr); ok && (f.Sel.Name == "New" || f.Sel.Name == "Errorf" || f.Sel.Name == "emit") {
				for _, arg := range n.Args {
					if call, ok := arg.(*ast.CallExpr); ok && named(call.Fun, "msg") {
						add(call.Args)
					}
				}
			}
		}
		return true
	})
	return found
}

// The engine sends sentences, not codes. If it changes one, the window can
// only repeat its words. This test names the sentence.
func TestEngineSaysTheSame(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	said := map[words]bool{}
	for _, file := range files {
		if !strings.HasSuffix(file, "_test.go") {
			for _, w := range sentences(t, file, true) {
				said[w] = true
			}
		}
	}
	if len(said) < 100 {
		t.Fatalf("only %d messages found in %d files", len(said), len(files))
	}
	for _, r := range reasons {
		for _, w := range r.engine {
			if !said[w] {
				t.Errorf("no file of the engine says %q with %q", w.en, w.ko)
			}
			for _, sentence := range []string{w.en, w.ko} {
				if e, ok := event("@zrelay\terror\t" + sentence); !ok || explained[e.detail] == nil {
					t.Errorf("%q does not survive the way to the window", sentence)
				}
			}
		}
	}
}

// These files make every error of a connection for All apps. The window
// explains each of them.
func TestWindowExplainsTheEngine(t *testing.T) {
	elsewhere := map[string]string{
		"The saved phone was kept. Choose Retry to replace it.":                       "Mac menu",
		"The network helper stopped. Choose Retry.":                                   "Mac menu",
		"Phone approval or connection lost. Check Wi-Fi and allow this Mac again.":    "Mac menu",
		"Update zRelay on the phone to approve this Mac securely.":                    "Mac menu",
		"Code expired, already used or incorrect. Show a new code on the phone.":      "six-digit code of the Mac menu",
		"Too many code requests. Try again in one minute.":                            "six-digit code of the Mac menu",
		"Could not set temporary DNS. Turn on systemd-resolved and check other VPNs.": "Linux",
	}
	for _, file := range []string{"ui.go", "tunnel.go", "helper_session.go", "manual_approval.go", "short_code.go"} {
		for _, w := range sentences(t, filepath.Join("..", "..", file), false) {
			if explained[w.en] == nil && elsewhere[w.en] == "" {
				t.Errorf("%s: the window cannot explain %q", file, w.en)
			}
		}
	}
}

// The guide names each state and button as the window does.
func TestGuideUsesTheSameWords(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "CONNECT.md"))
	if err != nil {
		t.Fatal(err)
	}
	for l, anchor := range map[locale]string{"en": `<a id="windows-app"></a>`, "ko": `<a id="windows-app-ko"></a>`} {
		words := map[string]bool{}
		for _, e := range examples(l) {
			v := e.session.view(l, e.now)
			words[v.title] = true
			for _, b := range v.buttons {
				label, _, _ := strings.Cut(b.label, "(&")
				words[shown(label)] = true
			}
		}
		_, part, _ := strings.Cut(strings.ReplaceAll(string(b), "\r\n", "\n"), anchor)
		_, table, ok := strings.Cut(part, "|---|---|\n")
		table, _, _ = strings.Cut(table, "\n\n")
		if rows := strings.Split(table, "\n"); !ok || len(rows) < 5 {
			t.Fatalf("%s: the guide has %d states", l, len(rows))
		}
		for _, row := range strings.Split(table, "\n") {
			state := strings.Split(row, "|")[1]
			for i, bold := range strings.Split(state, "**") {
				if i%2 == 1 && !words[bold] {
					t.Errorf("%s: the window has no state %q", l, bold)
				}
			}
		}
		for _, button := range []string{l.text("Retry", "다시 시도"), l.text("Pair another phone", "다른 휴대폰 등록"), l.text("Disconnect", "연결 해제"), l.text("Quit zRelay", "zRelay 종료")} {
			if !words[button] || !strings.Contains(part, "**"+button+"**") {
				t.Errorf("%s: %q is not a button in both places", l, button)
			}
		}
	}
}
