package cli

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const minGoVersion = "1.22"

type checkResult struct {
	ok    bool
	label string
}

type doctorCheck func() checkResult

func Doctor(projectDir string) int {
	abs, err := filepath.Abs(projectDir)
	if err != nil {
		abs = projectDir
	}

	prevDir, _ := os.Getwd()
	os.Chdir(abs)

	var results []checkResult

	checks := []doctorCheck{
		checkGoVersion,
		checkGovexBinary,
		checkAppGox,
		checkGoMod,
	}

	for _, check := range checks {
		res := check()
		results = append(results, res)
	}

	hasFail := false
	for _, r := range results {
		status := ""
		if r.ok {
			status = "[OK]"
		} else {
			status = "[FAIL]"
			hasFail = true
		}
		fmt.Printf("  %s %s\n", status, r.label)
	}

	os.Chdir(prevDir)

	if hasFail {
		return 1
	}
	return 0
}

func checkGoVersion() checkResult {
	cmd := exec.Command("go", "version")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return checkResult{ok: false, label: "go version: FAIL - go not found on PATH"}
	}
	verStr := strings.TrimSpace(out.String())
	if verStr == "" {
		return checkResult{ok: false, label: "go version: FAIL - empty output"}
	}
	// go version output is like "go version go1.22.3 linux/amd64"
	// or just "go1.22.3"
	fields := strings.Fields(verStr)
	ver := fields[len(fields)-2] // e.g. "go1.22.3" from ["go", "version", "go1.22.3", "linux", "amd64"]
	if !strings.HasPrefix(ver, "go") {
		ver = fields[0]
	}
	ver = strings.TrimPrefix(ver, "go")
	if len(ver) == 0 {
		return checkResult{ok: false, label: "go version: FAIL - cannot parse version"}
	}
	var major, minor int
	_, err := fmt.Sscanf(ver, "%d.%d", &major, &minor)
	if err != nil {
		return checkResult{ok: false, label: fmt.Sprintf("go version: FAIL - cannot parse %q", ver)}
	}
	if major < 1 || (major == 1 && minor < 22) {
		return checkResult{ok: false, label: fmt.Sprintf("go version: WARN - go %s (minimum %s required)", verStr, minGoVersion)}
	}
	return checkResult{ok: true, label: fmt.Sprintf("go version: %s", verStr)}
}

func checkGovexBinary() checkResult {
	cmd := exec.Command("govex", "version")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return checkResult{ok: false, label: "govex binary: FAIL - govex not found on PATH (run `go install ./cmd/govex`)"}
	}
	verStr := strings.TrimSpace(out.String())
	if verStr == "" {
		return checkResult{ok: false, label: "govex binary: FAIL - empty version output"}
	}
	return checkResult{ok: true, label: fmt.Sprintf("govex binary: %s", verStr)}
}

func checkAppGox() checkResult {
	projectDir, err := filepath.Abs(".")
	if err != nil {
		return checkResult{ok: false, label: "_app.gox: FAIL - cannot determine project dir"}
	}

	appGoxPath := filepath.Join(projectDir, "_app.gox")
	if data, err := readFile(appGoxPath); err == nil {
		content := string(data)
		if len(content) > 0 && content[:3] == "mod" {
			return checkResult{ok: true, label: fmt.Sprintf("_app.gox: %s exists and looks valid", appGoxPath)}
		}
		return checkResult{ok: false, label: fmt.Sprintf("_app.gox: %s exists but does not start with 'mod'", appGoxPath)}
	}

	appGoxAlt := filepath.Join(projectDir, "App.gox")
	if data, err := readFile(appGoxAlt); err == nil {
		content := string(data)
		if len(content) > 0 && content[:3] == "mod" {
			return checkResult{ok: true, label: fmt.Sprintf("App.gox: %s exists and looks valid", appGoxAlt)}
		}
		return checkResult{ok: false, label: fmt.Sprintf("App.gox: %s exists but does not start with 'mod'", appGoxAlt)}
	}

	return checkResult{ok: false, label: "_app.gox: FAIL - no _app.gox or App.gox found in project root"}
}

func checkGoMod() checkResult {
	projectDir, err := filepath.Abs(".")
	if err != nil {
		return checkResult{ok: false, label: "go.mod: FAIL - cannot determine project dir"}
	}

	modPath := filepath.Join(projectDir, "go.mod")
	if data, err := readFile(modPath); err == nil {
		text := string(data)
		hasModule := false
		hasGo := false
		for _, line := range strings.Split(text, "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "module ") {
				hasModule = true
			}
			if strings.HasPrefix(trimmed, "go ") {
				hasGo = true
			}
		}
		if hasModule && hasGo {
			return checkResult{ok: true, label: fmt.Sprintf("go.mod: %s valid", modPath)}
		}
		return checkResult{ok: false, label: fmt.Sprintf("go.mod: %s exists but appears malformed", modPath)}
	}

	modGoxPath := filepath.Join(projectDir, "_mod.gox")
	if _, err := readFile(modGoxPath); err == nil {
		return checkResult{ok: true, label: "_mod.gox: exists (go.mod not required for simple projects)"}
	}

	return checkResult{ok: false, label: "go.mod: FAIL - no go.mod or _mod.gox found in project root"}
}

func readFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}