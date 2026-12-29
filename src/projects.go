package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"unicode"
	"unicode/utf8"
)

const fileLimit = 128 << 10
const projectLimit = 2 << 20
const maxFiles = 256
const maxFolders = 128
const projectMarker = "Gon workspace v1\n"

type project struct {
	Name    string            `json:"name"`
	Folder  string            `json:"folder"`
	Files   map[string]string `json:"files"`
	Dirs    []string          `json:"dirs"`
	Rev     string            `json:"rev"`
	Undo    bool              `json:"undo"`
	Skipped int               `json:"skipped"`
}
type projectOp struct {
	Action, Name, Path, Rev, Batch string
	Rendered                       string
	Files                          map[string]string
	Query                          string
	StartLine, EndLine             int
	OldText, NewText               string
}
type fileEntry struct {
	Path  string `json:"path"`
	Lines int    `json:"lines"`
	Bytes int    `json:"bytes"`
}
type searchMatch struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text"`
}
type checkpoint struct {
	before       project
	after, batch string
}
type studio struct {
	sync.Mutex
	external *os.Root
	extID    string
	undo     checkpoint
	view     *preview
}

func validSegment(s string) bool {
	if s == "" || len(s) > 90 || s[0] == '.' || s[0] == ' ' || strings.TrimRight(s, " .") != s || !filepath.IsLocal(s) {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) && !strings.ContainsRune("_-. ()", r) {
			return false
		}
	}
	return true
}
func validPath(s string, file bool) bool {
	if !fs.ValidPath(s) || len(s) > 180 || strings.Count(s, "/") > 8 {
		return false
	}
	for _, item := range strings.Split(s, "/") {
		if !validSegment(item) {
			return false
		}
	}
	if !file {
		return true
	}
	switch strings.ToLower(path.Ext(s)) {
	case ".py", ".html", ".css", ".js", ".mjs", ".cjs", ".json", ".md", ".txt", ".csv", ".svg", ".ts", ".tsx", ".jsx", ".go", ".yml", ".yaml", ".sql", ".toml", ".xml":
		return true
	}
	return false
}
func plain(info os.FileInfo) bool {
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return info.Mode()&os.ModeSymlink == 0 && (!ok || data.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT == 0)
}
func sub(root *os.Root, name string) (*os.Root, error) {
	info, err := root.Lstat(name)
	if err != nil || !info.IsDir() || !plain(info) {
		return nil, errors.New("Thư mục không tồn tại hoặc là liên kết.")
	}
	return root.OpenRoot(name)
}
func projectsRoot() (*os.Root, error) {
	parent, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	if err = parent.Mkdir("Projects", 0700); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	return sub(parent, "Projects")
}

// Create the empty working-tree layout of git init -b main. No external
// executable, Git hooks, user configuration or credentials are needed.
func initRepo(r *os.Root) error {
	for _, d := range []string{".git/objects/info", ".git/objects/pack", ".git/refs/heads", ".git/refs/tags"} {
		if err := r.MkdirAll(d, 0700); err != nil {
			return err
		}
	}
	for n, data := range map[string]string{
		".git/HEAD":         "ref: refs/heads/main\n",
		".git/config":       "[core]\n\trepositoryformatversion = 0\n\tfilemode = false\n\tbare = false\n\tignorecase = true\n\tsymlinks = false\n",
		".git/info/exclude": "__pycache__/\n*.pyc\nnode_modules/\n.env\n.venv/\n",
	} {
		if err := r.MkdirAll(path.Dir(n), 0700); err != nil {
			return err
		}
		if err := r.WriteFile(n, []byte(data), 0600); err != nil {
			return err
		}
	}
	return r.WriteFile(".git/gon-project", []byte(projectMarker), 0600)
}
func managed(r *os.Root) bool {
	git, err := sub(r, ".git")
	if err != nil {
		return false
	}
	defer git.Close()
	s, err := git.Lstat("gon-project")
	if err != nil || !plain(s) || !s.Mode().IsRegular() || s.Size() != int64(len(projectMarker)) {
		return false
	}
	b, err := git.ReadFile("gon-project")
	return err == nil && string(b) == projectMarker
}
func snapshot(r *os.Root, name string) (project, error) {
	p := project{Name: name, Folder: r.Name(), Files: map[string]string{}, Dirs: []string{}}
	total := 0
	err := fs.WalkDir(r.FS(), ".", func(n string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if n == "." {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") || strings.EqualFold(d.Name(), "__pycache__") || strings.EqualFold(d.Name(), "node_modules") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		info, err := r.Lstat(n)
		if err != nil || !plain(info) {
			return errors.New("Dự án chứa liên kết không được hỗ trợ.")
		}
		if info.IsDir() {
			if !validPath(n, false) || len(p.Dirs) >= maxFolders {
				return errors.New("Tên thư mục không hợp lệ hoặc quá nhiều thư mục.")
			}
			p.Dirs = append(p.Dirs, n)
			return nil
		}
		if !info.Mode().IsRegular() || !validPath(n, true) {
			return nil
		}
		if info.Size() > fileLimit || !utf8.ValidString(n) || path.Base(n) == "package-lock.json" {
			p.Skipped++
			return nil
		}
		if len(p.Files) >= maxFiles {
			return errors.New("Hơn 256 tệp. Hãy mở một thư mục con.")
		}
		f, err := r.Open(n)
		if err != nil {
			return err
		}
		b, err := io.ReadAll(io.LimitReader(f, fileLimit+1))
		f.Close()
		if err != nil {
			return err
		}
		total += len(b)
		if len(b) > fileLimit || total > projectLimit || !utf8.Valid(b) {
			return errors.New("Dự án vượt 2 MiB hoặc tệp không phải UTF-8.")
		}
		p.Files[n] = string(b)
		return nil
	})
	if err != nil {
		return p, err
	}
	b, _ := json.Marshal([]any{p.Files, p.Dirs})
	p.Rev = fmt.Sprintf("%x", sha256.Sum256(b))
	return p, nil
}
func validateEdit(p project, changes map[string]string, folder string) error {
	total := 0
	names := map[string]string{}
	files := map[string]bool{}
	for n, data := range p.Files {
		names[strings.ToLower(n)] = n
		files[n] = true
		total += len(data)
	}
	for _, n := range p.Dirs {
		names[strings.ToLower(n)] = n
	}
	check := func(n string, file bool) error {
		if !validPath(n, file) {
			return fmt.Errorf("Đường dẫn hoặc đuôi tệp không hợp lệ: %s", n)
		}
		for part := n; part != "."; part = path.Dir(part) {
			key := strings.ToLower(part)
			isFile := file && part == n
			if old, ok := names[key]; ok && (old != part || files[old] != isFile) {
				return fmt.Errorf("Tên bị trùng: %s", part)
			}
			if key == "node_modules" || strings.HasSuffix(key, "/node_modules") || path.Base(key) == "__pycache__" || path.Base(key) == "package-lock.json" {
				return errors.New("Thư mục được dành riêng.")
			}
			names[key] = part
			if isFile {
				files[part] = true
			}
		}
		return nil
	}
	if folder != "" {
		if err := check(folder, false); err != nil {
			return err
		}
	}
	for n, data := range changes {
		if err := check(n, true); err != nil {
			return err
		}
		if len(data) > fileLimit || strings.IndexByte(data, 0) >= 0 {
			return errors.New("Chỉ nhận tệp văn bản tối đa 128 KiB.")
		}
		total += len(data) - len(p.Files[n])
	}
	if len(files) > maxFiles || len(names)-len(files) > maxFolders || total > projectLimit {
		return errors.New("Dự án vượt giới hạn dung lượng.")
	}
	return nil
}
func replaceText(r *os.Root, n, data string) error {
	if err := r.MkdirAll(path.Dir(n), 0700); err != nil {
		return err
	}
	tmp := path.Join(path.Dir(n), ".gon-"+secret()+".tmp")
	f, err := r.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer r.Remove(tmp)
	_, err = f.WriteString(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return r.Rename(tmp, n)
}
func restore(r *os.Root, from, to project) error {
	for n, old := range to.Files {
		if data, ok := from.Files[n]; !ok || old != data {
			if err := replaceText(r, n, old); err != nil {
				return err
			}
		}
	}
	for n := range from.Files {
		if _, kept := to.Files[n]; !kept {
			if err := r.Remove(n); err != nil {
				return err
			}
		}
	}
	// Only remove empty directories created by this edit.
	for _, n := range slices.Backward(from.Dirs) {
		if !slices.Contains(to.Dirs, n) {
			_ = r.Remove(n)
		}
	}
	return nil
}
func (s *studio) apply(r *os.Root, p project, x projectOp) error {
	if p.Rev != x.Rev {
		return errors.New("Tệp đã thay đổi trên đĩa. Hãy tải lại dự án trước khi lưu.")
	}
	if x.Action == "undo" {
		if p.Name != s.undo.before.Name || p.Rev != s.undo.after {
			return errors.New("Không thể hoàn tác phiên bản này.")
		}
		if err := restore(r, p, s.undo.before); err != nil {
			return err
		}
		s.undo = checkpoint{}
		return nil
	}
	if x.Action == "delete_file" {
		if x.Path == "" || len(x.Files) > 0 {
			return errors.New("Thiếu đường dẫn tệp cần xóa.")
		}
		if !validPath(x.Path, true) {
			return fmt.Errorf("Đường dẫn hoặc đuôi tệp không hợp lệ: %s", x.Path)
		}
		if _, exists := p.Files[x.Path]; !exists {
			return fmt.Errorf("Không tìm thấy tệp: %s", x.Path)
		}
		info, err := r.Lstat(x.Path)
		if err != nil || !plain(info) || !info.Mode().IsRegular() {
			return fmt.Errorf("Không thể xóa tệp không hợp lệ: %s", x.Path)
		}
		return r.Remove(x.Path)
	}
	if x.Action == "patch" {
		if x.Path == "" {
			return errors.New("Thiếu đường dẫn tệp.")
		}
		if x.OldText == "" {
			return errors.New("Thiếu đoạn mã cần thay.")
		}
		orig, exists := p.Files[x.Path]
		if !exists {
			return fmt.Errorf("Không tìm thấy tệp: %s", x.Path)
		}
		useCRLF := strings.Contains(orig, "\r\n")
		normOrig := strings.ReplaceAll(orig, "\r\n", "\n")
		normOld := strings.ReplaceAll(x.OldText, "\r\n", "\n")
		normNew := strings.ReplaceAll(x.NewText, "\r\n", "\n")
		count := strings.Count(normOrig, normOld)
		if count == 0 {
			return fmt.Errorf("Không tìm thấy đoạn mã cần thay trong %s", x.Path)
		}
		if count > 1 {
			return fmt.Errorf("Đoạn mã xuất hiện nhiều lần trong %s. Hãy thêm ngữ cảnh để xác định duy nhất.", x.Path)
		}
		updated := strings.Replace(normOrig, normOld, normNew, 1)
		if useCRLF {
			updated = strings.ReplaceAll(updated, "\n", "\r\n")
		}
		if err := validateEdit(p, map[string]string{x.Path: updated}, ""); err != nil {
			return err
		}
		return replaceText(r, x.Path, updated)
	}
	if x.Action == "mkdir" {
		if x.Path == "" || len(x.Files) > 0 {
			return errors.New("Thiếu tên thư mục.")
		}
	} else if x.Action != "write" || len(x.Files) == 0 || x.Path != "" {
		return errors.New("Yêu cầu ghi không hợp lệ.")
	}
	if err := validateEdit(p, x.Files, x.Path); err != nil {
		return err
	}
	if x.Action == "mkdir" {
		return r.MkdirAll(x.Path, 0700)
	}
	for n := range x.Files {
		if _, exists := p.Files[n]; !exists {
			if _, err := r.Lstat(n); !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("Không ghi đè tệp chưa đọc: %s", n)
			}
		}
	}
	written := []string{}
	for n, data := range x.Files {
		if err := replaceText(r, n, data); err != nil {
			// Roll back only our completed writes, leaving unrelated edits intact.
			for _, done := range written {
				current, readErr := r.ReadFile(done)
				if readErr != nil || string(current) != x.Files[done] {
					return errors.New("Có thay đổi đồng thời. Hãy tải lại và kiểm tra các tệp.")
				}
				if old, existed := p.Files[done]; existed {
					readErr = replaceText(r, done, old)
				} else {
					readErr = r.Remove(done)
				}
				if readErr != nil {
					return errors.New("Lưu chưa hoàn chỉnh. Hãy tải lại và kiểm tra các tệp.")
				}
			}
			return err
		}
		written = append(written, n)
	}
	return nil
}
func (s *studio) request(x projectOp) (any, error) {
	if x.Action == "focusPicker" || x.Action == "cancelPicker" {
		return showPicker(x.Action == "cancelPicker"), nil
	}
	if x.Action == "pick" {
		dir, err := chooseFolder()
		if err != nil || dir == "" {
			return nil, err
		}
		s.Lock()
		defer s.Unlock()
		return s.attach(dir)
	}
	s.Lock()
	defer s.Unlock()
	if x.Action == "read" && strings.HasPrefix(x.Name, "@") && (s.external == nil || x.Name != s.extID) {
		return s.reopen(x.Name)
	}
	if s.external != nil && x.Name == s.extID && x.Action != "create" && x.Action != "list" {
		return s.handle(s.external, x)
	}
	root, err := projectsRoot()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if x.Action == "list" {
		entries, err := fs.ReadDir(root.FS(), ".")
		if err != nil {
			return nil, err
		}
		names := []string{}
		for _, d := range entries {
			if !d.IsDir() || !validSegment(d.Name()) {
				continue
			}
			r, err := sub(root, d.Name())
			if err != nil {
				continue
			}
			if managed(r) {
				names = append(names, d.Name())
			}
			r.Close()
		}
		return names, nil
	}
	if !validSegment(x.Name) {
		return nil, errors.New("Tên dự án không hợp lệ. Dùng chữ, số, dấu cách, gạch ngang hoặc gạch dưới.")
	}
	if x.Action == "create" {
		if err := root.Mkdir(x.Name, 0700); err != nil {
			if errors.Is(err, fs.ErrExist) {
				return nil, errors.New("Tên dự án đã tồn tại. Hãy chọn tên khác.")
			}
			return nil, err
		}
	}
	r, err := sub(root, x.Name)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	if x.Action == "create" {
		if err := initRepo(r); err != nil {
			return nil, err
		}
	}
	if !managed(r) {
		return nil, errors.New("Chỉ mở dự án được tạo bằng Gọn.")
	}
	return s.handle(r, x)
}
func splitLines(data string) []string {
	if data == "" {
		return []string{}
	}
	norm := strings.ReplaceAll(data, "\r\n", "\n")
	norm = strings.ReplaceAll(norm, "\r", "\n")
	norm = strings.TrimSuffix(norm, "\n")
	return strings.Split(norm, "\n")
}
func (s *studio) handle(r *os.Root, x projectOp) (any, error) {
	p, err := snapshot(r, x.Name)
	if err != nil {
		return nil, err
	}
	switch x.Action {
	case "create", "read":
	case "list_files":
		paths := make([]string, 0, len(p.Files))
		for n := range p.Files {
			paths = append(paths, n)
		}
		slices.Sort(paths)
		files := make([]fileEntry, 0, len(paths))
		for _, n := range paths {
			data := p.Files[n]
			files = append(files, fileEntry{Path: n, Lines: len(splitLines(data)), Bytes: len(data)})
		}
		return map[string]any{
			"name":    p.Name,
			"folder":  p.Folder,
			"rev":     p.Rev,
			"skipped": p.Skipped,
			"dirs":    p.Dirs,
			"files":   files,
		}, nil
	case "read_file":
		data, ok := p.Files[x.Path]
		if !ok {
			return nil, fmt.Errorf("Không tìm thấy tệp: %s", x.Path)
		}
		fullPath := filepath.Join(p.Folder, filepath.FromSlash(x.Path))
		lines := splitLines(data)
		total := len(lines)
		start := max(1, x.StartLine)
		if total == 0 || start > total {
			end := total
			if total == 0 {
				end = 0
			}
			return map[string]any{
				"folder":     p.Folder,
				"path":       x.Path,
				"fullPath":   fullPath,
				"totalLines": total,
				"startLine":  start,
				"endLine":    end,
				"truncated":  false,
				"content":    "",
			}, nil
		}
		end := x.EndLine
		if end <= 0 {
			end = start + 119
		}
		maxEnd := min(start+119, total)
		if end < start {
			end = start
		}
		if end > maxEnd {
			end = maxEnd
		}
		return map[string]any{
			"folder":     p.Folder,
			"path":       x.Path,
			"fullPath":   fullPath,
			"totalLines": total,
			"startLine":  start,
			"endLine":    end,
			"truncated":  end < total,
			"content":    strings.Join(lines[start-1:end], "\n"),
		}, nil
	case "search":
		q := strings.TrimSpace(x.Query)
		if len(q) == 0 || len(q) > 200 {
			return nil, errors.New("Từ khóa tìm kiếm cần từ 1 đến 200 ký tự.")
		}
		qLower := strings.ToLower(q)
		prefix := strings.TrimSuffix(strings.TrimSpace(x.Path), "/")
		paths := make([]string, 0, len(p.Files))
		for n := range p.Files {
			if prefix != "" && n != prefix && !strings.HasPrefix(n, prefix+"/") {
				continue
			}
			paths = append(paths, n)
		}
		slices.Sort(paths)
		matches := []searchMatch{}
		totalMatches := 0
		truncated := false
		for _, n := range paths {
			for i, line := range splitLines(p.Files[n]) {
				if !strings.Contains(strings.ToLower(line), qLower) {
					continue
				}
				totalMatches++
				if len(matches) < 40 {
					text := strings.TrimSpace(line)
					if runes := []rune(text); len(runes) > 200 {
						text = string(runes[:200])
					}
					matches = append(matches, searchMatch{Path: n, Line: i + 1, Text: text})
				} else {
					truncated = true
				}
			}
		}
		return map[string]any{
			"folder":       p.Folder,
			"query":        q,
			"totalMatches": totalMatches,
			"truncated":    truncated,
			"matches":      matches,
		}, nil
	case "preview":
		if x.Rendered != "" && x.Path == "index.html" && len(x.Rendered) <= fileLimit {
			p.Files[x.Path] = x.Rendered
		}
		if x.Rev != p.Rev {
			return nil, errors.New("Tệp đã thay đổi, hãy tải lại dự án.")
		}
		if _, ok := p.Files[x.Path]; !ok || !strings.HasSuffix(strings.ToLower(x.Path), ".html") {
			return nil, errors.New("Thiếu tệp HTML.")
		}
		s.view = &preview{secret(), p.Files}
		return s.view.url(x.Path), nil
	case "write", "mkdir", "patch", "delete_file", "undo":
		before := p
		if err = s.apply(r, p, x); err != nil {
			return nil, err
		}
		p, err = snapshot(r, x.Name)
		if err != nil {
			return nil, err
		}
		if x.Action != "undo" && before.Rev != p.Rev {
			if x.Batch == "" || x.Batch != s.undo.batch || s.undo.after != before.Rev || s.undo.before.Name != x.Name {
				s.undo = checkpoint{before: before, batch: x.Batch}
			}
			s.undo.after = p.Rev
		}
	default:
		return nil, errors.New("Thao tác không hợp lệ.")
	}
	p.Undo = p.Name == s.undo.before.Name && p.Rev == s.undo.after
	return p, nil
}
