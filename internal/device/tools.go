package device

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/yeshan333/ios-location-mygo/internal/locales"
)

func augmentedEnv() []string {
	home, _ := os.UserHomeDir()
	extra := []string{
		filepath.Join(home, ".local", "bin"),
		"/opt/homebrew/bin",
		"/usr/local/bin",
		"/usr/bin",
		"/bin",
	}
	env := append([]string(nil), os.Environ()...)
	hasPath := false
	for i, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			env[i] = "PATH=" + strings.Join(extra, ":") + ":" + strings.TrimPrefix(kv, "PATH=")
			hasPath = true
		}
	}
	if !hasPath {
		env = append(env, "PATH="+strings.Join(extra, ":"))
	}
	env = append(env, "NO_COLOR=1", "TERM=dumb", "PYTHONUNBUFFERED=1")
	return env
}

func findPymobiledevice3() (string, []string, error) {
	home, _ := os.UserHomeDir()
	candidates := []string{
		filepath.Join(home, ".local", "bin", "pymobiledevice3"),
		"/opt/homebrew/bin/pymobiledevice3",
		"/usr/local/bin/pymobiledevice3",
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, nil, nil
		}
	}
	if p, err := exec.LookPath("pymobiledevice3"); err == nil {
		return p, nil, nil
	}
	uvxCandidates := []string{
		filepath.Join(home, ".local", "bin", "uvx"),
		"/opt/homebrew/bin/uvx",
	}
	for _, p := range uvxCandidates {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, []string{"pymobiledevice3"}, nil
		}
	}
	if p, err := exec.LookPath("uvx"); err == nil {
		return p, []string{"pymobiledevice3"}, nil
	}
	return "", nil, errors.New(locales.ErrPymobiledeviceMissing())
}
