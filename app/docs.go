package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Reading the text out of documents, so they can be attached to a chat or read from a linked
// folder: PDF, Word (docx, doc), Excel (xlsx, xls), PowerPoint (pptx, ppt), OpenDocument (odt, ods,
// odp), RTF, EPUB, Apple Pages/Numbers/Keynote (through the preview they carry), web pages and
// every kind of plain text. Written here so that nothing third-party is needed.

// Limits of the readers. A small crafted file must not be able to fill the memory.
const (
	maxDocText   = 20 << 20  // text taken from one spreadsheet or book
	maxPDFStream = 200 << 20 // one unpacked PDF stream, and the streams of one page together
	maxUnpacked  = 300 << 20 // everything unpacked from one zip document
	maxSheetRows = 20000     // rows shown of one sheet
)

// fileText returns the text of a document, and its page (or slide, or sheet) count when known.
func fileText(name string, b []byte) (text string, pages int, err error) {
	defer func() { // a damaged file must cost one error message, never the whole program
		if recover() != nil {
			text, pages, err = "", 0, fmt.Errorf("%s is damaged and could not be read", name)
		}
	}()
	return readFileText(name, b)
}

func readFileText(name string, b []byte) (string, int, error) {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	switch {
	case bytes.HasPrefix(b, []byte("%PDF-")):
		return pdfText(b)
	case bytes.HasPrefix(b, []byte("PK\x03\x04")):
		return zipDocText(name, b)
	case bytes.HasPrefix(b, []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}):
		return oleText(name, b)
	case bytes.HasPrefix(bytes.TrimLeft(b, " \r\n\t"), []byte(`{\rtf`)):
		return clean(rtfText(b)), 0, nil
	}
	t, ok := plainText(b)
	if !ok {
		return "", 0, fmt.Errorf("%s is not a document with text in it (%s)", name, kindOf(ext, b))
	}
	if ext == "html" || ext == "htm" || ext == "xhtml" {
		return pageText(t), 0, nil
	}
	return t, 0, nil
}

func kindOf(ext string, b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG")), bytes.HasPrefix(b, []byte("\xff\xd8\xff")), bytes.HasPrefix(b, []byte("GIF8")):
		return "a picture"
	case bytes.HasPrefix(b, []byte("\x1f\x8b")), bytes.HasPrefix(b, []byte("7z\xbc\xaf")), bytes.HasPrefix(b, []byte("Rar!")):
		return "a packed archive: unpack it first"
	case ext != "":
		return "a ." + ext + " file that Pocketmind cannot read"
	}
	return "a kind of file that Pocketmind cannot read"
}

// plainText decodes a text file: UTF-8, UTF-16 with a mark, or the older Windows encoding.
func plainText(b []byte) (string, bool) {
	switch {
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}):
		return utf16le(b[2:]), true
	case bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		return utf16Text(b[2:]), true
	}
	b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	for _, c := range b {
		if c < 9 || (c > 13 && c < 32 && c != 27) {
			return "", false
		}
	}
	if utf8.Valid(b) {
		return string(b), true
	}
	return cp1252(b), true
}

func utf16le(b []byte) string {
	u := make([]uint16, 0, len(b)/2)
	for k := 0; k+1 < len(b); k += 2 {
		u = append(u, uint16(b[k])|uint16(b[k+1])<<8)
	}
	return string(utf16.Decode(u))
}

func cp1252(b []byte) string {
	var sb strings.Builder
	for _, c := range b {
		if r, ok := winAnsi[c]; ok {
			sb.WriteRune(r)
		} else {
			sb.WriteRune(rune(c))
		}
	}
	return sb.String()
}

var (
	trailRe = regexp.MustCompile(`[ \t]+\n`)
	manyRe  = regexp.MustCompile(`\n{3,}`)
)

func clean(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = trailRe.ReplaceAllString(s, "\n")
	return strings.TrimSpace(manyRe.ReplaceAllString(s, "\n\n"))
}

// ---- documents that are a zip of XML files ----

// zdoc is an opened zip document with a budget: a small file may not unpack into more than this
// in total (a "zip bomb" would otherwise fill the memory).
type zdoc struct {
	*zip.Reader
	left int64
}

func zipRead(zr *zdoc, name string) []byte {
	for _, f := range zr.File {
		if f.Name == name {
			if zr.left <= 0 {
				return nil
			}
			r, err := f.Open()
			if err != nil {
				return nil
			}
			defer r.Close()
			b, _ := io.ReadAll(io.LimitReader(r, zr.left))
			zr.left -= int64(len(b))
			return b
		}
	}
	return nil
}

var fileNumRe = regexp.MustCompile(`(\d+)\.xml$`)

// zipNumbered lists the files "<prefix>N.xml" in the order of N.
func zipNumbered(zr *zdoc, prefix string) []string {
	var names []string
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, prefix) && !strings.Contains(f.Name[len(prefix):], "/") && fileNumRe.MatchString(f.Name) {
			names = append(names, f.Name)
		}
	}
	num := func(s string) int { n, _ := strconv.Atoi(fileNumRe.FindStringSubmatch(s)[1]); return n }
	sort.Slice(names, func(i, j int) bool { return num(names[i]) < num(names[j]) })
	return names
}

func zipDocText(name string, b []byte) (string, int, error) {
	zr0, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return "", 0, fmt.Errorf("%s could not be opened: the file is damaged", name)
	}
	zr := &zdoc{zr0, maxUnpacked}
	has := func(n string) bool {
		for _, f := range zr.File {
			if f.Name == n {
				return true
			}
		}
		return false
	}
	switch {
	case has("word/document.xml"):
		t := xmlText(zipRead(zr, "word/document.xml"), wordRules)
		for _, extra := range []string{"word/footnotes.xml", "word/endnotes.xml"} {
			if n := clean(xmlText(zipRead(zr, extra), wordRules)); n != "" {
				t += "\n\nNotes:\n" + n
			}
		}
		return clean(t), 0, nil
	case has("xl/workbook.xml"):
		return xlsxText(zr)
	case has("ppt/presentation.xml"):
		var sb strings.Builder
		slides := zipNumbered(zr, "ppt/slides/slide")
		for i, s := range slides {
			fmt.Fprintf(&sb, "Slide %d\n%s\n\n", i+1, clean(xmlText(zipRead(zr, s), slideRules)))
			if n := clean(xmlText(zipRead(zr, fmt.Sprintf("ppt/notesSlides/notesSlide%d.xml", i+1)), slideRules)); len(n) > 3 {
				sb.WriteString("Speaker notes: " + n + "\n\n")
			}
		}
		return clean(sb.String()), len(slides), nil
	case has("content.xml") && (has("mimetype") || has("META-INF/manifest.xml")):
		return clean(xmlText(zipRead(zr, "content.xml"), odfRules)), 0, nil
	case has("META-INF/container.xml"):
		return epubText(zr)
	}
	for _, p := range []string{"QuickLook/Preview.pdf", "preview.pdf"} { // Apple Pages, Numbers, Keynote
		if pb := zipRead(zr, p); pb != nil {
			return pdfText(pb)
		}
	}
	if strings.HasSuffix(strings.ToLower(name), ".pages") || strings.HasSuffix(strings.ToLower(name), ".numbers") || strings.HasSuffix(strings.ToLower(name), ".key") {
		return "", 0, fmt.Errorf("%s carries no preview to read. In the Apple app, choose File > Export To > PDF or Word and attach that", name)
	}
	// an ordinary zip: say what is in it
	var sb strings.Builder
	fmt.Fprintf(&sb, "%s is a zip archive with %d files:\n", name, len(zr.File))
	for i, f := range zr.File {
		if i == 300 {
			sb.WriteString("... (more files not shown)\n")
			break
		}
		fmt.Fprintf(&sb, "%s  (%d bytes)\n", f.Name, f.UncompressedSize64)
	}
	return sb.String(), 0, nil
}

// xmlRules says how the elements of one document kind turn into text (by local name).
type xmlRules struct {
	text  map[string]bool   // elements whose character data is text ("" = all character data)
	para  map[string]bool   // end of element = new line
	cell  map[string]bool   // table cell: its paragraphs stay on one line, cells are split by " | "
	row   map[string]bool   // end of table row = new line
	put   map[string]string // empty elements that stand for a character
	skip  map[string]bool   // elements left out with everything in them
	start string            // only text inside this element counts ("" = everything)
}

func set(names ...string) map[string]bool {
	m := map[string]bool{}
	for _, n := range names {
		m[n] = true
	}
	return m
}

var (
	wordRules = xmlRules{text: set("t"), para: set("p"), cell: set("tc"), row: set("tr"),
		put: map[string]string{"tab": "\t", "br": "\n", "cr": "\n", "noBreakHyphen": "-"}, skip: set("instrText", "delText", "pPr", "rPr")}
	slideRules = xmlRules{text: set("t"), para: set("p"), cell: set("tc"), row: set("tr"), put: map[string]string{"br": "\n"}}
	odfRules   = xmlRules{text: set(""), para: set("p", "h"), cell: set("table-cell"), row: set("table-row"),
		put: map[string]string{"tab": "\t", "line-break": "\n", "s": " "}, skip: set("annotation", "tracked-changes"), start: "body"}
)

func xmlText(b []byte, ru xmlRules) string {
	if len(b) == 0 {
		return ""
	}
	d := xml.NewDecoder(bytes.NewReader(b))
	d.Strict = false
	var sb strings.Builder
	inText, inCell, skipping := 0, 0, 0
	started := ru.start == ""
	for {
		tok, err := d.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := t.Name.Local
			if n == ru.start {
				started = true
			}
			if ru.skip[n] {
				skipping++
			}
			if ru.text[n] {
				inText++
			}
			if ru.cell[n] {
				inCell++
			}
			if s, ok := ru.put[n]; ok && started && skipping == 0 {
				if inCell > 0 && s == "\n" {
					s = " "
				}
				sb.WriteString(s)
			}
		case xml.EndElement:
			n := t.Name.Local
			if ru.skip[n] && skipping > 0 {
				skipping--
			}
			if ru.text[n] && inText > 0 {
				inText--
			}
			switch {
			case ru.cell[n]:
				if inCell > 0 {
					inCell--
				}
				sb.WriteString(" | ")
			case ru.row[n]:
				sb.WriteString("\n")
			case ru.para[n]:
				if inCell > 0 {
					sb.WriteString(" ")
				} else {
					sb.WriteString("\n")
				}
			}
		case xml.CharData:
			if started && skipping == 0 && (inText > 0 || ru.text[""]) {
				sb.Write(t)
			}
		}
	}
	return strings.ReplaceAll(sb.String(), " |  | \n", " |\n")
}

// colIndex turns a cell name ("C7") into its column number (2).
func colIndex(ref string) int {
	n := 0
	for _, c := range ref {
		if c < 'A' || c > 'Z' {
			break
		}
		n = n*26 + int(c-'A') + 1
	}
	return n - 1
}

func xlsxText(zr *zdoc) (string, int, error) {
	// the texts of the workbook, which cells point into
	var shared []string
	if b := zipRead(zr, "xl/sharedStrings.xml"); b != nil {
		d := xml.NewDecoder(bytes.NewReader(b))
		var cur strings.Builder
		inT, inPh := false, 0
		for {
			tok, err := d.Token()
			if err != nil {
				break
			}
			switch t := tok.(type) {
			case xml.StartElement:
				switch t.Name.Local {
				case "si":
					cur.Reset()
				case "rPh":
					inPh++
				case "t":
					inT = true
				}
			case xml.EndElement:
				switch t.Name.Local {
				case "si":
					shared = append(shared, cur.String())
				case "rPh":
					inPh--
				case "t":
					inT = false
				}
			case xml.CharData:
				if inT && inPh == 0 {
					cur.Write(t)
				}
			}
		}
	}
	// sheet names, in the order of the workbook
	var names []string
	if b := zipRead(zr, "xl/workbook.xml"); b != nil {
		d := xml.NewDecoder(bytes.NewReader(b))
		for {
			tok, err := d.Token()
			if err != nil {
				break
			}
			if s, ok := tok.(xml.StartElement); ok && s.Name.Local == "sheet" {
				for _, a := range s.Attr {
					if a.Name.Local == "name" {
						names = append(names, a.Value)
					}
				}
			}
		}
	}
	sheets := zipNumbered(zr, "xl/worksheets/sheet")
	var sb strings.Builder
	for i, sh := range sheets {
		title := fmt.Sprintf("Sheet %d", i+1)
		if len(names) == len(sheets) {
			title = "Sheet: " + names[i]
		}
		sb.WriteString(title + "\n")
		d := xml.NewDecoder(bytes.NewReader(zipRead(zr, sh)))
		var kind, val string
		col, last, inV, rows := 0, -1, false, 0
		var line []string
		for {
			tok, err := d.Token()
			if err != nil {
				break
			}
			switch t := tok.(type) {
			case xml.StartElement:
				switch t.Name.Local {
				case "row":
					line, last = line[:0], -1
				case "c":
					kind, val = "", ""
					col = last + 1
					for _, a := range t.Attr {
						switch a.Name.Local {
						case "t":
							kind = a.Value
						case "r":
							col = colIndex(a.Value)
						}
					}
				case "v", "t":
					inV = true
				}
			case xml.EndElement:
				switch t.Name.Local {
				case "v", "t":
					inV = false
				case "c":
					if kind == "s" {
						if n, err := strconv.Atoi(strings.TrimSpace(val)); err == nil && n >= 0 && n < len(shared) {
							val = shared[n]
						}
					}
					if val != "" {
						for len(line) < col && len(line) < 200 {
							line = append(line, "")
						}
						if sb.Len()+len(val)*len(line) < maxDocText { // one text may be pointed at by every cell of a row
							line = append(line, strings.ReplaceAll(val, "\n", " "))
						}
					}
					last = col
				case "row":
					if len(line) > 0 {
						if rows++; rows <= maxSheetRows && sb.Len() < maxDocText { // texts can repeat: keep the result bounded
							sb.WriteString(strings.Join(line, " | ") + "\n")
						}
					}
				}
			case xml.CharData:
				if inV {
					val += string(t)
				}
			}
		}
		if rows > maxSheetRows {
			fmt.Fprintf(&sb, "[Only the first %d of %d rows are shown.]\n", maxSheetRows, rows)
		}
		sb.WriteString("\n")
	}
	return clean(sb.String()), len(sheets), nil
}

func epubText(zr *zdoc) (string, int, error) {
	// the book's list of chapters, in reading order
	var opf string
	d := xml.NewDecoder(bytes.NewReader(zipRead(zr, "META-INF/container.xml")))
	for {
		tok, err := d.Token()
		if err != nil {
			break
		}
		if s, ok := tok.(xml.StartElement); ok && s.Name.Local == "rootfile" {
			for _, a := range s.Attr {
				if a.Name.Local == "full-path" && opf == "" {
					opf = a.Value
				}
			}
		}
	}
	items, order := map[string]string{}, []string{}
	d = xml.NewDecoder(bytes.NewReader(zipRead(zr, opf)))
	for {
		tok, err := d.Token()
		if err != nil {
			break
		}
		s, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		at := map[string]string{}
		for _, a := range s.Attr {
			at[a.Name.Local] = a.Value
		}
		switch s.Name.Local {
		case "item":
			items[at["id"]] = at["href"]
		case "itemref":
			order = append(order, at["idref"])
		}
	}
	var files []string
	for _, id := range order {
		if h := items[id]; h != "" {
			if u, err := url.PathUnescape(h); err == nil {
				h = u
			}
			files = append(files, path.Join(path.Dir(opf), h))
		}
	}
	if len(files) == 0 { // no list: every page in the order of the file
		for _, f := range zr.File {
			if e := strings.ToLower(path.Ext(f.Name)); e == ".xhtml" || e == ".html" || e == ".htm" {
				files = append(files, f.Name)
			}
		}
	}
	var sb strings.Builder
	seen := map[string]bool{}
	for _, f := range files {
		if seen[f] || sb.Len() > maxDocText { // each chapter once, and no more text than anyone can use
			continue
		}
		seen[f] = true
		if t := pageText(string(zipRead(zr, f))); t != "" {
			sb.WriteString(t + "\n\n")
		}
	}
	if sb.Len() == 0 {
		return "", 0, fmt.Errorf("this book has no text that can be read (it may be protected)")
	}
	return clean(sb.String()), 0, nil
}

// ---- RTF ----

var rtfSkip = set("fonttbl", "colortbl", "stylesheet", "info", "pict", "object", "header", "footer", "headerl", "headerr", "footerl", "footerr",
	"themedata", "colorschememapping", "latentstyles", "datastore", "generator", "listtable", "listoverridetable", "rsidtbl", "xmlnstbl",
	"fldinst", "pgdsctbl", "filetbl", "revtbl", "mmathPr", "wgrffmtfilter", "bkmkstart", "bkmkend", "shpinst", "nonshppict", "expandedcolortbl")

func rtfText(b []byte) string {
	var sb strings.Builder
	type state struct {
		skip bool
		uc   int
	}
	st := []state{{false, 1}}
	cur := func() *state { return &st[len(st)-1] }
	pending := 0 // characters to drop after a \u (its stand-in for old programs)
	emit := func(s string) {
		if pending > 0 {
			pending--
			return
		}
		if !cur().skip {
			sb.WriteString(s)
		}
	}
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch c {
		case '{':
			st = append(st, *cur())
		case '}':
			if len(st) > 1 {
				st = st[:len(st)-1]
			}
		case '\r', '\n':
		case '\\':
			i++
			if i >= len(b) {
				break
			}
			switch b[i] {
			case '\\', '{', '}':
				emit(string(b[i]))
				continue
			case '~':
				emit(" ")
				continue
			case '_':
				emit("-")
				continue
			case '*':
				cur().skip = true
				continue
			case '\'':
				if i+2 < len(b) {
					if v, err := strconv.ParseUint(string(b[i+1:i+3]), 16, 8); err == nil {
						emit(cp1252([]byte{byte(v)}))
					}
					i += 2
				}
				continue
			case '\r', '\n':
				emit("\n")
				continue
			}
			j := i
			for j < len(b) && (b[j] >= 'a' && b[j] <= 'z' || b[j] >= 'A' && b[j] <= 'Z') {
				j++
			}
			word := string(b[i:j])
			k := j
			if k < len(b) && (b[k] == '-' || b[k] >= '0' && b[k] <= '9') {
				k++
				for k < len(b) && b[k] >= '0' && b[k] <= '9' {
					k++
				}
			}
			num, hasNum := 0, k > j
			if hasNum {
				num, _ = strconv.Atoi(string(b[j:k]))
			}
			if k < len(b) && b[k] == ' ' {
				k++
			}
			i = k - 1
			switch {
			case word == "":
			case rtfSkip[word]:
				cur().skip = true
			case word == "par" || word == "line" || word == "sect" || word == "page" || word == "row":
				emit("\n")
			case word == "tab":
				emit("\t")
			case word == "cell":
				emit(" | ")
			case word == "emdash":
				emit("—")
			case word == "endash":
				emit("–")
			case word == "lquote":
				emit("‘")
			case word == "rquote":
				emit("’")
			case word == "ldblquote":
				emit("“")
			case word == "rdblquote":
				emit("”")
			case word == "bullet":
				emit("•")
			case word == "uc" && hasNum:
				cur().uc = num
			case word == "u" && hasNum:
				if num < 0 {
					num += 65536
				}
				pending = 0
				emit(string(rune(num)))
				pending = cur().uc
			case word == "bin" && hasNum && num > 0:
				i += min(num, len(b)-i)
			}
		default:
			emit(string(rune(c)))
		}
	}
	return sb.String()
}

// ---- the older Office files (doc, xls, ppt): a small file system in one file ----

type oleFile struct {
	b        []byte
	sec, min int // sector sizes
	fat, mfa []uint32
	mini     []byte
	cutoff   uint32
	dir      map[string][2]uint32 // stream name -> first sector, size
}

func le16(b []byte, o int) int {
	if o < 0 || o+2 > len(b) {
		return 0
	}
	return int(binary.LittleEndian.Uint16(b[o:]))
}
func le32(b []byte, o int) uint32 {
	if o < 0 || o+4 > len(b) {
		return 0
	}
	return binary.LittleEndian.Uint32(b[o:])
}

func (o *oleFile) sector(n uint32) []byte {
	off := (int(n) + 1) * o.sec
	if off < 0 || off+o.sec > len(o.b) {
		if off >= 0 && off < len(o.b) {
			return o.b[off:]
		}
		return nil
	}
	return o.b[off : off+o.sec]
}

func (o *oleFile) chain(start uint32, size int64) []byte {
	var out []byte
	most := len(o.b)/o.sec + 1 // a chain cannot hold more sectors than the file has; more means it loops
	for n, steps := start, 0; n < 0xFFFFFFFA && steps < most; steps++ {
		s := o.sector(n)
		if s == nil {
			break
		}
		out = append(out, s...)
		if size >= 0 && int64(len(out)) >= size {
			break
		}
		if int(n) >= len(o.fat) {
			break
		}
		n = o.fat[n]
	}
	if size >= 0 && int64(len(out)) > size {
		out = out[:size]
	}
	return out
}

func openOLE(b []byte) *oleFile {
	if len(b) < 512 {
		return nil
	}
	o := &oleFile{b: b, sec: 1 << uint(le16(b, 0x1E)&31), min: 1 << uint(le16(b, 0x20)&31), cutoff: le32(b, 0x38), dir: map[string][2]uint32{}}
	if (o.sec != 512 && o.sec != 4096) || o.min != 64 {
		return nil
	}
	most := len(b)/o.sec + 1 // no table or chain can name more sectors than the file has
	// the table of sectors: 109 places in the header, more in a chain
	var fatSecs []uint32
	for i := 0; i < 109; i++ {
		if s := le32(b, 0x4C+4*i); s < 0xFFFFFFFA {
			fatSecs = append(fatSecs, s)
		}
	}
	for n, steps := le32(b, 0x44), 0; n < 0xFFFFFFFA && steps < most && len(fatSecs) <= most; steps++ {
		s := o.sector(n)
		if len(s) < o.sec {
			break
		}
		for i := 0; i < o.sec/4-1; i++ {
			if v := le32(s, 4*i); v < 0xFFFFFFFA {
				fatSecs = append(fatSecs, v)
			}
		}
		n = le32(s, o.sec-4)
	}
	for i, fs := range fatSecs {
		if i > most {
			break
		}
		s := o.sector(fs)
		for i := 0; i+4 <= len(s); i += 4 {
			o.fat = append(o.fat, le32(s, i))
		}
	}
	mf := o.chain(le32(b, 0x3C), -1)
	for i := 0; i+4 <= len(mf); i += 4 {
		o.mfa = append(o.mfa, le32(mf, i))
	}
	d := o.chain(le32(b, 0x30), -1)
	for i := 0; i+128 <= len(d); i += 128 {
		e := d[i : i+128]
		nl := le16(e, 0x40)
		if nl < 2 || nl > 64 {
			continue
		}
		name := utf16le(e[:nl-2])
		switch e[0x42] {
		case 5:
			if o.mini == nil { // there is one root; a file naming many would have each one read
				o.mini = o.chain(le32(e, 0x74), int64(le32(e, 0x78)))
			}
		case 2:
			o.dir[name] = [2]uint32{le32(e, 0x74), le32(e, 0x78)}
		}
	}
	return o
}

func (o *oleFile) stream(name string) []byte {
	e, ok := o.dir[name]
	if !ok {
		return nil
	}
	if e[1] >= o.cutoff {
		return o.chain(e[0], int64(e[1]))
	}
	var out []byte
	for n, steps := e[0], 0; n < 0xFFFFFFFA && steps < len(o.mini)/o.min+1 && len(out) < int(e[1]); steps++ {
		off := int(n) * o.min
		if off+o.min > len(o.mini) {
			break
		}
		out = append(out, o.mini[off:off+o.min]...)
		if int(n) >= len(o.mfa) {
			break
		}
		n = o.mfa[n]
	}
	if len(out) > int(e[1]) {
		out = out[:e[1]]
	}
	return out
}

func oleText(name string, b []byte) (string, int, error) {
	o := openOLE(b)
	if o == nil {
		return "", 0, fmt.Errorf("%s could not be opened: the file is damaged", name)
	}
	if o.dir["EncryptedPackage"] != [2]uint32{} || o.dir["EncryptionInfo"] != [2]uint32{} {
		return "", 0, fmt.Errorf("%s is protected with a password and cannot be read", name)
	}
	var t string
	n := 0
	switch {
	case o.dir["WordDocument"] != [2]uint32{}:
		t = docText(o)
	case o.dir["Workbook"] != [2]uint32{}:
		t, n = xlsText(o.stream("Workbook"))
	case o.dir["Book"] != [2]uint32{}:
		t, n = xlsText(o.stream("Book"))
	case o.dir["PowerPoint Document"] != [2]uint32{}:
		t = pptText(o.stream("PowerPoint Document"))
	}
	if strings.TrimSpace(t) == "" { // another kind (an Outlook message, an old Works file): the readable runs of text
		t = looseText(b)
	}
	if strings.TrimSpace(t) == "" {
		return "", 0, fmt.Errorf("no text was found in %s", name)
	}
	return clean(t), n, nil
}

// docText reads an old Word file: its text lies in pieces that a table in another stream lists.
func docText(o *oleFile) string {
	w := o.stream("WordDocument")
	if len(w) < 0x1AA {
		return ""
	}
	table := "0Table"
	if le16(w, 0x0A)&0x0200 != 0 {
		table = "1Table"
	}
	tb := o.stream(table)
	ccp := int(le32(w, 0x4C))
	fc, lcb := int(le32(w, 0x1A2)), int(le32(w, 0x1A6))
	if fc <= 0 || lcb <= 0 || fc+lcb > len(tb) {
		return ""
	}
	clx := tb[fc : fc+lcb]
	i := 0
	for i < len(clx) && clx[i] == 1 {
		i += 3 + le16(clx, i+1)
	}
	if i+5 > len(clx) || clx[i] != 2 {
		return ""
	}
	l := int(le32(clx, i+1))
	p := clx[i+5:]
	if l > len(p) {
		l = len(p)
	}
	p = p[:l]
	n := (len(p) - 4) / 12
	var sb strings.Builder
	total := 0
	for k := 0; k < n; k++ {
		c0, c1 := int(le32(p, 4*k)), int(le32(p, 4*k+4))
		pcd := p[4*(n+1)+8*k:]
		pos := le32(pcd, 2)
		count := c1 - c0
		if count <= 0 {
			continue
		}
		if ccp > 0 && total+count > ccp {
			count = ccp - total
		}
		if sb.Len() > 50<<20 { // pieces may overlap in a crafted file: enough is enough
			break
		}
		total += count
		if pos&0x40000000 != 0 {
			off := int(pos&0x3FFFFFFF) / 2
			if off+count > len(w) {
				count = len(w) - off
			}
			if count > 0 {
				sb.WriteString(cp1252(w[off : off+count]))
			}
		} else {
			off := int(pos)
			if off+2*count > len(w) {
				count = (len(w) - off) / 2
			}
			if count > 0 {
				sb.WriteString(utf16le(w[off : off+2*count]))
			}
		}
		if ccp > 0 && total >= ccp {
			break
		}
	}
	// Word's own marks: paragraph and cell ends, and the hidden text of fields
	var out strings.Builder
	field := 0
	for _, r := range sb.String() {
		switch r {
		case 0x13:
			field++
		case 0x14:
			if field > 0 {
				field--
			}
		case 0x15, 0x01, 0x02, 0x05, 0x08:
		case 0x07:
			out.WriteString(" | ")
		case 0x0B, 0x0C, 0x0D:
			if field == 0 {
				out.WriteString("\n")
			}
		case 0x1E:
			out.WriteString("-")
		case 0x1F:
		default:
			if field == 0 {
				out.WriteRune(r)
			}
		}
	}
	return strings.ReplaceAll(out.String(), " |  | \n", " |\n")
}

// xlsText reads an old Excel file: a row of records; the texts sit in one shared list.
func xlsText(s []byte) (string, int) {
	type rec struct {
		id   int
		data []byte
	}
	var recs []rec
	for i := 0; i+4 <= len(s); {
		id, l := le16(s, i), le16(s, i+2)
		if i+4+l > len(s) {
			break
		}
		recs = append(recs, rec{id, s[i+4 : i+4+l]})
		i += 4 + l
	}
	// one text: length, flags, then the letters, which may run on into "continue" records
	readStr := func(segs [][]byte, si, off *int, cch int, flags byte) string {
		var sb strings.Builder
		wide := flags&1 != 0
		for cch > 0 && *si < len(segs) {
			seg := segs[*si]
			if *off >= len(seg) {
				*si++
				*off = 0
				if *si < len(segs) && len(segs[*si]) > 0 { // a new record starts with its own flags
					wide = segs[*si][0]&1 != 0
					*off = 1
				}
				continue
			}
			if wide {
				n := (len(seg) - *off) / 2
				if n > cch {
					n = cch
				}
				if n == 0 {
					*off = len(seg)
					continue
				}
				sb.WriteString(utf16le(seg[*off : *off+2*n]))
				*off += 2 * n
				cch -= n
			} else {
				n := len(seg) - *off
				if n > cch {
					n = cch
				}
				for _, c := range seg[*off : *off+n] {
					sb.WriteRune(rune(c))
				}
				*off += n
				cch -= n
			}
		}
		return sb.String()
	}
	skip := func(segs [][]byte, si, off *int, n int) {
		for n > 0 && *si < len(segs) {
			if left := len(segs[*si]) - *off; left >= n {
				*off += n
				return
			} else {
				n -= left
				*si++
				*off = 0
			}
		}
	}
	var shared, names []string
	for i, r := range recs {
		switch r.id {
		case 0x00FC: // the shared texts
			segs := [][]byte{r.data}
			for k := i + 1; k < len(recs) && recs[k].id == 0x003C; k++ {
				segs = append(segs, recs[k].data)
			}
			si, off := 0, 8
			for si < len(segs) && len(shared) < 2000000 {
				if off+3 > len(segs[si]) {
					si, off = si+1, 0
					if si >= len(segs) {
						break
					}
					continue
				}
				cch, flags := le16(segs[si], off), segs[si][off+2]
				off += 3
				runs, ext := 0, 0
				if flags&8 != 0 {
					runs = le16(segs[si], off)
					off += 2
				}
				if flags&4 != 0 {
					ext = int(le32(segs[si], off))
					off += 4
				}
				shared = append(shared, readStr(segs, &si, &off, cch, flags))
				skip(segs, &si, &off, 4*runs+ext)
			}
		case 0x0085: // a sheet's name
			if len(r.data) >= 8 {
				si, off := 0, 8
				names = append(names, readStr([][]byte{r.data}, &si, &off, int(r.data[6]), r.data[7]))
			}
		}
	}
	rk := func(v uint32) float64 {
		var f float64
		if v&2 != 0 {
			f = float64(int32(v) >> 2)
		} else {
			f = math.Float64frombits(uint64(v&0xFFFFFFFC) << 32)
		}
		if v&1 != 0 {
			f /= 100
		}
		return f
	}
	num := func(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }
	type cell struct {
		row, col int
		text     string
	}
	var sb strings.Builder
	var cells []cell
	sheet, depth := -1, 0
	flush := func() {
		if sheet < 0 {
			return
		}
		title := fmt.Sprintf("Sheet %d", sheet+1)
		if sheet < len(names) {
			title = "Sheet: " + names[sheet]
		}
		sb.WriteString(title + "\n")
		sort.SliceStable(cells, func(i, j int) bool {
			if cells[i].row != cells[j].row {
				return cells[i].row < cells[j].row
			}
			return cells[i].col < cells[j].col
		})
		for i := 0; i < len(cells); {
			var line []string
			j := i
			for ; j < len(cells) && cells[j].row == cells[i].row; j++ {
				for len(line) < cells[j].col && len(line) < 200 {
					line = append(line, "")
				}
				line = append(line, strings.ReplaceAll(cells[j].text, "\n", " "))
			}
			if sb.Len() < maxDocText { // texts can repeat: keep the result bounded
				sb.WriteString(strings.Join(line, " | ") + "\n")
			}
			i = j
		}
		sb.WriteString("\n")
		cells = nil
	}
	bofs := 0
	var lastFormula *cell
	for _, r := range recs {
		d := r.data
		switch r.id {
		case 0x0809: // start of a part: the first is the workbook itself, the next ones are sheets
			if depth == 0 {
				bofs++
				if bofs > 1 {
					sheet++
				}
			}
			depth++
		case 0x000A:
			if depth--; depth == 0 && bofs > 1 {
				flush()
			}
		case 0x00FD:
			if len(d) >= 10 {
				if n := int(le32(d, 6)); n < len(shared) {
					cells = append(cells, cell{le16(d, 0), le16(d, 2), shared[n]})
				}
			}
		case 0x0204:
			if len(d) >= 9 {
				si, off := 0, 9
				cells = append(cells, cell{le16(d, 0), le16(d, 2), readStr([][]byte{d}, &si, &off, le16(d, 6), d[8])})
			}
		case 0x0203:
			if len(d) >= 14 {
				cells = append(cells, cell{le16(d, 0), le16(d, 2), num(math.Float64frombits(binary.LittleEndian.Uint64(d[6:])))})
			}
		case 0x027E:
			if len(d) >= 10 {
				cells = append(cells, cell{le16(d, 0), le16(d, 2), num(rk(le32(d, 6)))})
			}
		case 0x00BD:
			for c, off := le16(d, 2), 4; off+6 <= len(d)-2; c, off = c+1, off+6 {
				cells = append(cells, cell{le16(d, 0), c, num(rk(le32(d, off+2)))})
			}
		case 0x0006:
			if len(d) >= 14 {
				if d[12] == 0xFF && d[13] == 0xFF { // the result is a text, in the next record
					cells = append(cells, cell{le16(d, 0), le16(d, 2), ""})
					lastFormula = &cells[len(cells)-1]
				} else {
					cells = append(cells, cell{le16(d, 0), le16(d, 2), num(math.Float64frombits(binary.LittleEndian.Uint64(d[6:])))})
				}
			}
		case 0x0207:
			if lastFormula != nil && len(d) >= 3 {
				si, off := 0, 3
				lastFormula.text = readStr([][]byte{d}, &si, &off, le16(d, 0), d[2])
				lastFormula = nil
			}
		}
	}
	return sb.String(), sheet + 1
}

// pptText reads an old PowerPoint file: the text sits in small records anywhere in the stream.
func pptText(s []byte) string {
	var sb strings.Builder
	var walk func(b []byte, depth int)
	walk = func(b []byte, depth int) {
		for i := 0; i+8 <= len(b); {
			ver, typ, l := le16(b, i), le16(b, i+2), int(le32(b, i+4))
			if l < 0 || i+8+l > len(b) {
				l = len(b) - i - 8
			}
			d := b[i+8 : i+8+l]
			switch {
			case typ == 0x0FA0:
				sb.WriteString(utf16le(d) + "\n")
			case typ == 0x0FA8:
				sb.WriteString(cp1252(d) + "\n")
			case ver&0xF == 0xF && depth < 40:
				if typ == 0x03EE { // a slide
					sb.WriteString("\n")
				}
				walk(d, depth+1)
			}
			i += 8 + l
		}
	}
	walk(s, 0)
	t := strings.NewReplacer("\r", "\n", "\x0b", "\n").Replace(sb.String())
	var keep []string
	for _, line := range strings.Split(t, "\n") {
		if !strings.HasPrefix(line, "Click to edit Master") && line != "*" {
			keep = append(keep, line)
		}
	}
	return strings.Join(keep, "\n")
}

// looseText collects the readable runs of text in a file of an unknown kind.
func looseText(b []byte) string {
	var sb strings.Builder
	var run []uint16
	flush := func() {
		if len(run) >= 6 {
			sb.WriteString(string(utf16.Decode(run)) + "\n")
		}
		run = run[:0]
	}
	for i := 0; i+1 < len(b); i += 2 {
		c := uint16(b[i]) | uint16(b[i+1])<<8
		if c == 9 || c == 10 || c == 13 || (c >= 32 && c < 0x250 && c != 0x7F) {
			run = append(run, c)
		} else {
			flush()
		}
		if sb.Len() > 2<<20 {
			break
		}
	}
	flush()
	return sb.String()
}
