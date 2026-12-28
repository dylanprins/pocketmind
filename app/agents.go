package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func selfPath() string { return cliPath() }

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
		mcp = map[string]any{"mcpServers": map[string]any{"library": map[string]any{"command": selfPath(), "args": []string{"mcp-library"}}}}
	} else {
		writeWebWrapper(selfPath())
		allow = append(allow, "Bash(web search:*)", "Bash(web read:*)", "Bash(web check)")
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
			p := "/" + filepath.ToSlash(kit(e.Name())) // "//Volumes/..." = from the root of the disk
			switch {
			case e.Name() == "home" || strings.HasPrefix(e.Name(), "._"):
			case e.IsDir():
				deny = append(deny, "Edit("+p+"/**)")
			default:
				deny = append(deny, "Edit("+p+")")
			}
		}
	}
	writeFile(filepath.Join(cc, "settings.json"), jsonText(map[string]any{"permissions": map[string]any{
		"allow": allow, "deny": deny, "defaultMode": "default"},
		"skipDangerousModePermissionPrompt": true}))
}

// ensureReady makes sure a model is running and answering (starting the recommended one when none is).
func ensureReady(name string) error {
	if modelState() == "off" {
		if name == "" {
			if r := recommended(); r != nil {
				name = r.Name
			}
		}
		fmt.Println("  Starting", name, "...")
		if _, err := startModel(name, nil); err != nil {
			return err
		}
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
	if err := installClaude(nil); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		if err := ensureGitWindows(); err != nil {
			return err
		}
	}
	if err := ensureReady(""); err != nil {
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
	} else { // offline mode: the library tool, and the kit folder readable for its Dutch sites and guides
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
	if err := installPi(nil); err != nil {
		return err
	}
	installPiTools(nil)
	if err := ensureReady(""); err != nil {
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
	p, err := ensureSoft("git-windows", "", nil)
	if err != nil {
		return err
	}
	exec.Command(p, "/VERYSILENT", "/NORESTART", "/SP-").Run()
	if !exists(`C:\Program Files\Git\bin\bash.exe`) {
		return fmt.Errorf("Git for Windows was not installed; use Pi or the chat page instead of Claude Code")
	}
	return nil
}
