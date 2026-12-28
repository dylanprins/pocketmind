package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The `web` tool the agents use in normal mode: search the web, read a page, check the connection.
// It needs no account and no key: it reads the public result pages of search engines.

const (
	browserUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15"
	botUA     = "PocketmindSearch/1.0 (personal local assistant)"
	readChunk = 6000
)

type hit struct{ Title, URL, Snip string }

func webGet(u string, form url.Values, ua string, timeout time.Duration, limit int64) (string, string, error) {
	var req *http.Request
	if form != nil {
		req, _ = http.NewRequest("POST", u, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		req, _ = http.NewRequest("GET", u, nil)
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept-Language", "en,nl;q=0.8")
	c := http.Client{Timeout: timeout}
	r, err := c.Do(req)
	if err != nil {
		return "", "", err
	}
	defer r.Body.Close()
	if r.StatusCode >= 400 {
		return "", "", fmt.Errorf("the site answered %s", r.Status)
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, limit))
	return string(b), r.Header.Get("Content-Type"), err
}

var (
	tagRe   = regexp.MustCompile(`<[^>]+>`)
	spaceRe = regexp.MustCompile(`\s+`)
)

func stripTags(s string) string {
	return strings.TrimSpace(spaceRe.ReplaceAllString(html.UnescapeString(tagRe.ReplaceAllString(s, " ")), " "))
}

func ddgRows(links [][]string, snips [][]string) []hit {
	var out []hit
	for i, l := range links {
		href := html.UnescapeString(l[1])
		u := href
		if m := regexp.MustCompile(`[?&]uddg=([^&]+)`).FindStringSubmatch(href); m != nil {
			u, _ = url.QueryUnescape(m[1])
		} else if strings.HasPrefix(href, "//") {
			u = "https:" + href
		}
		if strings.Contains(u, "duckduckgo.com/y.js") { // an advertisement
			continue
		}
		s := ""
		if i < len(snips) {
			s = stripTags(snips[i][1])
		}
		out = append(out, hit{stripTags(l[2]), u, s})
	}
	return out
}

func searchDDG(q string) ([]hit, error) {
	page, _, err := webGet("https://html.duckduckgo.com/html/", url.Values{"q": {q}}, browserUA, 20*time.Second, 3<<20)
	if err != nil {
		return nil, err
	}
	return ddgRows(regexp.MustCompile(`(?s)class="result__a"[^>]*href="([^"]+)"[^>]*>(.*?)</a>`).FindAllStringSubmatch(page, -1),
		regexp.MustCompile(`(?s)class="result__snippet"[^>]*>(.*?)</a>`).FindAllStringSubmatch(page, -1)), nil
}

func searchDDGLite(q string) ([]hit, error) {
	page, _, err := webGet("https://lite.duckduckgo.com/lite/?q="+url.QueryEscape(q), nil, browserUA, 20*time.Second, 3<<20)
	if err != nil {
		return nil, err
	}
	return ddgRows(regexp.MustCompile(`(?s)href="([^"]+)"[^>]*class=.result-link.[^>]*>(.*?)</a>`).FindAllStringSubmatch(page, -1),
		regexp.MustCompile(`(?s)class=.result-snippet.[^>]*>(.*?)</td>`).FindAllStringSubmatch(page, -1)), nil
}

func searchBing(q string) ([]hit, error) {
	page, _, err := webGet("https://www.bing.com/search?q="+url.QueryEscape(q), nil, browserUA, 20*time.Second, 3<<20)
	if err != nil {
		return nil, err
	}
	var out []hit
	blocks := strings.Split(page, `<li class="b_algo"`)
	for _, b := range blocks[1:] {
		m := regexp.MustCompile(`(?s)<h2[^>]*>\s*<a[^>]*href="([^"]+)"[^>]*>(.*?)</a>`).FindStringSubmatch(b)
		if m == nil {
			continue
		}
		u := html.UnescapeString(m[1])
		if r := regexp.MustCompile(`[?&]u=a1([A-Za-z0-9_-]+)`).FindStringSubmatch(u); r != nil { // Bing wraps the real address
			if d, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(r[1], "=")); err == nil {
				u = string(d)
			}
		}
		s := ""
		if p := regexp.MustCompile(`(?s)<p[^>]*>(.*?)</p>`).FindStringSubmatch(b); p != nil {
			s = stripTags(p[1])
		}
		out = append(out, hit{stripTags(m[2]), u, s})
	}
	return out, nil
}

func searchWikipedia(q string) ([]hit, error) {
	var out []hit
	for _, lang := range []string{"en", "nl"} {
		page, _, err := webGet("https://"+lang+".wikipedia.org/w/api.php?action=query&list=search&format=json&srlimit=5&srsearch="+url.QueryEscape(q), nil, botUA, 20*time.Second, 1<<20)
		if err != nil {
			return out, err
		}
		var v struct {
			Query struct {
				Search []struct{ Title, Snippet string } `json:"search"`
			} `json:"query"`
		}
		json.Unmarshal([]byte(page), &v)
		for _, h := range v.Query.Search {
			out = append(out, hit{h.Title + " (Wikipedia " + lang + ")", "https://" + lang + ".wikipedia.org/wiki/" + url.PathEscape(strings.ReplaceAll(h.Title, " ", "_")), stripTags(h.Snippet)})
		}
	}
	return out, nil
}

func webSearch(query string) (string, error) {
	engines := []struct {
		name string
		fn   func(string) ([]hit, error)
	}{{"DuckDuckGo", searchDDG}, {"Bing", searchBing}, {"DuckDuckGo lite", searchDDGLite}, {"Wikipedia only (the web search engines gave nothing)", searchWikipedia}}
	var errs []string
	allEmpty := true
	for _, e := range engines { // the first engine that answers wins
		res, err := e.fn(query)
		if err != nil {
			errs = append(errs, e.name+": "+err.Error())
			allEmpty = false
			continue
		}
		if len(res) == 0 {
			errs = append(errs, e.name+": no results")
			continue
		}
		var b strings.Builder
		fmt.Fprintf(&b, "Search results for: %s   [%s]\n\n", query, e.name)
		for i, h := range res {
			if i == 8 {
				break
			}
			s := h.Snip
			if len(s) > 300 {
				s = s[:300]
			}
			fmt.Fprintf(&b, "%d. %s\n   %s\n   %s\n\n", i+1, h.Title, h.URL, s)
		}
		b.WriteString(`Read a page with: web read "<address>"` + "\n")
		return b.String(), nil
	}
	if allEmpty {
		return "", fmt.Errorf("No results. Try other words.")
	}
	return "", fmt.Errorf("Search failed (no internet, or the search engines refuse automated requests right now):\n  %s\nIf you know an address, read it directly: web read \"<address>\"", strings.Join(errs, "\n  "))
}

var (
	dropRe  = regexp.MustCompile(`(?is)<(script|style|noscript|svg|nav|footer|header|form)\b.*?</(script|style|noscript|svg|nav|footer|header|form)>`)
	breakRe = regexp.MustCompile(`(?i)<(br|/p|/div|/li|/h[1-6]|/tr)[^>]*>`)
	blankRe = regexp.MustCompile(`\n\s*\n\s*\n+`)
	hspRe   = regexp.MustCompile(`[ \t]+`)
)

func pageText(page string) string {
	page = dropRe.ReplaceAllString(page, " ")
	page = breakRe.ReplaceAllString(page, "\n")
	t := html.UnescapeString(tagRe.ReplaceAllString(page, " "))
	t = hspRe.ReplaceAllString(t, " ")
	return strings.TrimSpace(blankRe.ReplaceAllString(t, "\n\n"))
}

func webRead(addr string, start int) (string, error) {
	if !regexp.MustCompile(`^https?://`).MatchString(addr) {
		addr = "https://" + addr
	}
	page, ctype, err := webGet(addr, nil, browserUA, 20*time.Second, 3<<20)
	if err != nil {
		return "", fmt.Errorf("Could not open %s: %v", addr, err)
	}
	if !strings.Contains(ctype, "html") && !strings.Contains(ctype, "text") && !strings.Contains(ctype, "json") && !strings.Contains(ctype, "xml") {
		return "", fmt.Errorf("%s is not a text page (type: %s). It cannot be read here.", addr, ctype)
	}
	text := page
	if strings.Contains(ctype, "html") {
		text = pageText(page)
	}
	r := []rune(text)
	if start > len(r) {
		start = len(r)
	}
	end := start + readChunk
	if end > len(r) {
		end = len(r)
	}
	out := fmt.Sprintf("Page: %s\nCharacters %d-%d of %d\n\n%s", addr, start, end, len(r), string(r[start:end]))
	if end < len(r) {
		out += fmt.Sprintf("\n\n[More text follows. Continue with: web read \"%s\" %d]", addr, end)
	}
	return out, nil
}

func webOnline() bool {
	for _, u := range []string{"https://html.duckduckgo.com/html/", "https://www.bing.com/", "https://en.wikipedia.org/wiki/Special:BlankPage"} {
		if _, _, err := webGet(u, nil, browserUA, 6*time.Second, 2000); err == nil {
			return true
		}
	}
	return false
}

func cmdWeb(a []string) int {
	usage := "usage: web search <words> | web read \"<address>\" [start] | web check"
	if len(a) == 0 {
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}
	switch a[0] {
	case "search":
		q := strings.TrimSpace(strings.Join(a[1:], " "))
		if q == "" {
			fmt.Fprintln(os.Stderr, usage)
			return 2
		}
		s, err := webSearch(q)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Print(s)
	case "read":
		if len(a) < 2 {
			fmt.Fprintln(os.Stderr, usage)
			return 2
		}
		start := 0
		if len(a) > 2 {
			start, _ = strconv.Atoi(a[2])
		}
		s, err := webRead(a[1], start)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Println(s)
	case "check":
		if webOnline() {
			fmt.Println("online")
			return 0
		}
		fmt.Println("offline")
		return 1
	default:
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}
	return 0
}
