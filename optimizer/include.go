package optimizer

import (
	"Tokype/ast"
	"Tokype/lexer"
	"Tokype/parser"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var includeRoots []string

func SetIncludeRoots(roots []string) {
	includeRoots = roots
}

var builtinNamespaces = map[string]bool{
	"math": true, "strings": true, "os": true, "file": true,
	"time": true, "random": true, "crypto": true,
	"conv": true,
}

var visitedFiles = make(map[string]bool)

func resolveIncludePath(name, fromDir string) string {
	candidates := []string{fromDir}
	candidates = append(candidates, includeRoots...)

	for _, root := range candidates {
		var p string
		if filepath.IsAbs(name) {
			p = name
		} else {
			p = filepath.Join(root, name)
		}
		if _, err := os.Stat(p); err == nil {
			abs, _ := filepath.Abs(p)
			return abs
		}
	}
	return ""
}

func (o *Optimizer) resolveIncludes(program *ast.Program, baseDir string) *ast.Program {
	newStatements := []ast.Node{}

	for _, stmt := range program.Statements {
		inc, ok := stmt.(*ast.IncludeStatement)
		if !ok {
			newStatements = append(newStatements, stmt)
			continue
		}

		newStatements = append(newStatements, inc)

		if !strings.HasSuffix(inc.Path, ".tp") {
			libName := inc.Path

			if builtinNamespaces[libName] {
				newStatements = append(newStatements, inc)
				continue
			}

			ns := inc.Namespace
			if ns == "" {
				ns = libName
			}
			entry := filepath.Join(libName, libName+".tp")
			fullPath := resolveIncludePath(entry, baseDir)
			if fullPath == "" {
				fmt.Printf("Error: library '%s' not found (no %s in include paths)\n", libName, entry)
				continue
			}
			o.loadIncludedFile(fullPath, ns, &newStatements)
			continue
		}
		fullPath := resolveIncludePath(inc.Path, baseDir)
		if fullPath == "" {
			fmt.Printf("Error: cannot include %s: file not found\n", inc.Path)
			continue
		}
		o.loadIncludedFile(fullPath, inc.Namespace, &newStatements)
	}

	program.Statements = newStatements
	return program
}

func (o *Optimizer) loadIncludedFile(fullPath, namespace string, out *[]ast.Node) {
	if visitedFiles[fullPath] {
		return
	}
	visitedFiles[fullPath] = true

	content, err := os.ReadFile(fullPath)
	if err != nil {
		fmt.Printf("Error: cannot include %s: %v\n", fullPath, err)
		return
	}

	l := lexer.NewLexer(string(content))
	p := parser.NewParser(l)
	includedProg := p.ParseProgram()

	if len(p.Errors()) > 0 {
		fmt.Printf("Parse errors in %s:\n", fullPath)
		for _, e := range p.Errors() {
			fmt.Println("  " + e)
		}
		return
	}

	includedProg = o.resolveIncludes(includedProg, filepath.Dir(fullPath))

	if namespace != "" {
		prefixFunctions(includedProg, namespace)
	}

	*out = append(*out, includedProg.Statements...)
}

func prefixFunctions(program *ast.Program, namespace string) {
	for _, stmt := range program.Statements {
		switch s := stmt.(type) {
		case *ast.FunctionStatement:
			if s.Name != nil {
				s.Name.Value = namespace + "_" + s.Name.Value
			}
		case *ast.AssignStatement:
			if s.Name != nil {
				s.Name.Value = namespace + "_" + s.Name.Value
			}
		}
	}
}
