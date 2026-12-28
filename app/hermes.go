package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

// Hermes Agent (Nous Research, hermesagent.com) is not part of Pocketmind and is never stored on the
// drive: Pocketmind runs Hermes's own official installer when it is first opened, into
// <home>/pocketmind/hermes, and points Hermes at the model that is running.

func hermesDir() string { return ai("hermes") }

func hermesBin() string {
	if runtime.GOOS != "windows" {
		return filepath.Join(hermesDir(), ".local", "bin", "hermes")
	}
	for _, c := range []string{`bin\hermes.cmd`, `bin\hermes.exe`, `hermes-agent\.venv\Scripts\hermes.exe`, `hermes-agent\venv\Scripts\hermes.exe`} {
		if p := filepath.Join(hermesDir(), c); exists(p) {
			return p
		}
	}
	found := ""
	filepath.Walk(hermesDir(), func(p string, st os.FileInfo, err error) error {
		if err == nil && found == "" && !st.IsDir() && (strings.EqualFold(st.Name(), "hermes.exe") || strings.EqualFold(st.Name(), "hermes.cmd")) {
			found = p
		}
		return nil
	})
	return found
}

func hermesInstalled() bool { p := hermesBin(); return p != "" && exists(p) }

func hermesEnv() []string {
	env := setEnv(os.Environ(), "OPENAI_API_KEY", "local")
	if runtime.GOOS == "windows" {
		return setEnv(env, "HERMES_HOME", hermesDir())
	}
	return setEnv(env, "HOME", hermesDir(), "HERMES_HOME", filepath.Join(hermesDir(), ".hermes"))
}

func hx(args ...string) (string, error) {
	c := exec.Command(hermesBin(), args...)
	c.Env = hermesEnv()
	hideWindow(c)
	b, err := c.CombinedOutput()
	return string(b), err
}

func httpGetFile(url, dest string) error {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", userAgent)
	r, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("the server answered %s", r.Status)
	}
	os.MkdirAll(filepath.Dir(dest), 0o755)
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, r.Body)
	return err
}

// installHermes runs Hermes's official installer, with its home folder redirected into the kit's own
// folder on this computer. No background service at login, no browser download.
func installHermes(j *Job) error {
	if hermesInstalled() {
		return nil
	}
	os.MkdirAll(hermesDir(), 0o755)
	log := ai("logs", "hermes-install.log")
	if j != nil {
		j.say("downloading and installing Hermes from hermesagent.com (several minutes, about 6 GB)")
	}
	var err error
	if runtime.GOOS == "windows" {
		ins := filepath.Join(hermesDir(), "install.ps1")
		if err = httpGetFile("https://hermesagent.com/install.ps1", ins); err != nil {
			return fmt.Errorf("could not reach hermesagent.com: %v", err)
		}
		_, err = runLogged(log, hermesEnv(), "powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", ins,
			"-HermesHome", hermesDir(), "-NonInteractive", "-IncludeDesktop", "-SkipBrowser", "-SkipComputerUse", "-NoGatewayService")
	} else {
		ins := filepath.Join(hermesDir(), "install.sh")
		if err = httpGetFile("https://hermesagent.com/install.sh", ins); err != nil {
			return fmt.Errorf("could not reach hermesagent.com: %v", err)
		}
		_, err = runLogged(log, hermesEnv(), "bash", ins, "--non-interactive", "--include-desktop", "--skip-browser", "--skip-computer-use", "--no-gateway-service")
	}
	if !hermesInstalled() {
		return fmt.Errorf("Hermes did not install (details: %s)", log)
	}
	return nil
}

// hermesConfigure points Hermes at the running model. Hermes needs at least 64,000 tokens of context.
func hermesConfigure() error {
	ctx := readInt(runf("llama.ctx"), 65536)
	if ctx < 64000 {
		return fmt.Errorf("Hermes needs a context of at least 64,000 tokens; %s runs with %d. Use a bigger model (qwen4), or Pi for small models", readTrim(runf("llama.model")), ctx)
	}
	for _, kv := range [][2]string{{"model.default", apiModel()}, {"model.provider", "custom"},
		{"model.base_url", fmt.Sprintf("http://127.0.0.1:%d/v1", enginePort())}, {"model.context_length", strconv.Itoa(ctx)}, {"updates.check", "false"}} {
		if o, err := hx("config", "set", kv[0], kv[1]); err != nil {
			return fmt.Errorf("could not write Hermes's settings: %s", lastLines(o, 2))
		}
	}
	return nil
}

var hermesLinkRe = regexp.MustCompile(`http://127\.0\.0\.1:\d+/webapp/launch#ticket=[A-Za-z0-9_-]+`)

// hermesChatLink starts Hermes's chat window service and returns a one-use sign-in link.
func hermesChatLink() (string, error) {
	if err := hermesConfigure(); err != nil {
		return "", err
	}
	o, _ := hx("webapp", "--no-open", "--port", strconv.Itoa(portHermes))
	l := hermesLinkRe.FindAllString(o, -1)
	if len(l) == 0 {
		return "", fmt.Errorf("Hermes did not start its chat window: %s", lastLines(o, 3))
	}
	return l[len(l)-1], nil
}

func hermesRunning() bool { return hermesInstalled() && portOpen(portHermes) }

// stopHermes stops Hermes's helper process; it only touches the copy Pocketmind installed.
func stopHermes() {
	if !hermesRunning() {
		return
	}
	hx("gateway", "stop")
	if runtime.GOOS == "darwin" {
		uid := strconv.Itoa(os.Getuid())
		for _, l := range strings.Split(out("launchctl", "list"), "\n") {
			f := strings.Fields(l)
			if len(f) == 3 && strings.HasPrefix(f[2], "com.nousresearch.hermes.runtime") &&
				strings.Contains(out("launchctl", "print", "gui/"+uid+"/"+f[2]), hermesDir()) {
				exec.Command("launchctl", "bootout", "gui/"+uid+"/"+f[2]).Run()
			}
		}
	}
}

func removeHermes() error {
	stopHermes()
	return os.RemoveAll(hermesDir())
}

// runHermes: Hermes in this terminal.
func runHermes(wd string) error {
	if err := ensureReady(""); err != nil {
		return err
	}
	if err := installHermes(nil); err != nil {
		return err
	}
	if err := hermesConfigure(); err != nil {
		return err
	}
	if wd == "" {
		wd = defaultWorkdir()
	}
	fmt.Printf("  Hermes · local model %s · /quit to come back\n", readTrim(runf("llama.model")))
	return runInTerminal(wd, hermesEnv(), hermesBin())
}
