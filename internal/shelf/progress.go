package shelf

import (
	"bytes"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// Progress is local to one command stream. Keep the CLI output unchanged,
// including carriage returns and escape codes used to repaint a terminal.
type progressWriter struct {
	dst    io.Writer
	report func(int)
	last   int
	line   []byte
}

func trackProgress(dst io.Writer, report func(int)) io.Writer {
	if report == nil {
		return dst
	}
	return &progressWriter{dst: dst, report: report, last: -1}
}

func (w *progressWriter) Write(p []byte) (int, error) {
	n, err := w.dst.Write(p)
	p = p[:n]
	for len(p) > 0 {
		i := bytes.IndexAny(p, "\r\n\b")
		end := i >= 0
		if !end {
			i = len(p)
		}
		// Bound memory even for a single huge JSON line or a long build log.
		const maxLine = 2048
		chunk := p[:i]
		if len(chunk) >= maxLine {
			w.line = w.line[:0]
			chunk = chunk[len(chunk)-maxLine:]
		}
		if skip := len(w.line) + len(chunk) - maxLine; skip > 0 {
			w.line = w.line[:copy(w.line, w.line[skip:])]
		}
		w.line = append(w.line, chunk...)
		if bytes.ContainsAny(w.line, "%/％") || bytes.Contains(w.line, []byte(" of ")) {
			if value, ok := readProgress(string(w.line), end); ok && value != w.last {
				w.report(value)
				w.last = value
			}
		}
		if !end {
			break
		}
		p = p[i+1:]
		w.line = w.line[:0]
	}
	return n, err
}

const decimal = `([0-9]{1,15}(?:[.,][0-9]+)?)`
const unit = `([kmgt]?i?b)`

var (
	terminalControl = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
	percentPattern  = regexp.MustCompile(`(?:^|[^0-9A-Za-z_.,/+-])` + decimal + `\s*[%％]`)
	bytePattern     = regexp.MustCompile(`(?i)(?:^|[^0-9.,])` + decimal + `\s*` + unit + `?\s*(?:/| of )\s*` + decimal + `\s*` + unit + `\b`)
	// Cargo, mise, and package installers often show bracketed item counts.
	countPattern = regexp.MustCompile(`(?i)(?:^\s*|[\[(]|(?:progress|building|downloading|installing|updating|fetching|packages|[█░▓])\s*:?\s+)([0-9]{1,12})\s*(?:/| of )\s*([0-9]{1,12})(?:[\])\s]|$)`)
)

func scaledNumber(text, unitName string) float64 {
	n, _ := strconv.ParseFloat(strings.ReplaceAll(text, ",", "."), 64)
	if unitName == "" {
		return n
	}
	u := strings.ToLower(unitName)
	base := 1000.0
	if strings.Contains(u, "i") {
		base = 1024
	}
	for i := strings.IndexByte("kmgt", u[0]); i >= 0; i-- {
		n *= base
	}
	return n
}

func readProgress(line string, complete bool) (int, bool) {
	if strings.IndexByte(line, '\x1b') >= 0 {
		line = terminalControl.ReplaceAllString(line, "")
	}
	if matches := percentPattern.FindAllStringSubmatch(line, -1); len(matches) > 0 {
		n := scaledNumber(matches[len(matches)-1][1], "")
		if n <= 100 {
			return int(n), true
		}
	}
	var done, total float64
	if m := bytePattern.FindStringSubmatch(line); m != nil {
		if m[2] == "" {
			m[2] = m[4]
		}
		done, total = scaledNumber(m[1], m[2]), scaledNumber(m[3], m[4])
	} else if m := countPattern.FindStringSubmatch(line); m != nil {
		// A write may end halfway through a denominator ("1/1" + "00").
		if !complete && strings.HasSuffix(line, m[2]) {
			return 0, false
		}
		done, total = scaledNumber(m[1], ""), scaledNumber(m[2], "")
	}
	if total <= 0 || done > total {
		return 0, false
	}
	return int(done * 100 / total), true
}
