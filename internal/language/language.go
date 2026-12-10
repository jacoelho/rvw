// Package language names the languages rvw recognises and decides a file's language from its
// path. Highlighting (REQ-HL-001) and interface derivation (REQ-API-001) share this one identity.
package language

import (
	"iter"
	"path"
	"strings"
)

// ID is a language. None is a file of no recognised language.
type ID uint8

// Languages.
const (
	None ID = iota
	Go
	GoTemplate
	JavaScript // JavaScript with JSX
	TypeScript
	TSX
	Shell
	Makefile
	Markdown
	Rust
	HCL
	JSON // JSON with comments
	YAML
	TOML
	Python
	Dockerfile
	CSS
	SQL
)

var names = [...]string{
	None:       "",
	Go:         "go",
	GoTemplate: "go-template",
	JavaScript: "javascript",
	TypeScript: "typescript",
	TSX:        "tsx",
	Shell:      "shell",
	Makefile:   "makefile", //nolint:goconst // the name, a file name and a fence word only happen to match
	Markdown:   "markdown",
	Rust:       "rust",
	HCL:        "hcl",
	JSON:       "json",
	YAML:       "yaml",
	TOML:       "toml",
	Python:     "python",
	Dockerfile: "dockerfile", //nolint:goconst // as for makefile
	CSS:        "css",
	SQL:        "sql",
}

// All yields every language but None, in ID order.
func All() iter.Seq[ID] {
	return func(yield func(ID) bool) {
		for id := None + 1; int(id) < len(names); id++ {
			if !yield(id) {
				return
			}
		}
	}
}

// String returns the language's name, or "" for None.
func (id ID) String() string { return names[id] }

// Of returns the language of a file at path p, or None.
func Of(p string) ID {
	base := path.Base(p)
	switch base {
	case "Makefile", "makefile", "GNUmakefile":
		return Makefile
	case ".bashrc", ".bash_profile", ".zshrc", ".zprofile", ".profile":
		return Shell
	case "Dockerfile", "dockerfile", "Containerfile", "containerfile":
		return Dockerfile
	}
	// Dockerfile.dev and similar name a Dockerfile by their prefix.
	if strings.HasPrefix(base, "Dockerfile.") || strings.HasPrefix(base, "Containerfile.") {
		return Dockerfile
	}
	switch strings.ToLower(path.Ext(base)) {
	case ".go":
		return Go
	case ".tmpl", ".gotmpl", ".gohtml":
		return GoTemplate
	case ".js", ".mjs", ".cjs", ".jsx":
		return JavaScript
	case ".ts", ".mts", ".cts":
		return TypeScript
	case ".tsx":
		return TSX
	case ".sh", ".bash", ".zsh":
		return Shell
	case ".mk":
		return Makefile
	case ".md", ".markdown":
		return Markdown
	case ".rs":
		return Rust
	case ".tf", ".tfvars", ".hcl":
		return HCL
	case ".json", ".jsonc":
		return JSON
	case ".yaml", ".yml":
		return YAML
	case ".toml":
		return TOML
	case ".py", ".pyi", ".pyw":
		return Python
	case ".dockerfile", ".containerfile":
		return Dockerfile
	case ".css":
		return CSS
	case ".sql":
		return SQL
	default:
		return None
	}
}

// Fence returns the language a Markdown fence's info word names, or None.
func Fence(word string) ID {
	switch strings.ToLower(word) {
	case "go", "golang":
		return Go
	case "gotmpl", "go-template", "gotemplate", "tmpl":
		return GoTemplate
	case "js", "javascript", "jsx", "mjs", "cjs":
		return JavaScript
	case "ts", "typescript", "mts", "cts":
		return TypeScript
	case "tsx":
		return TSX
	case "sh", "bash", "zsh", "shell":
		return Shell
	case "make", "makefile", "mk":
		return Makefile
	case "md", "markdown":
		return Markdown
	case "rust", "rs":
		return Rust
	case "hcl", "terraform", "tf", "tfvars":
		return HCL
	case "json", "jsonc":
		return JSON
	case "yaml", "yml":
		return YAML
	case "toml":
		return TOML
	case "py", "python", "python3", "pyi":
		return Python
	case "dockerfile", "docker", "containerfile":
		return Dockerfile
	case "css":
		return CSS
	case "sql", "pgsql", "postgresql", "postgres", "mysql", "sqlite", "plpgsql":
		return SQL
	default:
		return None
	}
}
