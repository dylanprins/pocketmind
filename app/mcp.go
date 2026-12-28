package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// `pocketmind mcp-library`: the offline library as a tool for the agents (MCP over standard input and
// output). It searches and reads the Kiwix archives through the local library server, which it
// starts when needed. Three tools: library_list, library_search, library_read.

type rpcMsg struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
}

func kiwixURL(path string) string { return fmt.Sprintf("http://127.0.0.1:%d%s", portKiwix, path) }

func libBooks() []string {
	var names []string
	for _, z := range zimFiles() {
		names = append(names, strings.TrimSuffix(filepath.Base(z), ".zim"))
	}
	return names
}

var contentLinkRe = regexp.MustCompile(`(?s)<a href="/content/([^/"]+)/([^"]+)"[^>]*>(.*?)</a>(.*?)(?:<div class="book-title">|</li>)`)

func libSearch(query, book string) (string, error) {
	if err := startKiwix(nil); err != nil {
		return "", err
	}
	u := "/search?pattern=" + url.QueryEscape(query) + "&pageLength=8"
	if book != "" {
		u += "&books.name=" + url.QueryEscape(book)
	}
	page, _, err := webGet(kiwixURL(u), nil, botUA, 60*time.Second, 2<<20)
	if err != nil {
		return "", err
	}
	ms := contentLinkRe.FindAllStringSubmatch(page, -1)
	if len(ms) == 0 {
		return "No results for \"" + query + "\". Search matches words, not meaning: try other or more specific words, or the English term.", nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Library search results for: %s\n\n", query)
	for i, m := range ms {
		art, _ := url.PathUnescape(m[2])
		snip := stripTags(m[4])
		if len(snip) > 260 {
			snip = snip[:260]
		}
		fmt.Fprintf(&b, "%d. %s\n   archive: %s\n   article: %s\n   %s\n\n", i+1, stripTags(m[3]), m[1], art, snip)
	}
	b.WriteString("Read one with library_read (give the archive and the article exactly as shown).\n")
	return b.String(), nil
}

func libRead(book, article string, start int) (string, error) {
	if err := startKiwix(nil); err != nil {
		return "", err
	}
	var parts []string
	for _, s := range strings.Split(article, "/") {
		parts = append(parts, url.PathEscape(s))
	}
	page, _, err := webGet(kiwixURL("/content/"+url.PathEscape(book)+"/"+strings.Join(parts, "/")), nil, botUA, 60*time.Second, 6<<20)
	if err != nil {
		return "", fmt.Errorf("could not read %s from %s: %v", article, book, err)
	}
	r := []rune(pageText(page))
	if start > len(r) {
		start = len(r)
	}
	end := start + 8000
	if end > len(r) {
		end = len(r)
	}
	out := fmt.Sprintf("Article: %s (archive %s)\nCharacters %d-%d of %d\n\n%s", article, book, start, end, len(r), string(r[start:end]))
	if end < len(r) {
		out += fmt.Sprintf("\n\n[More text follows. Call library_read again with start=%d]", end)
	}
	return out, nil
}

func mcpTools() []map[string]any {
	str := map[string]any{"type": "string"}
	return []map[string]any{
		{"name": "library_list", "description": "List the offline library archives on this drive (Wikipedia, medical, veterinary, survival and more).",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
		{"name": "library_search", "description": "Search the offline library. Matches words, not meaning: use specific terms, and the English medical or technical term. Give `archive` (a name from library_list) to search one archive; without it all are searched.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"query": str, "archive": str}, "required": []string{"query"}}},
		{"name": "library_read", "description": "Read an article from the offline library as plain text. `archive` and `article` come from library_search. Long articles come in parts: pass `start` to continue.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"archive": str, "article": str, "start": map[string]any{"type": "integer"}}, "required": []string{"archive", "article"}}},
	}
}

func cmdMCPLibrary() int {
	in := bufio.NewReaderSize(os.Stdin, 1<<20)
	enc := json.NewEncoder(os.Stdout)
	reply := func(id json.RawMessage, result any, errMsg string) {
		m := map[string]any{"jsonrpc": "2.0", "id": id}
		if errMsg != "" {
			m["error"] = map[string]any{"code": -32601, "message": errMsg}
		} else {
			m["result"] = result
		}
		enc.Encode(m)
	}
	for {
		line, err := in.ReadString('\n')
		if strings.TrimSpace(line) != "" {
			var msg rpcMsg
			if json.Unmarshal([]byte(line), &msg) == nil {
				switch msg.Method {
				case "initialize":
					var p struct {
						ProtocolVersion string `json:"protocolVersion"`
					}
					json.Unmarshal(msg.Params, &p)
					if p.ProtocolVersion == "" {
						p.ProtocolVersion = "2024-11-05"
					}
					reply(msg.ID, map[string]any{"protocolVersion": p.ProtocolVersion, "capabilities": map[string]any{"tools": map[string]any{}},
						"serverInfo": map[string]any{"name": "pocketmind-library", "version": Version}}, "")
				case "ping":
					reply(msg.ID, map[string]any{}, "")
				case "tools/list":
					reply(msg.ID, map[string]any{"tools": mcpTools()}, "")
				case "tools/call":
					var p struct {
						Name      string `json:"name"`
						Arguments struct {
							Query, Archive, Article string
							Start                   int
						} `json:"arguments"`
					}
					json.Unmarshal(msg.Params, &p)
					var text string
					var cerr error
					switch p.Name {
					case "library_list":
						text = "Library archives on this drive:\n" + strings.Join(libBooks(), "\n")
					case "library_search":
						text, cerr = libSearch(p.Arguments.Query, p.Arguments.Archive)
					case "library_read":
						text, cerr = libRead(p.Arguments.Archive, p.Arguments.Article, p.Arguments.Start)
					default:
						cerr = fmt.Errorf("unknown tool %s", p.Name)
					}
					if cerr != nil {
						reply(msg.ID, map[string]any{"content": []map[string]any{{"type": "text", "text": "Error: " + cerr.Error()}}, "isError": true}, "")
					} else {
						reply(msg.ID, map[string]any{"content": []map[string]any{{"type": "text", "text": text}}}, "")
					}
				default:
					if len(msg.ID) > 0 { // a request we do not know; notifications get no answer
						reply(msg.ID, nil, "method not found: "+msg.Method)
					}
				}
			}
		}
		if err != nil {
			return 0
		}
	}
}
