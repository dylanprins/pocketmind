package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

// The `web` tool the agents use in normal mode: search the web, read a page, check the connection.
// It needs no account and no key: it reads the public result pages of search engines.

const (
	browserUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15"
	botUA     = "PocketmindSearch/1.0 (personal local assistant)"
	readChunk = 6000
)

type hit struct{ Title, URL, Snip string }

// Addresses the web tool never opens: this computer, the local network, and the other ranges that
// are not the public internet.
var notPublic = func() []netip.Prefix {
	var out []netip.Prefix
	for _, p := range []string{"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
		"192.0.0.0/24", "192.0.2.0/24", "192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4",
		"::/128", "::1/128", "64:ff9b:1::/48", "100::/64", "2001:db8::/32", "fc00::/7", "fe80::/10", "ff00::/8"} {
		out = append(out, netip.MustParsePrefix(p))
	}
	return out
}()

var nat64 = netip.MustParsePrefix("64:ff9b::/96")

func blockedIP(ip net.IP) bool {
	a, ok := netip.AddrFromSlice(ip)
	if !ok {
		return true
	}
	a = a.Unmap()
	if nat64.Contains(a) { // an IPv4 address carried inside an IPv6 one: judge the IPv4 address
		b := a.As16()
		a = netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]})
	}
	for _, p := range notPublic {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

var errLocal = fmt.Errorf("that address is on this computer or the local network, which the web tool does not open")

// proxyAddrs: the address of the proxy the user set (HTTPS_PROXY and the like), as "ip:port".
// Only a connection to exactly that address is let through to a local address.
var proxyAddrs = sync.OnceValue(func() map[string]bool {
	out := map[string]bool{}
	for _, k := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy"} {
		v := os.Getenv(k)
		if v == "" {
			continue
		}
		if !strings.Contains(v, "://") {
			v = "http://" + v
		}
		u, err := url.Parse(v)
		if err != nil || u.Hostname() == "" {
			continue
		}
		port := u.Port()
		if port == "" {
			port = map[string]string{"https": "443", "socks5": "1080"}[u.Scheme]
			if port == "" {
				port = "80"
			}
		}
		ips, _ := net.LookupIP(u.Hostname())
		for _, ip := range ips {
			out[net.JoinHostPort(ip.String(), port)] = true
		}
	}
	return out
})

// checkPublicHost refuses a name or address that leads to this computer or the local network.
// Needed when a proxy is used: then the proxy makes the connection and the dial check never sees it.
func checkPublicHost(host string) error {
	if ip := net.ParseIP(host); ip != nil {
		if blockedIP(ip) {
			return errLocal
		}
		return nil
	}
	if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") || strings.HasSuffix(strings.ToLower(host), ".local") {
		return errLocal
	}
	ips, err := net.LookupIP(host)
	if err != nil {
		return err
	}
	for _, ip := range ips {
		if blockedIP(ip) {
			return errLocal
		}
	}
	return nil
}

// publicClient is for addresses the model chose: it refuses to connect to this computer or to the
// local network (checked on the real address of every connection, so also after a redirect or a
// tricky name), so a web page cannot make the model read the router, another program here, or
// Pocketmind itself.
var publicClient = &http.Client{
	Transport: &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{Timeout: 15 * time.Second, Control: func(network, address string, _ syscall.RawConn) error {
			if proxyAddrs()[address] {
				return nil
			}
			host, _, _ := net.SplitHostPort(address)
			if ip := net.ParseIP(host); ip == nil || blockedIP(ip) {
				return errLocal
			}
			return nil
		}}).DialContext,
		TLSHandshakeTimeout: 15 * time.Second,
	},
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return fmt.Errorf("too many redirects")
		}
		return checkPublicHost(req.URL.Hostname())
	},
}

// searchClient is for the search engines: an answer may not send the request on to another site.
// A search engine's shortcut ("!w word" at DuckDuckGo) would otherwise carry the words of a search,
// which the model chooses, to any site.
var searchClient = &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 || req.URL.Hostname() != via[0].URL.Hostname() {
		return fmt.Errorf("the search engine sent the request on to %s", req.URL.Hostname())
	}
	return nil
}}

func webGet(u string, form url.Values, ua string, timeout time.Duration, limit int64) (string, string, error) {
	return webGetWith(&http.Client{}, u, form, ua, timeout, limit)
}

func webGetWith(client *http.Client, u string, form url.Values, ua string, timeout time.Duration, limit int64) (string, string, error) {
	var req *http.Request
	if form != nil {
		req, _ = http.NewRequest("POST", u, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		req, _ = http.NewRequest("GET", u, nil)
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept-Language", "en,nl;q=0.8")
	c := *client
	c.Timeout = timeout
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
	page, _, err := webGetWith(searchClient, "https://html.duckduckgo.com/html/", url.Values{"q": {q}}, browserUA, 20*time.Second, 3<<20)
	if err != nil {
		return nil, err
	}
	return ddgRows(regexp.MustCompile(`(?s)class="result__a"[^>]*href="([^"]+)"[^>]*>(.*?)</a>`).FindAllStringSubmatch(page, -1),
		regexp.MustCompile(`(?s)class="result__snippet"[^>]*>(.*?)</a>`).FindAllStringSubmatch(page, -1)), nil
}

func searchDDGLite(q string) ([]hit, error) {
	page, _, err := webGetWith(searchClient, "https://lite.duckduckgo.com/lite/?q="+url.QueryEscape(q), nil, browserUA, 20*time.Second, 3<<20)
	if err != nil {
		return nil, err
	}
	return ddgRows(regexp.MustCompile(`(?s)href="([^"]+)"[^>]*class=.result-link.[^>]*>(.*?)</a>`).FindAllStringSubmatch(page, -1),
		regexp.MustCompile(`(?s)class=.result-snippet.[^>]*>(.*?)</td>`).FindAllStringSubmatch(page, -1)), nil
}

func searchBing(q string) ([]hit, error) {
	page, _, err := webGetWith(searchClient, "https://www.bing.com/search?q="+url.QueryEscape(q), nil, browserUA, 20*time.Second, 3<<20)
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
		page, _, err := webGetWith(searchClient, "https://"+lang+".wikipedia.org/w/api.php?action=query&list=search&format=json&srlimit=5&srsearch="+url.QueryEscape(q), nil, botUA, 20*time.Second, 1<<20)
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
	text, _, err := webSearchHits(query)
	return text, err
}

// webSearchHits searches and also returns the addresses of the results as a list, so that nobody
// has to pick them out of the text again (where the words of the query stand too).
func webSearchHits(query string) (string, []string, error) {
	var words []string
	for _, w := range strings.Fields(query) { // one line, whatever was sent; and no engine shortcuts
		if w = strings.TrimLeft(w, `!\`); w != "" {
			words = append(words, w)
		}
	}
	query = strings.Join(words, " ")
	if query == "" {
		return "", nil, fmt.Errorf("No results. Try other words.")
	}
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
		var found []string
		fmt.Fprintf(&b, "Search results for: %s   [%s]\n\n", query, e.name)
		for i, h := range res {
			if i == 8 {
				break
			}
			found = append(found, h.URL)
			s := h.Snip
			s = cutText(s, 300)
			fmt.Fprintf(&b, "%d. %s\n   %s\n   %s\n\n", i+1, h.Title, h.URL, s)
		}
		b.WriteString(`Read a page with: web read "<address>"` + "\n")
		return b.String(), found, nil
	}
	if allEmpty {
		return "", nil, fmt.Errorf("No results. Try other words.")
	}
	return "", nil, fmt.Errorf("Search failed (no internet, or the search engines refuse automated requests right now):\n  %s\nIf you know an address, read it directly: web read \"<address>\"", strings.Join(errs, "\n  "))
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
	text, _, err := webReadVia(addr, start, nil)
	return text, err
}

// webReadVia reads a page and also returns the addresses it links to. With follow, a page may only
// send the reader on where follow agrees.
func webReadVia(addr string, start int, follow func(from, to *url.URL) bool) (string, []string, error) {
	if strings.IndexFunc(addr, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return "", nil, fmt.Errorf("that is not a web address (there is a space in it)")
	}
	if !regexp.MustCompile(`(?i)^https?://`).MatchString(addr) {
		addr = "https://" + addr
	}
	u, perr := url.Parse(addr)
	if perr != nil {
		return "", nil, fmt.Errorf("%s is not a web address", addr)
	}
	// scheme and site are sent in lower case, as they were compared
	if i := strings.Index(addr, u.Host); i >= 0 {
		addr = strings.ToLower(addr[:i+len(u.Host)]) + addr[i+len(u.Host):]
	}
	if u.User != nil {
		return "", nil, fmt.Errorf("addresses with a user name or password in them are not opened")
	}
	if err := checkPublicHost(u.Hostname()); err != nil {
		return "", nil, fmt.Errorf("Could not open %s: %v", addr, err)
	}
	client := publicClient
	if follow != nil {
		c := *publicClient
		c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			if req.URL.User != nil || !follow(via[len(via)-1].URL, req.URL) {
				return fmt.Errorf("the page sends on to %s, which was not allowed", req.URL.Hostname())
			}
			return publicClient.CheckRedirect(req, via)
		}
		client = &c
	}
	page, ctype, err := webGetWith(client, addr, nil, browserUA, 20*time.Second, 3<<20)
	if err != nil {
		return "", nil, fmt.Errorf("Could not open %s: %v", addr, err)
	}
	if !strings.Contains(ctype, "html") && !strings.Contains(ctype, "text") && !strings.Contains(ctype, "json") && !strings.Contains(ctype, "xml") {
		return "", nil, fmt.Errorf("%s is not a text page (type: %s). It cannot be read here.", addr, ctype)
	}
	text, shown := page, ""
	var links []string
	if strings.Contains(ctype, "html") {
		text = pageText(page)
		if links = pageLinks(page, addr); len(links) > 0 && start == 0 {
			shown = "\n\nLinks on this page:\n" + strings.Join(links, "\n")
		}
	}
	return textPart("Page: "+addr, text, start, readChunk, func(end int) string {
		return fmt.Sprintf("Continue with: web read \"%s\" %d", addr, end)
	}) + shown, links, nil
}

var hrefRe = regexp.MustCompile(`(?i)<a\s[^>]*href\s*=\s*["']([^"'#][^"']*)["']`)

// pageLinks lists where a page links to (at most 30 addresses), so the reader can follow one.
func pageLinks(page, base string) []string {
	b, err := url.Parse(base)
	if err != nil {
		return nil
	}
	seen, out := map[string]bool{}, []string{}
	for _, m := range hrefRe.FindAllStringSubmatch(dropRe.ReplaceAllString(page, " "), -1) {
		u, err := b.Parse(html.UnescapeString(strings.TrimSpace(m[1])))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			continue
		}
		u.Fragment = ""
		if s := u.String(); !seen[s] && s != base {
			seen[s] = true
			if out = append(out, s); len(out) == 30 {
				break
			}
		}
	}
	return out
}

// textPart gives one part of a long text, with where it is in the whole and how to get the next
// part. start comes from the model, so anything is possible.
func textPart(head, text string, start, size int, next func(end int) string) string {
	r := []rune(text)
	if start < 0 {
		start = 0
	}
	if start > len(r) {
		start = len(r)
	}
	end := min(start+size, len(r))
	out := fmt.Sprintf("%s\nCharacters %d-%d of %d\n\n%s", head, start, end, len(r), string(r[start:end]))
	if end < len(r) {
		out += "\n\n[More text follows. " + next(end) + "]"
	}
	return out
}

// cutText shortens s to at most n bytes without splitting a character.
func cutText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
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
