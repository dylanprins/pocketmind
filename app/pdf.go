package main

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
)

// Reading the text out of a PDF, with nothing but Go's own library. It handles what almost every
// PDF made by a program uses: compressed streams, object streams, and fonts with a table that says
// which characters their codes stand for. A scan (pictures of pages) has no text to read.

type pdfRef int
type pdfName string
type pdfDict map[string]any
type pdfObj struct {
	val    any
	stream []byte // raw (still compressed) stream, when there is one
}

type pdfDoc struct {
	objs map[int]*pdfObj
}

// ---- a small parser for PDF values ----

type pdfParser struct {
	b     []byte
	i     int
	depth int // how deep in nested lists and dictionaries; a damaged or hostile file may nest without end
}

func isPDFSpace(c byte) bool {
	return c == ' ' || c == '\n' || c == '\r' || c == '\t' || c == '\f' || c == 0
}
func isPDFDelim(c byte) bool { return strings.IndexByte("()<>[]{}/%", c) >= 0 }

func (p *pdfParser) skip() {
	for p.i < len(p.b) {
		c := p.b[p.i]
		if isPDFSpace(c) {
			p.i++
		} else if c == '%' {
			for p.i < len(p.b) && p.b[p.i] != '\n' && p.b[p.i] != '\r' {
				p.i++
			}
		} else {
			return
		}
	}
}

func (p *pdfParser) token() string {
	s := p.i
	for p.i < len(p.b) && !isPDFSpace(p.b[p.i]) && !isPDFDelim(p.b[p.i]) {
		p.i++
	}
	return string(p.b[s:p.i])
}

// value parses one value; a bare word that is not a value (an operator) comes back as pdfOp.
type pdfOp string

func (p *pdfParser) value() any {
	if p.depth++; p.depth > 100 {
		p.i = len(p.b)
	}
	defer func() { p.depth-- }()
	p.skip()
	if p.i >= len(p.b) {
		return nil
	}
	c := p.b[p.i]
	switch {
	case c == '/':
		p.i++
		n := p.token()
		// #xx escapes in names
		if strings.Contains(n, "#") {
			n = nameHexRe.ReplaceAllStringFunc(n, func(h string) string {
				v, _ := strconv.ParseUint(h[1:], 16, 8)
				return string(rune(v))
			})
		}
		return pdfName(n)
	case c == '(':
		return p.literal()
	case c == '<' && p.i+1 < len(p.b) && p.b[p.i+1] == '<':
		p.i += 2
		d := pdfDict{}
		for {
			p.skip()
			if p.i >= len(p.b) {
				return d
			}
			if p.b[p.i] == '>' {
				p.i += 2
				return d
			}
			k := p.value()
			name, ok := k.(pdfName)
			if !ok {
				if k == nil {
					return d
				}
				continue
			}
			d[string(name)] = p.value()
		}
	case c == '<':
		p.i++
		s := p.i
		for p.i < len(p.b) && p.b[p.i] != '>' {
			p.i++
		}
		h := notHexRe.ReplaceAllString(string(p.b[s:min(p.i, len(p.b))]), "")
		p.i++
		if len(h)%2 == 1 {
			h += "0"
		}
		out := make([]byte, len(h)/2)
		for k := 0; k < len(out); k++ {
			v, _ := strconv.ParseUint(h[2*k:2*k+2], 16, 8)
			out[k] = byte(v)
		}
		return out
	case c == '[':
		p.i++
		var a []any
		for {
			p.skip()
			if p.i >= len(p.b) {
				return a
			}
			if p.b[p.i] == ']' {
				p.i++
				return a
			}
			v := p.value()
			if v == nil && p.i >= len(p.b) {
				return a
			}
			a = append(a, v)
		}
	case c == ']' || c == '>' || c == ')' || c == '{' || c == '}':
		p.i++
		return pdfOp(string(c))
	}
	t := p.token()
	if t == "" {
		p.i++
		return pdfOp("")
	}
	if f, err := strconv.ParseFloat(t, 64); err == nil {
		// "12 0 R" is a reference
		save := p.i
		p.skip()
		g := p.token()
		if _, err := strconv.Atoi(g); err == nil && f == float64(int(f)) {
			p.skip()
			if p.i < len(p.b) && p.b[p.i] == 'R' && (p.i+1 == len(p.b) || isPDFSpace(p.b[p.i+1]) || isPDFDelim(p.b[p.i+1])) {
				p.i++
				return pdfRef(int(f))
			}
		}
		p.i = save
		return f
	}
	switch t {
	case "true":
		return true
	case "false":
		return false
	case "null":
		return nil
	}
	return pdfOp(t)
}

func (p *pdfParser) literal() []byte {
	p.i++ // (
	depth := 1
	var out []byte
	for p.i < len(p.b) {
		c := p.b[p.i]
		p.i++
		switch c {
		case '\\':
			if p.i >= len(p.b) {
				return out
			}
			e := p.b[p.i]
			p.i++
			switch e {
			case 'n':
				out = append(out, '\n')
			case 'r':
				out = append(out, '\r')
			case 't':
				out = append(out, '\t')
			case 'b':
				out = append(out, '\b')
			case 'f':
				out = append(out, '\f')
			case '\r':
				if p.i < len(p.b) && p.b[p.i] == '\n' {
					p.i++
				}
			case '\n':
			default:
				if e >= '0' && e <= '7' {
					v := int(e - '0')
					for k := 0; k < 2 && p.i < len(p.b) && p.b[p.i] >= '0' && p.b[p.i] <= '7'; k++ {
						v = v*8 + int(p.b[p.i]-'0')
						p.i++
					}
					out = append(out, byte(v))
				} else {
					out = append(out, e)
				}
			}
		case '(':
			depth++
			out = append(out, c)
		case ')':
			depth--
			if depth == 0 {
				return out
			}
			out = append(out, c)
		default:
			out = append(out, c)
		}
	}
	return out
}

// ---- reading the file ----

var (
	nameHexRe = regexp.MustCompile(`#[0-9A-Fa-f]{2}`)
	notHexRe  = regexp.MustCompile(`[^0-9A-Fa-f]`)
)

var pdfObjRe = regexp.MustCompile(`(?m)(\d+)\s+(\d+)\s+obj\b`)

func parsePDF(b []byte) (*pdfDoc, error) {
	if !bytes.Contains(b[:min(len(b), 1024)], []byte("%PDF-")) {
		return nil, errors.New("This is not a PDF file.")
	}
	d := &pdfDoc{objs: map[int]*pdfObj{}}
	for _, m := range pdfObjRe.FindAllSubmatchIndex(b, -1) {
		num, _ := strconv.Atoi(string(b[m[2]:m[3]]))
		p := &pdfParser{b: b, i: m[1]}
		o := &pdfObj{val: p.value()}
		p.skip()
		p.i = min(p.i, len(b)) // a file cut off inside a value leaves the position past the end
		if bytes.HasPrefix(b[p.i:], []byte("stream")) {
			s := p.i + 6
			if s < len(b) && b[s] == '\r' {
				s++
			}
			if s < len(b) && b[s] == '\n' {
				s++
			}
			end := -1
			if dict, ok := o.val.(pdfDict); ok {
				if l, ok := dict["Length"].(float64); ok && s+int(l) <= len(b) && int(l) >= 0 {
					e := s + int(l)
					if bytes.HasPrefix(bytes.TrimLeft(b[e:min(len(b), e+20)], "\r\n "), []byte("endstream")) {
						end = e
					}
				}
			}
			if end < 0 {
				if k := bytes.Index(b[s:], []byte("endstream")); k >= 0 {
					end = s + k
				}
			}
			if end >= s {
				o.stream = b[s:end]
			}
		}
		d.objs[num] = o // a later object with the same number replaces an earlier one (updated files)
	}
	if len(d.objs) == 0 {
		return nil, errors.New("This PDF could not be read.")
	}
	// objects packed inside object streams
	for _, o := range d.snapshot() {
		dict, ok := o.val.(pdfDict)
		if !ok || dict["Type"] != pdfName("ObjStm") {
			continue
		}
		data := d.decode(o)
		n, _ := dict["N"].(float64)
		first, _ := dict["First"].(float64)
		if data == nil || first < 0 || int(first) > len(data) {
			continue
		}
		hp := &pdfParser{b: data[:int(first)]}
		type ent struct{ num, off int }
		var ents []ent
		for k := 0; k < int(n); k++ {
			a, ok1 := hp.value().(float64)
			c, ok2 := hp.value().(float64)
			if !ok1 || !ok2 {
				break
			}
			ents = append(ents, ent{int(a), int(c)})
		}
		for _, e := range ents {
			if e.off < 0 || int(first)+e.off >= len(data) {
				continue
			}
			if _, exists := d.objs[e.num]; exists && d.objs[e.num].stream != nil {
				continue
			}
			vp := &pdfParser{b: data, i: int(first) + e.off}
			d.objs[e.num] = &pdfObj{val: vp.value()}
		}
	}
	return d, nil
}

func (d *pdfDoc) snapshot() []*pdfObj {
	var l []*pdfObj
	for _, o := range d.objs {
		l = append(l, o)
	}
	return l
}

// get follows references.
func (d *pdfDoc) get(v any) any {
	for k := 0; k < 20; k++ {
		r, ok := v.(pdfRef)
		if !ok {
			return v
		}
		o := d.objs[int(r)]
		if o == nil {
			return nil
		}
		v = o.val
	}
	return nil
}

func (d *pdfDoc) dict(v any) pdfDict {
	m, _ := d.get(v).(pdfDict)
	return m
}

// decode returns the uncompressed stream of an object (nil when it uses a packing this reader does not know).
func (d *pdfDoc) decode(o *pdfObj) []byte {
	if o == nil || o.stream == nil {
		return nil
	}
	dict, _ := o.val.(pdfDict)
	var filters []any
	switch f := d.get(dict["Filter"]).(type) {
	case pdfName:
		filters = []any{f}
	case []any:
		filters = f
	}
	data := o.stream
	for _, f := range filters {
		switch d.get(f) {
		case pdfName("FlateDecode"), pdfName("Fl"):
			zr, err := zlib.NewReader(bytes.NewReader(data))
			if err != nil {
				return nil
			}
			out, _ := io.ReadAll(io.LimitReader(zr, maxPDFStream)) // a cut-off stream still gives what was read
			zr.Close()
			data = out
		default:
			return nil
		}
	}
	return data
}

func (d *pdfDoc) streamOf(v any) []byte {
	if r, ok := v.(pdfRef); ok {
		return d.decode(d.objs[int(r)])
	}
	return nil
}

// pages in reading order.
func (d *pdfDoc) pages() []pdfDict {
	var out []pdfDict
	seen := map[int]bool{}
	var walk func(v any, depth int)
	walk = func(v any, depth int) {
		if r, ok := v.(pdfRef); ok {
			if seen[int(r)] {
				return
			}
			seen[int(r)] = true
		}
		n := d.dict(v)
		if n == nil || depth > 60 {
			return
		}
		if n["Type"] == pdfName("Page") || (n["Kids"] == nil && n["Contents"] != nil) {
			out = append(out, n)
			return
		}
		kids, _ := d.get(n["Kids"]).([]any)
		for _, k := range kids {
			walk(k, depth+1)
		}
	}
	for _, o := range d.snapshot() {
		if c, ok := o.val.(pdfDict); ok && c["Type"] == pdfName("Catalog") {
			walk(c["Pages"], 0)
		}
	}
	if len(out) == 0 { // no usable page tree: take every page object
		for _, o := range d.snapshot() {
			if c, ok := o.val.(pdfDict); ok && c["Type"] == pdfName("Page") {
				out = append(out, c)
			}
		}
	}
	return out
}

// ---- fonts: which characters the codes in the text stand for ----

type pdfFont struct {
	toUni    map[int]string
	twoByte  bool
	simple   bool // no table: codes are plain characters
	macRoman bool // plain characters in the old Mac encoding
}

// the upper half of the old Mac encoding (codes 128-255)
var macRomanHigh = []rune("ÄÅÇÉÑÖÜáàâäãåçéèêëíìîïñóòôöõúùûü†°¢£§•¶ß®©™´¨≠ÆØ∞±≤≥¥µ∂∑∏π∫ªºΩæø¿¡¬√ƒ≈∆«»…\u00a0ÀÃÕŒœ–—“”‘’÷◊ÿŸ⁄€‹›ﬁﬂ‡·‚„‰ÂÊÁËÈÍÎÏÌÓÔ\uf8ffÒÚÛÙıˆ˜¯˘˙˚¸˝˛ˇ")

var (
	bfcharRe  = regexp.MustCompile(`(?s)beginbfchar(.*?)endbfchar`)
	bfrangeRe = regexp.MustCompile(`(?s)beginbfrange(.*?)endbfrange`)
	hexRe     = regexp.MustCompile(`<([0-9A-Fa-f\s]*)>`)
	csRe      = regexp.MustCompile(`(?s)begincodespacerange\s*<([0-9A-Fa-f]+)>`)
)

func hexBytes(h string) []byte {
	h = strings.Join(strings.Fields(h), "")
	if len(h)%2 == 1 {
		h += "0"
	}
	out := make([]byte, len(h)/2)
	for k := range out {
		v, _ := strconv.ParseUint(h[2*k:2*k+2], 16, 8)
		out[k] = byte(v)
	}
	return out
}

func utf16Text(b []byte) string {
	var u []uint16
	for k := 0; k+1 < len(b); k += 2 {
		u = append(u, uint16(b[k])<<8|uint16(b[k+1]))
	}
	if len(b) == 1 {
		return string(rune(b[0]))
	}
	return string(utf16.Decode(u))
}

func beInt(b []byte) int {
	n := 0
	for _, c := range b {
		n = n<<8 | int(c)
	}
	return n
}

func (d *pdfDoc) font(v any) *pdfFont {
	f := &pdfFont{toUni: map[int]string{}}
	fd := d.dict(v)
	if fd == nil {
		f.simple = true
		return f
	}
	if fd["Subtype"] == pdfName("Type0") {
		f.twoByte = true
	}
	switch e := d.get(fd["Encoding"]).(type) {
	case pdfName:
		f.macRoman = e == "MacRomanEncoding"
	case pdfDict:
		f.macRoman = e["BaseEncoding"] == pdfName("MacRomanEncoding")
	}
	cm := d.streamOf(fd["ToUnicode"])
	if cm == nil {
		f.simple = !f.twoByte
		return f
	}
	if m := csRe.FindSubmatch(cm); m != nil {
		f.twoByte = len(hexBytes(string(m[1]))) >= 2
	}
	for _, blk := range bfcharRe.FindAllSubmatch(cm, -1) {
		hs := hexRe.FindAllSubmatch(blk[1], -1)
		for k := 0; k+1 < len(hs); k += 2 {
			f.toUni[beInt(hexBytes(string(hs[k][1])))] = utf16Text(hexBytes(string(hs[k+1][1])))
		}
	}
	for _, blk := range bfrangeRe.FindAllSubmatch(cm, -1) {
		p := &pdfParser{b: blk[1]}
		for {
			a, ok1 := p.value().([]byte)
			b2, ok2 := p.value().([]byte)
			if !ok1 || !ok2 {
				break
			}
			lo, hi := beInt(a), beInt(b2)
			switch t := p.value().(type) {
			case []byte:
				base := []rune(utf16Text(t))
				for c := lo; c <= hi && c-lo < 65536 && len(base) > 0; c++ {
					r := append([]rune{}, base...)
					r[len(r)-1] += rune(c - lo)
					f.toUni[c] = string(r)
				}
			case []any:
				for k, e := range t {
					if eb, ok := e.([]byte); ok {
						f.toUni[lo+k] = utf16Text(eb)
					}
				}
			default:
				goto done
			}
		}
	done:
	}
	return f
}

var winAnsi = map[byte]rune{0x80: '€', 0x82: '‚', 0x83: 'ƒ', 0x84: '„', 0x85: '…', 0x86: '†', 0x87: '‡', 0x88: 'ˆ', 0x89: '‰', 0x8a: 'Š', 0x8b: '‹', 0x8c: 'Œ', 0x8e: 'Ž',
	0x91: '‘', 0x92: '’', 0x93: '“', 0x94: '”', 0x95: '•', 0x96: '–', 0x97: '—', 0x98: '˜', 0x99: '™', 0x9a: 'š', 0x9b: '›', 0x9c: 'œ', 0x9e: 'ž', 0x9f: 'Ÿ'}

func (f *pdfFont) text(s []byte) string {
	var b strings.Builder
	if f == nil || (f.simple && len(f.toUni) == 0) {
		for _, c := range s {
			if f != nil && f.macRoman && c >= 128 && len(macRomanHigh) == 128 {
				b.WriteRune(macRomanHigh[c-128])
			} else if r, ok := winAnsi[c]; ok {
				b.WriteRune(r)
			} else if c >= 32 || c == '\n' || c == '\t' {
				b.WriteRune(rune(c))
			}
		}
		return b.String()
	}
	step := 1
	if f.twoByte {
		step = 2
	}
	for k := 0; k+step <= len(s); k += step {
		code := beInt(s[k : k+step])
		if u, ok := f.toUni[code]; ok {
			b.WriteString(u)
		} else if !f.twoByte && code >= 32 && code < 127 {
			b.WriteByte(byte(code))
		}
	}
	return b.String()
}

// ---- the text of one page ----

func (d *pdfDoc) inherited(page pdfDict, key string) any {
	for n, k := page, 0; n != nil && k < 60; k++ {
		if v := n[key]; v != nil {
			return v
		}
		n = d.dict(n["Parent"])
	}
	return nil
}

func (d *pdfDoc) pageText(page pdfDict) string {
	fonts := map[string]*pdfFont{}
	res := d.dict(d.inherited(page, "Resources"))
	fontDict := d.dict(res["Font"])
	getFont := func(name string) *pdfFont {
		if f, ok := fonts[name]; ok {
			return f
		}
		f := d.font(fontDict[name])
		fonts[name] = f
		return f
	}
	var content []byte
	c := page["Contents"]
	if r, ok := c.(pdfRef); ok { // the list of streams may itself be a reference
		if arr, ok := d.get(r).([]any); ok {
			c = arr
		}
	}
	switch c := c.(type) {
	case pdfRef:
		content = d.streamOf(c)
	case []any:
		for _, e := range c {
			if len(content) > maxPDFStream { // a list may name the same stream again and again
				break
			}
			content = append(append(content, d.streamOf(e)...), '\n')
		}
	}
	var out strings.Builder
	var cur *pdfFont
	var stack []any
	p := &pdfParser{b: content}
	nl := func() {
		if s := out.String(); s != "" && !strings.HasSuffix(s, "\n") {
			out.WriteByte('\n')
		}
	}
	lastY := 0.0
	for p.i < len(p.b) {
		v := p.value()
		op, isOp := v.(pdfOp)
		if !isOp {
			stack = append(stack, v)
			if len(stack) > 64 {
				stack = stack[len(stack)-64:]
			}
			continue
		}
		num := func(k int) float64 { // k-th operand from the end
			if len(stack) >= k {
				f, _ := stack[len(stack)-k].(float64)
				return f
			}
			return 0
		}
		switch op {
		case "Tf":
			if len(stack) >= 2 {
				if n, ok := stack[len(stack)-2].(pdfName); ok {
					cur = getFont(string(n))
				}
			}
		case "Tj", "'", "\"":
			if op != "Tj" {
				nl()
			}
			if len(stack) >= 1 {
				if s, ok := stack[len(stack)-1].([]byte); ok {
					out.WriteString(cur.text(s))
				}
			}
		case "TJ":
			if len(stack) >= 1 {
				if arr, ok := stack[len(stack)-1].([]any); ok {
					for _, e := range arr {
						switch t := e.(type) {
						case []byte:
							out.WriteString(cur.text(t))
						case float64:
							if t < -180 { // a wide gap between pieces is a space
								out.WriteByte(' ')
							}
						}
					}
				}
			}
		case "Td", "TD":
			if num(1) != 0 {
				nl()
			} else if num(2) > 0 {
				out.WriteByte(' ')
			}
		case "T*":
			nl()
		case "Tm":
			if y := num(1); y != lastY {
				nl()
				lastY = y
			} else {
				out.WriteByte(' ')
			}
		case "ET":
			out.WriteByte(' ')
		case "BI": // an inline picture: skip to its end
			if k := bytes.Index(p.b[p.i:], []byte("EI")); k >= 0 {
				p.i += k + 2
			}
		}
		stack = stack[:0]
	}
	return out.String()
}

var (
	pdfSpaces = regexp.MustCompile(`[ \t]+`)
	pdfBlank  = regexp.MustCompile(`\n\s*\n\s*\n+`)
)

// pdfText returns the text of a PDF and its number of pages.
func pdfText(b []byte) (string, int, error) {
	d, err := parsePDF(b)
	if err != nil {
		return "", 0, err
	}
	if bytes.Contains(b[max(0, len(b)-4096):], []byte("/Encrypt")) || bytes.Contains(b[:min(len(b), 4096)], []byte("/Encrypt")) {
		for _, o := range d.snapshot() {
			if c, ok := o.val.(pdfDict); ok && c["Filter"] == pdfName("Standard") && c["V"] != nil {
				return "", 0, errors.New("This PDF is protected and cannot be read here.")
			}
		}
	}
	pages := d.pages()
	var all strings.Builder
	for i, pg := range pages {
		if all.Len() > maxDocText { // many pages may name the same large stream
			break
		}
		t := strings.TrimSpace(pdfBlank.ReplaceAllString(pdfSpaces.ReplaceAllString(d.pageText(pg), " "), "\n\n"))
		if t != "" {
			if len(pages) > 1 {
				fmt.Fprintf(&all, "[page %d]\n", i+1)
			}
			all.WriteString(t + "\n\n")
		}
	}
	text := strings.TrimSpace(all.String())
	letters := 0
	for _, r := range text {
		if r > 32 && r != '[' && r != ']' {
			letters++
		}
	}
	if letters < 20*max(1, min(len(pages), 3)) && letters < 200 {
		if len(pages) == 0 {
			return "", 0, errors.New("This PDF could not be read.")
		}
		return "", len(pages), errors.New("This PDF has no text in it (it is probably a scan of pages).")
	}
	return text, len(pages), nil
}
