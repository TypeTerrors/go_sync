//go:build ignore

// Enumerate commands and dispatch rules from source without executing GoSync
// or requiring the host to support either native UI. See controls.py.
package main

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type inventory map[string][]string

func (d inventory) add(section, value string) {
	if section == "" || value == "" {
		return
	}
	if value == " " {
		value = "space"
	}
	if !slices.Contains(d[section], value) {
		d[section] = append(d[section], value)
	}
}

func literal(x ast.Expr) string {
	if s, ok := x.(*ast.BasicLit); ok && s.Kind == token.STRING {
		value, _ := strconv.Unquote(s.Value)
		return value
	}
	return ""
}

func expression(x ast.Expr) string {
	if x == nil {
		return ""
	}
	var b bytes.Buffer
	if err := format.Node(&b, token.NewFileSet(), x); err != nil {
		panic(err)
	}
	return b.String()
}

func scope(pkg, file, fn, expr string) string {
	switch pkg {
	case "tui", "cascade":
		switch expr {
		case "key", "k", "key.String()", "msg.String()", "k.String()":
			if file == "setup.go" {
				return "cascade/setup"
			}
			if file == "wizard.go" {
				return "cascade/wizard"
			}
			if fn != "step" {
				return pkg + "/" + fn
			}
		}
	case "server":
		switch expr {
		case "os.Args[1]":
			return "cli"
		case "s":
			if fn == "helpRequested" {
				return "cli/help"
			}
		case "action", "args[0]", "req.Action", "o.action", "rest":
			switch fn {
			case "runArgs":
				return "cli/desktop"
			case "trustCommand":
				return "cli/trust"
			case "sessionCommand":
				return "cli/session"
			case "destinationsCommand":
				return "cli/destinations"
			case "peerArgs":
				return "cli/peer"
			case "parseAdmin":
				return "cli/admin"
			case "parseDownloadOptions", "downloadsCommand":
				return "cli/downloads"
			case "launchMode":
				return "cli/mode"
			}
		}
	case "ui":
		if expr == "action" || fn == "dashboardAction" && expr == "s" {
			return "desktop/actions"
		}
	}
	return ""
}

func (d inventory) inspect(src string) {
	f, err := parser.ParseFile(token.NewFileSet(), src, nil, 0)
	if err != nil {
		panic(err)
	}
	file, pkg := filepath.Base(src), f.Name.Name
	// The server source declares package main.
	if pkg == "main" {
		pkg = "server"
	}
	for _, decl := range f.Decls {
		if file == "wizard.go" && pkg == "cascade" {
			if values, ok := decl.(*ast.GenDecl); ok && values.Tok == token.CONST {
				for _, spec := range values.Specs {
					for _, x := range spec.(*ast.ValueSpec).Values {
						d.add("cascade/welcome", literal(x))
					}
				}
			}
		}
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		fn := fd.Name.Name
		group := func(x ast.Expr) string { return scope(pkg, file, fn, expression(x)) }
		flagSets := map[string]bool{"flag": true}
		ast.Inspect(fd.Body, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.SwitchStmt:
				g := group(n.Tag)
				if g != "" {
					for _, stmt := range n.Body.List {
						for _, x := range stmt.(*ast.CaseClause).List {
							d.add(g, literal(x))
						}
					}
				}
			case *ast.BinaryExpr:
				if n.Op == token.EQL || n.Op == token.NEQ {
					if v := literal(n.Y); v != "" {
						d.add(group(n.X), v)
					}
					if v := literal(n.X); v != "" {
						d.add(group(n.Y), v)
					}
				}
			case *ast.AssignStmt:
				if pkg == "server" && len(n.Lhs) == 1 && len(n.Rhs) == 1 {
					if call, ok := n.Rhs[0].(*ast.CallExpr); ok && expression(call.Fun) == "flag.NewFlagSet" {
						flagSets[expression(n.Lhs[0])] = true
					}
				}
				if pkg == "ui" && fn == "editDestination" && len(n.Lhs) == 1 && expression(n.Lhs[0]) == "visibility" {
					d.add("desktop/choices", literal(n.Rhs[0]))
				}
			case *ast.CompositeLit:
				if pkg == "ui" && (fn == "newPeer" || fn == "destinations" || fn == "editDestination") && expression(n.Type) == "[]string" {
					for _, e := range n.Elts {
						v := literal(e)
						if r, _ := utf8.DecodeRuneInString(v); unicode.IsUpper(r) {
							d.add("desktop/choices", v)
						}
					}
				}
			case *ast.CallExpr:
				sel, ok := n.Fun.(*ast.SelectorExpr)
				if !ok || len(n.Args) == 0 {
					return true
				}
				method := sel.Sel.Name
				if pkg == "ui" {
					if strings.HasPrefix(method, "AddMenuItem") || strings.HasPrefix(method, "AddSubMenuItem") {
						d.add("desktop/tray", literal(n.Args[0]))
					}
					if method == "CutPrefix" && len(n.Args) == 2 && expression(n.Args[0]) == "action" {
						d.add("desktop/actions", strings.TrimSuffix(literal(n.Args[1]), ":"))
					}
				}
				if pkg == "server" && flagSets[expression(sel.X)] {
					i := 0
					if strings.HasSuffix(method, "Var") {
						i = 1
					}
					switch strings.TrimSuffix(method, "Var") {
					case "", "Bool", "String", "Duration", "Int", "Int64", "Uint", "Uint64", "Func", "Float64":
						if i < len(n.Args) {
							d.add("cli/flags", literal(n.Args[i]))
						}
					}
				}
			}
			return true
		})
	}
}

func main() {
	d := inventory{}
	for _, dir := range []string{"cmd/server", "cmd/tray", "internal/cascade", "internal/tui", "internal/desktop/ui"} {
		files, err := filepath.Glob(dir + "/*.go")
		if err != nil || len(files) == 0 {
			panic("run from the repository root")
		}
		for _, f := range files {
			if !strings.HasSuffix(f, "_test.go") {
				d.inspect(f)
			}
		}
	}
	for _, items := range d {
		slices.Sort(items)
	}
	if err := json.NewEncoder(os.Stdout).Encode(d); err != nil {
		panic(err)
	}
}
