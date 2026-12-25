package main

import "bytes"

// stripMarkdownCode removes fenced code blocks and inline code spans from
// Markdown source. Fence lines and fenced content are replaced by blank
// lines while every original newline is kept, so link scanning does not match
// examples without changing line numbering.
func stripMarkdownCode(src []byte) []byte {
	var out bytes.Buffer
	inFence := false
	var fenceByte byte
	fenceLen := 0
	for i := 0; i < len(src); {
		j := bytes.IndexByte(src[i:], '\n')
		var line []byte
		hadNewline := false
		if j < 0 {
			line = src[i:]
			i = len(src)
		} else {
			line = src[i : i+j]
			i += j + 1
			hadNewline = true
		}

		blank := false
		switch {
		case inFence:
			blank = true
			if isFenceClose(line, fenceByte, fenceLen) {
				inFence = false
			}
		default:
			if ch, n, ok := fenceOpen(line); ok {
				inFence = true
				fenceByte = ch
				fenceLen = n
				blank = true
			}
		}
		if !blank {
			out.Write(stripInlineCode(line))
		}
		if hadNewline {
			out.WriteByte('\n')
		}
	}
	return out.Bytes()
}

// fenceOpen reports whether line opens a fenced code block: optional leading
// spaces/tabs followed by at least three identical backticks or tildes. The
// info string after the fence run is unrestricted.
func fenceOpen(line []byte) (byte, int, bool) {
	k := 0
	for k < len(line) && (line[k] == ' ' || line[k] == '\t') {
		k++
	}
	if k >= len(line) {
		return 0, 0, false
	}
	ch := line[k]
	if ch != '`' && ch != '~' {
		return 0, 0, false
	}
	n := 0
	for k < len(line) && line[k] == ch {
		k++
		n++
	}
	if n < 3 {
		return 0, 0, false
	}
	return ch, n, true
}

// isFenceClose reports whether line closes a fence: optional indentation,
// the same fence character in a run at least as long as the opening run, and
// only whitespace (including CR) afterwards.
func isFenceClose(line []byte, ch byte, openLen int) bool {
	k := 0
	for k < len(line) && (line[k] == ' ' || line[k] == '\t') {
		k++
	}
	if k >= len(line) || line[k] != ch {
		return false
	}
	n := 0
	for k < len(line) && line[k] == ch {
		k++
		n++
	}
	if n < openLen {
		return false
	}
	for ; k < len(line); k++ {
		if line[k] != ' ' && line[k] != '\t' && line[k] != '\r' {
			return false
		}
	}
	return true
}

// stripInlineCode removes paired backtick spans on a single line. A run of n
// backticks opens a span that closes only at a maximal run of exactly n
// backticks; the opener, content and closer are removed. Unpaired runs are
// left as literal text.
func stripInlineCode(line []byte) []byte {
	var out bytes.Buffer
	i := 0
	for i < len(line) {
		if line[i] != '`' {
			out.WriteByte(line[i])
			i++
			continue
		}
		j := i
		for j < len(line) && line[j] == '`' {
			j++
		}
		n := j - i
		closeAt := findBacktickRun(line, j, n)
		if closeAt < 0 {
			out.Write(line[i:j])
			i = j
			continue
		}
		// Remove the whole span, including its content.
		i = closeAt + n
	}
	return out.Bytes()
}

// findBacktickRun returns the start of the next maximal backtick run of
// exactly n backticks at or after from, or -1 if none exists.
func findBacktickRun(b []byte, from, n int) int {
	for i := from; i < len(b); {
		if b[i] != '`' {
			i++
			continue
		}
		j := i
		for j < len(b) && b[j] == '`' {
			j++
		}
		if j-i == n {
			return i
		}
		i = j
	}
	return -1
}
