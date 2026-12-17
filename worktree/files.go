// File listing, pure-Go directory tree, Chroma syntax highlighting,
// repository discovery (WalkRepos/DiscoverRepos), and pure-Go copy helpers.
package worktree

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
)

// FileMode chooses which file category ListFiles returns.
type FileMode int

const (
	// FilesNormal lists non-hidden tracked and untracked non-ignored files.
	FilesNormal FileMode = iota
	// FilesHidden lists hidden (dot-prefixed segment) non-ignored files.
	FilesHidden
	// FilesIgnored lists git-ignored files.
	FilesIgnored
)

// ListIgnored returns git-ignored relative file paths inside main.
func ListIgnored(main string) ([]string, error) {
	out, err := exec.Command("git", "-C", main, "ls-files", "--others", "--ignored", "--exclude-standard", "-z").Output() //nolint:gosec // invokes git on local repository
	if err != nil {
		return nil, fmt.Errorf("listing ignored files: %w", err)
	}
	return splitNullPaths(out), nil
}

// ListDirty returns modified, added, or untracked non-ignored relative file
// paths inside dir.
func ListDirty(dir string) ([]string, error) {
	out, err := exec.Command("git", "-C", dir, "status", "--porcelain=v1", "-z", "--untracked-files=all").Output() //nolint:gosec // invokes git on local repository
	if err != nil {
		return nil, fmt.Errorf("listing dirty files: %w", err)
	}
	var paths []string
	parts := bytes.Split(out, []byte{0})
	for i := 0; i < len(parts); i++ {
		entry := string(parts[i])
		if len(entry) < 4 {
			continue
		}
		code, p := entry[:2], entry[3:]
		if strings.Contains(code, "R") || strings.Contains(code, "C") {
			i++ // porcelain -z emits original path as next NUL entry
		}
		if strings.Contains(code, "D") {
			continue
		}
		paths = append(paths, p)
	}
	return paths, nil
}

// CreateBundle writes a git bundle containing rev (or HEAD when empty) to outPath.
func CreateBundle(repo, rev, outPath string) error {
	if rev == "" {
		rev = "HEAD"
	}
	_, err := Git(repo, "bundle", "create", outPath, rev)
	return err
}

// OriginURL returns the origin remote URL of dir, or "" when none is configured.
func OriginURL(dir string) string {
	u, err := Git(dir, "remote", "get-url", "origin")
	if err != nil {
		return ""
	}
	return u
}

var slugRe = regexp.MustCompile(`[:/]([^/:]+)/([^/]+?)(?:\.git)?/?$`)

// RepoSlug returns a clean "<owner>/<repo>" path segment derived from originURL,
// falling back to "local/<fallbackName>" when no remote owner can be parsed.
func RepoSlug(originURL, fallbackName string) string {
	if m := slugRe.FindStringSubmatch(strings.TrimSpace(originURL)); m != nil {
		owner := sanitizeSegment(m[1])
		repo := sanitizeSegment(m[2])
		if owner != "" && repo != "" {
			return owner + "/" + repo
		}
	}
	return "local/" + sanitizeSegment(fallbackName)
}

func isSlugChar(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || strings.ContainsRune("-_.", r)
}

func sanitizeSegment(s string) string {
	var b strings.Builder
	for _, r := range s {
		if isSlugChar(r) {
			b.WriteRune(r)
		}
	}
	return strings.Trim(b.String(), ".")
}

// CopyRelPaths copies relative files and symlinks from srcRoot into dstRoot in
// pure Go without requiring rsync.
func CopyRelPaths(srcRoot, dstRoot string, relPaths []string) error {
	for _, rel := range relPaths {
		if err := copyOnePath(srcRoot, dstRoot, rel); err != nil {
			return err
		}
	}
	return nil
}

func copyOnePath(srcRoot, dstRoot, rel string) error {
	src := filepath.Join(srcRoot, rel)
	dst := filepath.Join(dstRoot, rel)
	info, err := os.Lstat(src)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	if info.IsDir() {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		_ = os.Remove(dst)
		return os.Symlink(target, dst)
	}
	return copyRegularFile(src, dst, info.Mode().Perm())
}

func copyRegularFile(src, dst string, perm fs.FileMode) error {
	in, err := os.Open(src) //nolint:gosec // copies git-listed file inside local repository
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm) //nolint:gosec // writes copied file inside local worktree
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

// ListFiles lists relative file paths under dir for mode using git ls-files
// when dir is a git repository, or filepath.WalkDir otherwise.
func ListFiles(dir string, mode FileMode) ([]string, error) {
	if _, err := Git(dir, "rev-parse", "--is-inside-work-tree"); err == nil {
		return listGitFiles(dir, mode)
	}
	return listWalkFiles(dir, mode)
}

func listGitFiles(dir string, mode FileMode) ([]string, error) {
	if mode == FilesIgnored {
		return ListIgnored(dir)
	}
	out, err := exec.Command("git", "-C", dir, "ls-files", "--cached", "--others", "--exclude-standard", "-z").Output() //nolint:gosec // invokes git on local repository
	if err != nil {
		return nil, err
	}
	all := splitNullPaths(out)
	var files []string
	for _, f := range all {
		hidden := hasDotSegment(f)
		if (mode == FilesHidden && hidden) || (mode == FilesNormal && !hidden) {
			files = append(files, f)
		}
	}
	return files, nil
}

func matchesFileMode(rel string, mode FileMode) bool {
	hidden := hasDotSegment(rel)
	return (mode == FilesHidden && hidden) || (mode == FilesNormal && !hidden)
}

func listWalkFiles(dir string, mode FileMode) ([]string, error) {
	if mode == FilesIgnored {
		return nil, nil
	}
	var files []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if rel, relErr := filepath.Rel(dir, p); relErr == nil && matchesFileMode(rel, mode) {
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	return files, err
}

func hasDotSegment(rel string) bool {
	for seg := range strings.SplitSeq(filepath.ToSlash(rel), "/") {
		if len(seg) > 1 && seg[0] == '.' {
			return true
		}
	}
	return false
}

func splitNullPaths(raw []byte) []string {
	var paths []string
	for part := range bytes.SplitSeq(raw, []byte{0}) {
		if len(part) > 0 {
			paths = append(paths, string(part))
		}
	}
	return paths
}

type treeOpts struct {
	maxDepth   int
	maxEntries int
}

// Tree renders a compact pure-Go directory tree for dir up to maxDepth levels,
// skipping .git and collapsing subdirectories with more than maxEntries items.
func Tree(dir string, maxDepth, maxEntries int) string {
	if maxDepth <= 0 {
		maxDepth = 2
	}
	if maxEntries <= 0 {
		maxEntries = 25
	}
	var b strings.Builder
	b.WriteString(filepath.Base(dir))
	b.WriteByte('\n')
	writeTreeLevel(&b, dir, "", 1, treeOpts{maxDepth: maxDepth, maxEntries: maxEntries})
	return strings.TrimRight(b.String(), "\n")
}

func visibleEntries(dir string) []fs.DirEntry {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]fs.DirEntry, 0, len(entries))
	for _, e := range entries {
		if e.Name() != ".git" && !strings.HasPrefix(e.Name(), ".") {
			out = append(out, e)
		}
	}
	return out
}

func writeTreeLevel(b *strings.Builder, dir, prefix string, depth int, opts treeOpts) {
	filtered := visibleEntries(dir)
	if depth > 1 && len(filtered) > opts.maxEntries {
		fmt.Fprintf(b, "%s└── (%d entries)\n", prefix, len(filtered))
		return
	}
	for i, e := range filtered {
		branch, nextPrefix := treeConnector(prefix, i == len(filtered)-1)
		name := e.Name()
		if e.IsDir() {
			name += "/"
		}
		fmt.Fprintf(b, "%s%s%s\n", prefix, branch, name)
		if e.IsDir() && depth < opts.maxDepth {
			writeTreeLevel(b, filepath.Join(dir, e.Name()), nextPrefix, depth+1, opts)
		}
	}
}

func treeConnector(prefix string, last bool) (branch, nextPrefix string) {
	if last {
		return "└── ", prefix + "    "
	}
	return "├── ", prefix + "│   "
}

// HighlightFile syntax-highlights up to maxLines lines of path with line
// numbers using Chroma. When theme is "" or "terminal16", it maps token
// classes onto the terminal's 16 ANSI colors so previews automatically match
// the active Rex theme; any other value selects a named Chroma style with
// 24-bit color output.
func HighlightFile(path string, maxLines int, theme string) (string, error) {
	if maxLines <= 0 {
		maxLines = 500
	}
	raw, err := readFirstLines(path, maxLines)
	if err != nil {
		return "", err
	}
	lexer := lexers.Match(path)
	if lexer == nil {
		lexer = lexers.Analyse(raw)
	}
	if lexer == nil {
		lexer = lexers.Fallback
	}
	lexer = chroma.Coalesce(lexer)

	formatter, style := chromaFormatterAndStyle(theme)
	it, err := lexer.Tokenise(nil, raw)
	if err != nil {
		return numberLines(raw), nil
	}
	var buf bytes.Buffer
	if err := formatter.Format(&buf, style, it); err != nil {
		return numberLines(raw), nil
	}
	return numberLines(buf.String()), nil
}

func chromaFormatterAndStyle(theme string) (chroma.Formatter, *chroma.Style) {
	if theme == "" || theme == "terminal16" {
		f := formatters.Get("terminal16")
		s := styles.Get("ansi")
		if s == nil {
			s = styles.Fallback
		}
		return f, s
	}
	f := formatters.Get("terminal16m")
	s := styles.Get(theme)
	if s == nil {
		s = styles.Fallback
	}
	return f, s
}

func readFirstLines(path string, maxLines int) (string, error) {
	f, err := os.Open(path) //nolint:gosec // reads user-selected local file for popup preview
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	var b strings.Builder
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for n := 0; n < maxLines && sc.Scan(); n++ {
		if n > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(sc.Text())
	}
	if err := sc.Err(); err != nil && !errors.Is(err, bufio.ErrTooLong) {
		return "", err
	}
	return b.String(), nil
}

func numberLines(text string) string {
	lines := strings.Split(text, "\n")
	width := len(fmt.Sprintf("%d", len(lines)))
	for i, l := range lines {
		lines[i] = fmt.Sprintf("\x1b[38;5;8m%*d │\x1b[0m %s", width, i+1, l)
	}
	return strings.Join(lines, "\n")
}

var skipRepoDirs = map[string]bool{
	"Library":      true,
	"node_modules": true,
	"go":           true,
	"Applications": true,
	"Movies":       true,
	"Music":        true,
	"Pictures":     true,
}

type repoWalker struct {
	maxDepth int
	skip     map[string]bool
	seen     map[string]bool
}

// WalkRepos walks roots (up to depth 4, skipping hidden directories, OS/cache
// directories like Library and node_modules, and any names in skipNames) and
// calls found with each top-level subfolder's discovered git repositories as
// soon as that subfolder finishes.
func WalkRepos(roots, skipNames []string, found func([]string)) {
	skip := maps.Clone(skipRepoDirs)
	for _, name := range skipNames {
		if name != "" {
			skip[name] = true
		}
	}
	w := &repoWalker{maxDepth: 4, skip: skip, seen: map[string]bool{}}
	for _, root := range roots {
		w.walkRoot(root, found)
	}
}

func (w *repoWalker) walkRoot(root string, found func([]string)) {
	if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
		if !w.seen[root] {
			w.seen[root] = true
			found([]string{root})
		}
		return
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || w.skip[e.Name()] {
			continue
		}
		var batch []string
		w.walk(filepath.Join(root, e.Name()), 1, &batch)
		if len(batch) > 0 {
			found(batch)
		}
	}
}

// DiscoverRepos walks roots (up to depth 4, skipping hidden and OS/cache dirs)
// and returns every git repository root directory found, sorted by latest
// activity.
func DiscoverRepos(roots []string) []string {
	var repos []string
	WalkRepos(roots, nil, func(batch []string) {
		repos = append(repos, batch...)
	})
	slices.SortStableFunc(repos, func(a, b string) int {
		return Activity(b).Compare(Activity(a))
	})
	return repos
}

func (w *repoWalker) walk(dir string, depth int, out *[]string) {
	if depth > w.maxDepth {
		return
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		if !w.seen[dir] {
			w.seen[dir] = true
			*out = append(*out, dir)
		}
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && !w.skip[e.Name()] {
			w.walk(filepath.Join(dir, e.Name()), depth+1, out)
		}
	}
}
