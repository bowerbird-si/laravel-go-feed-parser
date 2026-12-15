package feedparser_test

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

// TestCoreIsFrameworkFree verifies using `go list -json` metadata that the root
// feedparser package and its entire transitive dependency graph contain only Go
// standard library packages, golang.org/x/net, and golang.org/x/text.
func TestCoreIsFrameworkFree(t *testing.T) {
	depsCmd := exec.Command("go", "list", "-f", `{{join .Deps "\n"}}`, ".")
	depsOut, err := depsCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list deps failed: %v\n%s", err, depsOut)
	}
	var deps []string
	for _, line := range strings.Split(strings.TrimSpace(string(depsOut)), "\n") {
		if s := strings.TrimSpace(line); s != "" {
			deps = append(deps, s)
		}
	}
	args := append([]string{"list", "-json"}, deps...)
	metaCmd := exec.Command("go", args...)
	metaOut, err := metaCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list -json deps failed: %v\n%s", err, metaOut)
	}

	type pkgInfo struct {
		ImportPath string
		Standard   bool
		Module     *struct {
			Path string
		}
	}
	dec := json.NewDecoder(strings.NewReader(string(metaOut)))
	for dec.More() {
		var info pkgInfo
		if err := dec.Decode(&info); err != nil {
			t.Fatalf("decode go list json: %v", err)
		}
		if info.Standard {
			continue
		}
		modPath := ""
		if info.Module != nil {
			modPath = info.Module.Path
		}
		switch modPath {
		case "golang.org/x/net", "golang.org/x/text", "github.com/bowerbird-si/laravel-go-feed-parser":
			continue
		default:
			t.Errorf("core package transitively depends on disallowed package %q (module %q)", info.ImportPath, modPath)
		}
	}
}
