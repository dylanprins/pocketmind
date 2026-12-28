package main

import (
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

// Machine describes this computer, as far as choosing models and engines needs.
type Machine struct {
	OS       string `json:"os"`
	Chip     string `json:"chip"`
	RAMGB    int    `json:"ramGB"`
	GPU      string `json:"gpu"`
	VRAMGB   int    `json:"vramGB"`
	BudgetGB int    `json:"budgetGB"` // memory a model can use here
	MacGen   int    `json:"-"`        // Apple M-number, 0 when unknown
	MacOSMaj int    `json:"-"`
	MacOSMin int    `json:"-"`
	Vulkan   bool   `json:"-"`
}

var (
	machine     Machine
	machineOnce sync.Once
)

// out runs a small system command and returns what it printed ("" when it is not there or failed).
func out(name string, args ...string) string {
	c := exec.Command(name, args...)
	hideWindow(c) // Windows: no console window flashing up
	b, err := c.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func detectMachine() Machine {
	machineOnce.Do(func() {
		m := Machine{OS: osName()}
		m.RAMGB = int((totalRAM() + (1 << 29)) >> 30)
		m.Chip = cpuName()
		if runtime.GOOS == "darwin" {
			if g := regexp.MustCompile(`^Apple M(\d+)`).FindStringSubmatch(m.Chip); g != nil {
				m.MacGen, _ = strconv.Atoi(g[1])
			}
			v := strings.Split(out("sw_vers", "-productVersion"), ".")
			if len(v) > 0 {
				m.MacOSMaj, _ = strconv.Atoi(v[0])
			}
			if len(v) > 1 {
				m.MacOSMin, _ = strconv.Atoi(v[1])
			}
			m.BudgetGB = m.RAMGB
		} else {
			if name := out("nvidia-smi", "--query-gpu=name", "--format=csv,noheader"); name != "" {
				m.GPU = strings.TrimSpace(strings.Split(name, "\n")[0])
				mb := strings.TrimSpace(strings.Split(out("nvidia-smi", "--query-gpu=memory.total", "--format=csv,noheader,nounits"), "\n")[0])
				if n, err := strconv.Atoi(mb); err == nil {
					m.VRAMGB = (n + 512) / 1024
				}
			}
			m.Vulkan = hasVulkan()
			if m.VRAMGB > 0 {
				m.BudgetGB = m.VRAMGB + m.RAMGB - 6
			} else {
				m.BudgetGB = m.RAMGB
			}
		}
		machine = m
	})
	return machine
}

func (m Machine) line() string {
	switch {
	case m.OS == "mac":
		return "Mac · " + m.Chip + " · " + strconv.Itoa(m.RAMGB) + " GB memory"
	case m.GPU != "":
		return capitalize(m.OS) + " · " + strings.TrimPrefix(m.GPU, "NVIDIA ") + " (" + strconv.Itoa(m.VRAMGB) + " GB) · " + strconv.Itoa(m.RAMGB) + " GB memory"
	default:
		return capitalize(m.OS) + " · " + strconv.Itoa(m.RAMGB) + " GB memory · no NVIDIA graphics card"
	}
}

// Which engines can run on this computer.
func splashSupported() bool {
	m := detectMachine()
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" || m.MacGen < 3 {
		return false
	}
	return m.MacOSMaj > 26 || (m.MacOSMaj == 26 && m.MacOSMin >= 4)
}
func omlxSupported() bool {
	m := detectMachine()
	return runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" && m.MacOSMaj >= 15
}

// llamaVariant is the llama.cpp build for this computer: "-" on a Mac, else cuda, vulkan or cpu.
func llamaVariant() string {
	m := detectMachine()
	if m.OS == "mac" {
		return "-"
	}
	if m.VRAMGB > 0 {
		return "cuda"
	}
	if m.Vulkan {
		return "vulkan"
	}
	return "cpu"
}
