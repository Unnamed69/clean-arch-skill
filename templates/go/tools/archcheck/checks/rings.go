package checks

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// FileInfo is one parsed hand-written *.go file (never _test.go, never under a generated dir).
type FileInfo struct {
	AbsPath string
	Rel     string // POSIX-relative to RepoRoot
	Ring    string // ring name, "__entrypoint__" (CmdDir), or "__unregistered__"
	File    *ast.File
	Imports []ImportEdge
	Lines   []string // raw source lines, 0-indexed (Lines[0] == line 1) — for Finding.What text
}

// LineText returns the trimmed source text of a 1-based line number, or "" out of range.
func (fi *FileInfo) LineText(line int) string {
	if line < 1 || line > len(fi.Lines) {
		return ""
	}
	return strings.TrimSpace(fi.Lines[line-1])
}

// ImportEdge is one import statement in a file.
type ImportEdge struct {
	Path string // e.g. "example.com/app/internal/domain/entities" or "net/http"
	Line int
}

// Ctx parses every hand-written *.go file under Config.SrcRoot (plus Config.CmdDir) ONCE and
// answers the small set of questions every check needs: which ring a path belongs to, its parsed
// AST, its import edges. Generated dirs, IgnoredTopDirs and _test.go files are excluded
// everywhere (mirrors the Python kit's Ctx).
type Ctx struct {
	RepoRoot   string
	Config     Config
	ModulePath string
	FSet       *token.FileSet

	files []*FileInfo
	byRel map[string]*FileInfo
}

// NewCtx builds a Ctx: reads go.mod for the module path (or Config.ModulePathOverride), then
// parses every eligible *.go file.
func NewCtx(repoRoot string, cfg Config) (*Ctx, error) {
	modulePath := cfg.ModulePathOverride
	if modulePath == "" {
		mp, err := readModulePath(filepath.Join(repoRoot, "go.mod"))
		if err != nil {
			return nil, err
		}
		modulePath = mp
	}

	ctx := &Ctx{
		RepoRoot:   repoRoot,
		Config:     cfg,
		ModulePath: modulePath,
		FSet:       token.NewFileSet(),
		byRel:      map[string]*FileInfo{},
	}
	if err := ctx.load(); err != nil {
		return nil, err
	}
	return ctx, nil
}

func readModulePath(goModPath string) (string, error) {
	data, err := os.ReadFile(goModPath)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module")), nil
		}
	}
	return "", nil
}

func (c *Ctx) load() error {
	roots := []string{c.Config.SrcRoot}
	if c.Config.CmdDir != "" {
		roots = append(roots, c.Config.CmdDir)
	}
	for _, root := range roots {
		absRoot := filepath.Join(c.RepoRoot, root)
		info, err := os.Stat(absRoot)
		if err != nil || !info.IsDir() {
			continue
		}
		err = filepath.WalkDir(absRoot, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			rel, _ := filepath.Rel(c.RepoRoot, path)
			rel = filepath.ToSlash(rel)
			if c.isGenerated(rel) {
				return nil
			}
			src, rerr := os.ReadFile(path)
			if rerr != nil {
				return rerr
			}
			f, perr := parser.ParseFile(c.FSet, path, src, parser.ParseComments)
			if perr != nil {
				return perr
			}
			fi := &FileInfo{AbsPath: path, Rel: rel, File: f, Lines: strings.Split(string(src), "\n")}
			fi.Ring = c.ringOfRel(rel)
			for _, imp := range f.Imports {
				p := strings.Trim(imp.Path.Value, `"`)
				line := c.FSet.Position(imp.Pos()).Line
				fi.Imports = append(fi.Imports, ImportEdge{Path: p, Line: line})
			}
			c.files = append(c.files, fi)
			c.byRel[rel] = fi
			return nil
		})
		if err != nil {
			return err
		}
	}
	sort.Slice(c.files, func(i, j int) bool { return c.files[i].Rel < c.files[j].Rel })
	return nil
}

func (c *Ctx) isGenerated(rel string) bool {
	relToSrc := strings.TrimPrefix(strings.TrimPrefix(rel, c.Config.SrcRoot), "/")
	for _, g := range c.Config.GeneratedDirs {
		if relToSrc == g || strings.HasPrefix(relToSrc, g+"/") {
			return true
		}
	}
	return false
}
