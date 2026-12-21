package whyml

import (
	"fmt"
	"os"
	"path/filepath"
)

func validCore(dir string) bool {
	for _, file := range []string{"channel.mlw", "progress.mlw"} {
		st, err := os.Stat(filepath.Join(dir, file))
		if err != nil || !st.Mode().IsRegular() {
			return false
		}
	}
	return true
}

// Explicit selections never fall back to another copy on error.
func findCore(configured, source string) (string, error) {
	if configured == "" {
		configured = os.Getenv("GPMA_WHYML_CORE")
	}
	if configured != "" {
		if !validCore(configured) {
			return "", fmt.Errorf("invalid WhyML core %q: need channel.mlw and progress.mlw", configured)
		}
		return filepath.Abs(configured)
	}
	exe, _ := os.Executable()
	cwd, _ := os.Getwd()
	for _, start := range []string{filepath.Dir(exe), cwd, filepath.Dir(source)} {
		dir, err := filepath.Abs(start)
		if err != nil {
			continue
		}
		for {
			core := filepath.Join(dir, "whyml", "goroutines", "core")
			if validCore(core) {
				return core, nil
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return "", fmt.Errorf("WhyML core not found: set whyml:core:<dir> or GPMA_WHYML_CORE")
}
