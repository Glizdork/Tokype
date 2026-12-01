package diagnostic

import (
	"fmt"
	"io"
	"sort"
)

type Severity int

const (
	Error Severity = iota
	Warning
)

func (s Severity) String() string {
	if s == Warning {
		return "warning"
	}
	return "error"
}

type Diagnostic struct {
	File     string
	Line     int
	Column   int
	Severity Severity
	Message  string
}

func (d Diagnostic) String() string {
	loc := ""
	if d.File != "" {
		loc = d.File + ":"
	}
	if d.Line > 0 {
		loc += fmt.Sprintf("%d:", d.Line)
		if d.Column > 0 {
			loc += fmt.Sprintf("%d:", d.Column)
		}
	}
	if loc != "" {
		loc += " "
	}
	return fmt.Sprintf("%s%s: %s", loc, d.Severity, d.Message)
}

type List struct {
	Items []Diagnostic
}

func (l *List) Add(d Diagnostic) { l.Items = append(l.Items, d) }

func (l *List) Error(file string, line, col int, format string, args ...interface{}) {
	l.Items = append(l.Items, Diagnostic{
		File: file, Line: line, Column: col, Severity: Error,
		Message: fmt.Sprintf(format, args...),
	})
}

func (l *List) HasErrors() bool {
	for _, d := range l.Items {
		if d.Severity == Error {
			return true
		}
	}
	return false
}

func (l *List) Sort() {
	sort.SliceStable(l.Items, func(i, j int) bool {
		if l.Items[i].Line != l.Items[j].Line {
			return l.Items[i].Line < l.Items[j].Line
		}
		return l.Items[i].Column < l.Items[j].Column
	})
}

func (l *List) Print(w io.Writer) {
	for _, d := range l.Items {
		fmt.Fprintln(w, d.String())
	}
}
