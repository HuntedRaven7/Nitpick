// Package diffx turns a unified diff into line-addressable review units.
package diffx

import (
	"bufio"
	"strconv"
	"strings"
)

// LineKind marks how a line appears in the diff.
type LineKind uint8

const (
	Context LineKind = iota
	Added
	Deleted
)

// DiffLine is a single line of a hunk. NewNo is zero for deleted lines,
// OldNo is zero for added lines.
type DiffLine struct {
	Kind    LineKind
	OldNo   int
	NewNo   int
	Content string
}

// Anchorable reports whether a review comment can be pinned to this line.
// Deleted lines have no position in the new file.
func (l DiffLine) Anchorable() bool { return l.Kind != Deleted }

// Hunk is one @@ block of a file diff.
type Hunk struct {
	Header string
	Lines  []DiffLine
}

// FileDiff is one changed file.
type FileDiff struct {
	Path   string
	Hunks  []Hunk
	Binary bool
}

// Diff is the parsed result.
type Diff struct {
	Files []FileDiff
}

// Stats summarizes the size of a parsed diff.
type Stats struct {
	Files     int
	Additions int
	Deletions int
}

// Stats counts changed files, added lines and deleted lines in the diff.
// Binary files count toward Files but contribute no added or deleted lines.
func (d Diff) Stats() Stats {
	var s Stats
	s.Files = len(d.Files)
	for _, f := range d.Files {
		for _, h := range f.Hunks {
			for _, l := range h.Lines {
				switch l.Kind {
				case Added:
					s.Additions++
				case Deleted:
					s.Deletions++
				}
			}
		}
	}
	return s
}

// Parse reads a `git diff --no-color` stream. Malformed or unrelated lines
// are ignored so a partial diff still yields usable files.
func Parse(raw string) Diff {
	var d Diff
	var f *FileDiff
	var h *Hunk
	var oldNo, newNo int

	flush := func() {
		if f == nil {
			return
		}
		if h != nil {
			f.Hunks = append(f.Hunks, *h)
			h = nil
		}
		d.Files = append(d.Files, *f)
		f = nil
	}

	s := bufio.NewScanner(strings.NewReader(raw))
	s.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for s.Scan() {
		line := s.Text()
		switch {
		case strings.HasPrefix(line, "diff --git "):
			flush()
			path := newPathFromGitHeader(line)
			f = &FileDiff{Path: path}
		case strings.HasPrefix(line, "Binary files ") || strings.HasPrefix(line, "GIT binary patch"):
			if f != nil {
				f.Binary = true
			}
		case strings.HasPrefix(line, "+++ "):
			if f != nil {
				if p := stripPrefixedPath(line[4:], "b/"); p != "" && p != "/dev/null" {
					f.Path = p
				}
			}
		case strings.HasPrefix(line, "--- "):
			if f != nil && f.Path == "" {
				if p := stripPrefixedPath(line[4:], "a/"); p != "/dev/null" {
					f.Path = p
				}
			}
		case strings.HasPrefix(line, "@@"):
			if f == nil {
				f = &FileDiff{}
			}
			if h != nil {
				f.Hunks = append(f.Hunks, *h)
			}
			oldNo, newNo = hunkStarts(line)
			h = &Hunk{Header: line}
		case h != nil:
			if strings.HasPrefix(line, "\\") {
				continue
			}
			if line == "" {
				continue
			}
			dl := DiffLine{Content: line[1:]}
			switch line[0] {
			case ' ':
				dl.Kind, dl.OldNo, dl.NewNo = Context, oldNo, newNo
				oldNo++
				newNo++
			case '+':
				dl.Kind, dl.NewNo = Added, newNo
				newNo++
			case '-':
				dl.Kind, dl.OldNo = Deleted, oldNo
				oldNo++
			default:
				continue
			}
			h.Lines = append(h.Lines, dl)
		}
	}
	flush()
	return d
}

// Snippet returns the commented line with up to `pad` neighbours from the
// same hunk, so a delivered prompt carries context without the whole diff.
func (d Diff) Snippet(file string, line int, pad int) []DiffLine {
	for _, f := range d.Files {
		if f.Path != file {
			continue
		}
		for _, h := range f.Hunks {
			for i, l := range h.Lines {
				if l.NewNo != line || !l.Anchorable() {
					continue
				}
				lo := i - pad
				if lo < 0 {
					lo = 0
				}
				hi := i + pad + 1
				if hi > len(h.Lines) {
					hi = len(h.Lines)
				}
				return h.Lines[lo:hi]
			}
		}
	}
	return nil
}

// SnippetRange returns the changed lines covered by an inclusive line range,
// with up to `pad` lines of context on each side. Deleted lines inside the
// covered hunk span are kept so the prompt shows the replacement context.
func (d Diff) SnippetRange(file string, start, end, pad int) []DiffLine {
	if end < start {
		start, end = end, start
	}
	low, high := start-pad, end+pad
	if low < 1 {
		low = 1
	}
	for _, f := range d.Files {
		if f.Path != file {
			continue
		}
		var out []DiffLine
		for _, h := range f.Hunks {
			lo, hi := -1, -1
			for i, l := range h.Lines {
				if l.Anchorable() && l.NewNo >= low && l.NewNo <= high {
					if lo < 0 {
						lo = i
					}
					hi = i
				}
			}
			if lo >= 0 {
				out = append(out, h.Lines[lo:hi+1]...)
			}
		}
		return out
	}
	return nil
}

func hunkStarts(header string) (oldNo, newNo int) {
	fields := strings.Fields(header)
	if len(fields) < 3 {
		return 0, 0
	}
	if strings.HasPrefix(fields[1], "-") {
		parseStartNumber(fields[1][1:], &oldNo)
	}
	if strings.HasPrefix(fields[2], "+") {
		parseStartNumber(fields[2][1:], &newNo)
	}
	return oldNo, newNo
}

func parseStartNumber(s string, n *int) {
	if i := strings.IndexByte(s, ','); i >= 0 {
		s = s[:i]
	}
	v := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return
		}
		v = v*10 + int(c-'0')
	}
	*n = v
}

func decodeGitPath(s string) string {
	if i := strings.IndexByte(s, '\t'); i >= 0 {
		s = s[:i]
	}
	if strings.HasPrefix(s, `"`) {
		if p, err := strconv.Unquote(s); err == nil {
			return p
		}
	}
	return s
}

func stripPrefixedPath(s, prefix string) string {
	return strings.TrimPrefix(decodeGitPath(s), prefix)
}

func quotedEnd(s string) int {
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return len(s)
}

func newPathFromGitHeader(line string) string {
	rest := strings.TrimPrefix(line, "diff --git ")
	if strings.HasPrefix(rest, `"`) {
		rest = strings.TrimLeft(rest[quotedEnd(rest):], " ")
	} else {
		i := strings.Index(rest, " b/")
		if i < 0 {
			return ""
		}
		rest = rest[i+3:]
	}
	return strings.TrimPrefix(decodeGitPath(rest), "b/")
}
