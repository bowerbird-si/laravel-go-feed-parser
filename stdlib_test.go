package feedparser_test

import (
	"os/exec"
	"strings"
	"testing"
)

// TestCoreIsFrameworkFree verifies that the root feedparser package and its
// entire transitive dependency graph contain only Go standard library packages,
// golang.org/x/net, and golang.org/x/text (never go.laravel.com or other
// third-party packages).
func TestCoreIsFrameworkFree(t *testing.T) {
	cmd := exec.Command("go", "list", "-f", `{{join .Deps "\n"}}`, ".")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list deps failed: %v\n%s", err, out)
	}
	for _, dep := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		dep = strings.TrimSpace(dep)
		if dep == "" {
			continue
		}
		// Stdlib packages have no dot in the first path segment.
		firstSeg := dep
		if idx := strings.IndexByte(dep, '/'); idx >= 0 {
			firstSeg = dep[:idx]
		}
		if !strings.ContainsRune(firstSeg, '.') {
			continue
		}
		if strings.HasPrefix(dep, "golang.org/x/net/") || dep == "golang.org/x/net" ||
			strings.HasPrefix(dep, "golang.org/x/text/") || dep == "golang.org/x/text" ||
			strings.HasPrefix(dep, "github.com/bowerbird-si/laravel-go-feed-parser") {
			continue
		}
		t.Errorf("core package transitively depends on disallowed package %q", dep)
	}
}
