package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// History and user-selected folders live outside the projects. Only the native
// picker can register an absolute path. Browser requests use opaque handles.
const archiveDir = ".gon-data"
const archiveLimit = 16 << 20

type folderRef struct {
	Path     string `json:"path"`
	Identity string `json:"identity"`
}
type historyOp struct {
	Action, Scope, Version string
	Data                   json.RawMessage
	Settings               json.RawMessage
}
type transcript struct {
	Version string          `json:"version"`
	Data    json.RawMessage `json:"data"`
}
type library struct {
	Active   string          `json:"active"`
	Recent   []string        `json:"recent"`
	Settings json.RawMessage `json:"settings"`
}

func historyRoot() (*os.Root, error) {
	parent, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	if err = parent.Mkdir(archiveDir, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	return sub(parent, archiveDir)
}

func loadJSON(r *os.Root, name string, dst any) error {
	info, err := r.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !plain(info) || !info.Mode().IsRegular() || info.Size() > archiveLimit+65536 {
		return errors.New("Tệp lịch sử không hợp lệ.")
	}
	buf, err := r.ReadFile(name)
	if err != nil {
		return err
	}
	if json.Unmarshal(buf, dst) != nil {
		return errors.New("Không đọc được lịch sử đã lưu. Gọn giữ nguyên bản trên đĩa.")
	}
	return nil
}
func saveJSON(r *os.Root, name string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(b) > archiveLimit+65536 {
		return errors.New("Lịch sử dự án đã đầy. Hãy xuất và xóa bớt các cuộc trò chuyện cũ.")
	}
	return replaceText(r, name, string(b))
}
func folderIdentity(r *os.Root) (string, error) {
	d, err := r.Open(".")
	if err != nil {
		return "", err
	}
	defer d.Close()
	var info syscall.ByHandleFileInformation
	if err = syscall.GetFileInformationByHandle(syscall.Handle(d.Fd()), &info); err != nil {
		return "", err
	}
	return fmt.Sprintf("%08x-%08x%08x", info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow), nil
}
func (f folderRef) id() string {
	return fmt.Sprintf("@%x", sha256.Sum256([]byte(strings.ToLower(f.Path)+"\x00"+f.Identity)))
}
func folderRecord(id string) string {
	return fmt.Sprintf("folder-%x.json", sha256.Sum256([]byte(id)))
}
func lookupFolder(r *os.Root, id string) (folderRef, error) {
	var ref folderRef
	if err := loadJSON(r, folderRecord(id), &ref); err != nil {
		return ref, err
	}
	if ref.Path == "" || ref.id() != id {
		return folderRef{}, errors.New("Chưa chọn thư mục này trên máy. Hãy bấm Mở thư mục.")
	}
	return ref, nil
}
func registerFolder(root *os.Root, dir string) (string, error) {
	identity, err := folderIdentity(root)
	if err != nil {
		return "", err
	}
	ref := folderRef{dir, identity}
	db, err := historyRoot()
	if err != nil {
		return "", err
	}
	defer db.Close()
	return ref.id(), saveJSON(db, folderRecord(ref.id()), ref)
}
func (s *studio) reopen(id string) (project, error) {
	db, err := historyRoot()
	if err != nil {
		return project{}, err
	}
	defer db.Close()
	ref, err := lookupFolder(db, id)
	if err != nil {
		return project{}, err
	}
	return s.attachKnown(ref.Path, id)
}
func (s *studio) history(op historyOp) (any, error) {
	s.Lock()
	defer s.Unlock()
	db, err := historyRoot()
	if err != nil {
		return nil, err
	}
	defer db.Close()
	var index library
	if err = loadJSON(db, "library.json", &index); err != nil {
		return nil, err
	}
	if op.Action == "init" {
		// The browser can display paths but cannot use them as authority.
		folders := map[string]string{}
		for _, k := range index.Recent {
			if strings.HasPrefix(k, "@") {
				if f, e := lookupFolder(db, k); e == nil {
					folders[k] = f.Path
				}
			} else if validSegment(k) {
				folders[k] = filepath.Join(base, "Projects", k)
			}
		}
		return map[string]any{"active": index.Active, "settings": index.Settings, "recent": index.Recent, "folders": folders}, nil
	}
	if op.Scope != "" && !validSegment(op.Scope) {
		if _, err = lookupFolder(db, op.Scope); err != nil {
			return nil, err
		}
	}
	file := fmt.Sprintf("chat-%x.json", sha256.Sum256([]byte(op.Scope)))
	var thread transcript
	if err = loadJSON(db, file, &thread); err != nil {
		return nil, err
	}
	if op.Action == "load" {
		return thread, nil
	}
	if op.Action != "save" || len(op.Data) == 0 || len(op.Data) > archiveLimit || len(op.Settings) > 4096 {
		return nil, errors.New("Không lưu được lịch sử. Mỗi dự án hỗ trợ tối đa 16 MiB hội thoại.")
	}
	if op.Version != thread.Version {
		return nil, errors.New("Lịch sử đã thay đổi ở cửa sổ khác. Xuất cuộc trò chuyện trước khi tải lại.")
	}
	var header struct {
		Chats []json.RawMessage
		ID    string
	}
	if json.Unmarshal(op.Data, &header) != nil || header.ID == "" || len(header.Chats) == 0 {
		return nil, errors.New("Thiếu dữ liệu hội thoại.")
	}
	index.Active = op.Scope
	index.Settings = op.Settings
	if op.Scope != "" {
		index.Recent = append([]string{op.Scope}, slices.DeleteFunc(index.Recent, func(k string) bool { return k == op.Scope })...)
	}
	thread = transcript{secret(), op.Data}
	if err = saveJSON(db, file, thread); err != nil {
		return nil, err
	}
	if err = saveJSON(db, "library.json", index); err != nil {
		return nil, err
	}
	return thread.Version, nil
}
