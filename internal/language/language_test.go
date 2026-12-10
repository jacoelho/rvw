package language_test

import (
	"slices"
	"testing"

	"github.com/jacoelho/rvw/internal/language"
)

func TestOf(t *testing.T) {
	t.Parallel()
	named := map[string]string{
		"main.go": "go", "pkg/sub/file_test.go": "go", "X.GO": "go",
		"page.tmpl": "go-template", "x.gotmpl": "go-template", "x.gohtml": "go-template",
		"app.js": "javascript", "x.mjs": "javascript", "x.cjs": "javascript", "v.jsx": "javascript",
		"web/src/app.ts": "typescript", "x.mts": "typescript", "x.cts": "typescript",
		"web/src/view.tsx": "tsx",
		"script.sh":        "shell", "dir/run.bash": "shell", "x.zsh": "shell", ".bashrc": "shell",
		"Makefile": "makefile", "sub/Makefile": "makefile", "GNUmakefile": "makefile", "rules.mk": "makefile",
		"README.md": "markdown", "docs/x.markdown": "markdown",
		"src/lib.rs": "rust",
		"main.tf":    "hcl", "prod.tfvars": "hcl", "config.hcl": "hcl",
		"data.json": "json", "x.tf.json": "json", "tsconfig.jsonc": "json",
		"ci.yaml": "yaml", ".github/workflows/x.yml": "yaml",
		"Cargo.toml": "toml",
		"tool.py":    "python", "stubs/x.pyi": "python",
		"Dockerfile": "dockerfile", "build/Dockerfile.dev": "dockerfile", "Containerfile": "dockerfile",
		"x.dockerfile": "dockerfile",
		"web/app.css":  "css", "db/schema.sql": "sql",
	}
	none := []string{
		"tool.rb", "x.scss", "x.less", "go.mod", "go.sum", "Dockerfile-old", ".dockerignore", "x.mdx", "x.json5", "Cargo.lock",
		"Makefile.bak", "noext", "dir.go/file.txt", "", ".go.swp",
	}
	for p, want := range named {
		if got := language.Of(p).String(); got != want {
			t.Errorf("Of(%q) = %q, want %q", p, got, want)
		}
	}
	for _, p := range none {
		if id := language.Of(p); id != language.None {
			t.Errorf("Of(%q) = %q, want None", p, id)
		}
	}
}

func TestFence(t *testing.T) {
	t.Parallel()
	for word, want := range map[string]string{
		"go": "go", "Golang": "go", "tsx": "tsx", "sh": "shell", "terraform": "hcl", "postgres": "sql", "docker": "dockerfile",
		"ruby": "", "": "",
	} {
		if got := language.Fence(word).String(); got != want {
			t.Errorf("Fence(%q) = %q, want %q", word, got, want)
		}
	}
}

func TestAllNamesEachLanguageOnce(t *testing.T) {
	t.Parallel()
	var names []string
	for id := range language.All() {
		if id == language.None || id.String() == "" {
			t.Errorf("All yielded %d with name %q; want a named language", id, id)
		}
		names = append(names, id.String())
	}
	if !slices.Contains(names, "go") || !slices.Contains(names, "sql") {
		t.Errorf("All = %q; want go and sql among them", names)
	}
	if sorted := slices.Compact(slices.Sorted(slices.Values(names))); len(sorted) != len(names) {
		t.Errorf("All = %q; want each name once", names)
	}
}
