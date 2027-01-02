package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func jsonText(v any) string { b, _ := json.MarshalIndent(v, "", "  "); return string(b) + "\n" }

// writeAgentConfig prepares what the agents read: the `web` command (normal mode), the offline
// library tool (offline mode), Pi's settings and Claude Code's own clean settings folder.
func writeAgentConfig() {
	model, ctx, port := apiModel(), readInt(runf("llama.ctx"), 65536), enginePort()
	maxOut := ctx / 8
	if maxOut > 8192 {
		maxOut = 8192
	}
	allow := []string{"mcp__library", "Read", "Glob", "Grep"}
	mcp := map[string]any{"mcpServers": map[string]any{}}
	if isOffline() {
		mcp = map[string]any{"mcpServers": map[string]any{"library": map[string]any{"command": cliPath(), "args": []string{"mcp-library"}}}}
	} else {
		writeWebWrapper(cliPath())
		// Searching is free. Opening a page asks, as in any Claude Code: with reading pre-approved, a
		// planted instruction could otherwise read a file and send it out without a question.
		allow = append(allow, "Bash(web search:*)", "Bash(web check)")
	}
	writeFile(ai("mcp.json"), jsonText(mcp))
	writeFile(own("pi-agent", "mcp.json"), jsonText(mcp))
	writeFile(own("pi-agent", "models.json"), jsonText(map[string]any{"providers": map[string]any{"kit": map[string]any{
		"baseUrl": fmt.Sprintf("http://127.0.0.1:%d/v1", port), "api": "openai-completions", "apiKey": "local",
		"models": []map[string]any{{"id": model, "contextWindow": ctx, "maxTokens": maxOut}}}}}))
	cc := own("claude-config")
	if !exists(filepath.Join(cc, ".claude.json")) {
		writeFile(filepath.Join(cc, ".claude.json"), `{ "hasCompletedOnboarding": true, "theme": "dark", "autoUpdates": false }`+"\n")
	}
	// reading and searching never needs a confirmation; the kit's own files cannot be edited
	// (everything on the drive except home/, where the user's work folder is)
	deny := []string{}
	if es, err := os.ReadDir(kitDir); err == nil {
		for _, e := range es {
			p := absRule(kit(e.Name()))
			switch {
			case e.Name() == "home" || strings.HasPrefix(e.Name(), "._"):
			case e.IsDir():
				deny = append(deny, "Edit("+p+"/**)")
			default:
				deny = append(deny, "Edit("+p+")")
			}
		}
	}
	// reading is never asked about, so the places where keys and passwords live are closed
	for _, p := range []string{"~/.ssh/**", "~/.aws/**", "~/.gnupg/**", "~/.kube/**", "~/.config/gh/**", "~/.config/gcloud/**", "~/.azure/**",
		"~/.docker/config.json", "~/.netrc", "~/.npmrc", "~/.pypirc", "~/.git-credentials", "~/Library/Keychains/**",
		"~/AppData/Roaming/Microsoft/Credentials/**", "//**/.env", "//**/.env.*", "~/**/.env", "~/**/.env.*", "**/.env", "**/.env.*", absRule(ai("run")) + "/**"} {
		deny = append(deny, "Read("+p+")")
	}
	writeFile(filepath.Join(cc, "settings.json"), jsonText(map[string]any{"permissions": map[string]any{
		"allow": allow, "deny": deny, "defaultMode": "default"},
		"skipDangerousModePermissionPrompt": true}))
}

// kitLabel names a work folder by its place on the drive ("home/workspace"), which is the same on
// every computer. "" for a folder that is not on the drive.
func kitLabel(wd string) string {
	rel, err := filepath.Rel(kitDir, wd)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return ""
	}
	return filepath.ToSlash(rel)
}

var notPlain = regexp.MustCompile(`[^A-Za-z0-9]`)

// driveName is the one name under which an agent files the sessions (and Claude Code its memory) of
// a work folder on the drive. The agents would name them after the folder's full path, and the drive
// has another path on every system (/Volumes/NAME, E:\, /media/...); with this name there is one
// copy, found from each of them. "" for a folder that is not on the drive.
func driveName(wd string) string {
	label := kitLabel(wd)
	if label == "" {
		return ""
	}
	return "drive-" + notPlain.ReplaceAllString(label, "-")
}

// claudeProject returns that name for Claude Code, and moves there once what an earlier version
// filed under the full path on this system.
func claudeProject(wd string) string {
	name := driveName(wd)
	if name == "" {
		return ""
	}
	projects := own("claude-config", "projects")
	if old := filepath.Join(projects, notPlain.ReplaceAllString(wd, "-")); isDir(old) && !exists(filepath.Join(projects, name)) {
		os.Rename(old, filepath.Join(projects, name))
	}
	return name
}

// absRule writes a path the way Claude Code's permission rules want a full path: "//Users/me/x",
// and on Windows "//c/Users/me/x" for C:\Users\me\x.
func absRule(p string) string {
	p = filepath.ToSlash(p)
	if len(p) >= 2 && p[1] == ':' {
		return "//" + strings.ToLower(p[:1]) + p[2:]
	}
	return "/" + p
}

// ensureReady makes sure a model is running and answering (starting the recommended one when none is).
func ensureReady() error {
	if modelState() == "off" {
		name := ""
		if r := recommended(); r != nil {
			name = r.Name
		}
		if m := resolve(name); m != nil && !m.have() {
			if !askYes(fmt.Sprintf("%s is not on the drive yet. Download it (%s)?", m.Fam, gbText(sumBytes(m.missing())))) {
				return fmt.Errorf("no model is running; start one from the Pocketmind page first")
			}
		}
		return follow(startModelJob(name)) // waits until it answers, and starts the library in offline mode
	}
	if err := waitReady(nil, 15*time.Minute); err != nil {
		return err
	}
	if isOffline() {
		startKiwix(nil)
	}
	return nil
}

// defaultWorkdir: a workspace folder on this computer, when no folder was given.

// instructions returns what an agent is told on top of its own instructions: how to search the web
// (normal mode) or how to use the offline library (offline mode).
func instructions() string {
	if isOffline() {
		b, _ := os.ReadFile(kit("catalog", "OFFLINE.md"))
		return string(b) + "\n\nThe Pocketmind folder is: " + kitDir + "\n"
	}
	b, _ := os.ReadFile(kit("catalog", "ONLINE.md"))
	return string(b)
}
func defaultWorkdir() string {
	os.MkdirAll(own("workspace"), 0o755)
	return own("workspace")
}

func pathWith(dir string) string { return dir + string(os.PathListSeparator) + os.Getenv("PATH") }

func setEnv(env []string, kv ...string) []string {
	for i := 0; i+1 < len(kv); i += 2 {
		pre := kv[i] + "="
		var out []string
		for _, e := range env {
			if !strings.HasPrefix(strings.ToUpper(e), strings.ToUpper(pre)) {
				out = append(out, e)
			}
		}
		env = append(out, pre+kv[i+1])
	}
	return env
}

func dropEnv(env []string, name string) []string {
	var out []string
	for _, e := range env {
		if !strings.HasPrefix(strings.ToUpper(e), strings.ToUpper(name)+"=") {
			out = append(out, e)
		}
	}
	return out
}

// runInTerminal runs a program in this terminal and waits for it.
func runInTerminal(dir string, env []string, name string, args ...string) error {
	c := exec.Command(name, args...)
	c.Stdin, c.Stdout, c.Stderr, c.Dir, c.Env = os.Stdin, os.Stdout, os.Stderr, dir, env
	return c.Run()
}

// runClaude: Claude Code on the local model. mode: ask | edit | auto.
func runClaude(wd, mode string, extra []string) error {
	if err := followed("Claude Code", installClaude); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		if err := ensureGitWindows(); err != nil {
			return err
		}
	}
	if err := ensureReady(); err != nil {
		return err
	}
	writeAgentConfig()
	if wd == "" {
		wd = defaultWorkdir()
	}
	if !isDir(wd) {
		return fmt.Errorf("folder not found: %s", wd)
	}
	model, ctx := apiModel(), readInt(runf("llama.ctx"), 65536)
	maxOut := ctx / 8
	if maxOut > 8192 {
		maxOut = 8192
	}
	pm := "default"
	switch mode {
	case "edit":
		pm = "acceptEdits"
	case "auto":
		pm = "bypassPermissions"
	}
	env := dropEnv(os.Environ(), "ANTHROPIC_API_KEY")
	env = setEnv(env,
		"CLAUDE_CONFIG_DIR", own("claude-config"),
		"ANTHROPIC_BASE_URL", fmt.Sprintf("http://127.0.0.1:%d", enginePort()), "ANTHROPIC_AUTH_TOKEN", "local-offline",
		"ANTHROPIC_MODEL", model, "ANTHROPIC_SMALL_FAST_MODEL", model, "ANTHROPIC_DEFAULT_OPUS_MODEL", model,
		"ANTHROPIC_DEFAULT_SONNET_MODEL", model, "ANTHROPIC_DEFAULT_HAIKU_MODEL", model, "CLAUDE_CODE_SUBAGENT_MODEL", model,
		"CLAUDE_CODE_MAX_CONTEXT_TOKENS", strconv.Itoa(ctx), "CLAUDE_CODE_MAX_OUTPUT_TOKENS", strconv.Itoa(maxOut),
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC", "1", "DISABLE_AUTOUPDATER", "1", "DISABLE_TELEMETRY", "1", "DISABLE_ERROR_REPORTING", "1",
		"ENABLE_TOOL_SEARCH", "false", "CLAUDE_CODE_DISABLE_BUNDLED_SKILLS", "1", "CLAUDE_CODE_DISABLE_WORKFLOWS", "1")
	if name := claudeProject(wd); name != "" {
		// Not in Claude Code's documentation; read from the program and tried (2.1.352): sessions and
		// memory go to projects/<this name> instead of a name made from the folder's path.
		env = setEnv(env, "CLAUDE_CODE_PROJECT_DIR_NAME", name)
	}
	if gb := `C:\Program Files\Git\bin\bash.exe`; runtime.GOOS == "windows" && exists(gb) {
		env = setEnv(env, "CLAUDE_CODE_GIT_BASH_PATH", gb)
	}
	// Only the six core tools: far fewer instructions for the model to read, so answers start sooner.
	// --allow-dangerously-skip-permissions puts "bypass permissions" in the Shift+Tab cycle.
	args := []string{"--tools", "Bash,Read,Edit,Write,Glob,Grep", "--permission-mode", pm, "--allow-dangerously-skip-permissions", "--mcp-config", ai("mcp.json")}
	note := "offline mode: library on the drive, no internet"
	if !isOffline() { // normal mode: a general assistant with web search
		note = "web search on"
		env = setEnv(env, "PATH", pathWith(ai("web-bin")))
	} else { // offline mode: the library tool, and the kit folder readable for its guides
		args = append(args, "--add-dir", kitDir)
	}
	args = append(args, "--append-system-prompt", instructions())
	args = append(args, extra...)
	if len(extra) == 0 {
		fmt.Printf("  Claude Code · local model %s · %s, no account · /exit to come back\n", readTrim(runf("llama.model")), note)
		fmt.Println("  Shift+Tab switches modes. 'bypass permissions' = never confirm.")
	}
	return runInTerminal(wd, env, claudeBin(), args...)
}

// runPi: Pi (pi.dev), a small and fast agent. It does not ask before it runs commands.
func runPi(wd string, extra []string) error {
	if err := followed("Pi", func(j *Job) error {
		if err := installPi(j); err != nil {
			return err
		}
		installPiTools(j)
		return nil
	}); err != nil {
		return err
	}
	if err := ensureReady(); err != nil {
		return err
	}
	writeAgentConfig()
	if wd == "" {
		wd = defaultWorkdir()
	}
	if !isDir(wd) {
		return fmt.Errorf("folder not found: %s", wd)
	}
	env := setEnv(os.Environ(), "PI_CODING_AGENT_DIR", own("pi-agent"), "PI_OFFLINE", "1") // PI_OFFLINE: no requests to pi.dev
	args := []string{"--model", "kit/" + apiModel()}
	if name := driveName(wd); name != "" { // a folder on the drive: its sessions in one place on every system
		args = append(args, "--session-dir", own("pi-agent", "sessions", name))
	}
	note := "offline mode: library on the drive, no internet"
	path := pathWith(ai("tools")) // fd and ripgrep
	if !isOffline() {
		note = "web search on"
		path = ai("web-bin") + string(os.PathListSeparator) + path
	}
	env = setEnv(env, "PATH", path)
	writeFile(own("pi-agent", "instructions.md"), instructions())
	args = append(args, "--append-system-prompt", own("pi-agent", "instructions.md"))
	args = append(args, extra...)
	if len(extra) == 0 {
		fmt.Printf("  Pi · local model %s · %s, no account · /quit or Ctrl+D to come back\n", readTrim(runf("llama.model")), note)
		fmt.Println("  Pi does not ask before it runs commands or changes files in the folder it is opened in.")
	}
	return runInTerminal(wd, env, piBin(), args...)
}

// ensureGitWindows: Claude Code on Windows needs Git for Windows (for its shell).
func ensureGitWindows() error {
	if exists(`C:\Program Files\Git\bin\bash.exe`) {
		return nil
	}
	fmt.Println("  Claude Code needs Git for Windows. Downloading its installer; Windows may ask for permission.")
	if err := followed("Git for Windows", func(j *Job) error {
		p, err := ensureSoft("git-windows", "", j)
		if err != nil {
			return err
		}
		j.say("installing Git for Windows")
		exec.Command(p, "/VERYSILENT", "/NORESTART", "/SP-").Run()
		return nil
	}); err != nil {
		return err
	}
	if !exists(`C:\Program Files\Git\bin\bash.exe`) {
		return fmt.Errorf("Git for Windows was not installed; use Pi or the chat page instead of Claude Code")
	}
	return nil
}
