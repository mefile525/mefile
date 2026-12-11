package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

type snapshot struct {
	Existed bool
	Data    []byte
	Mode    uint32
	After   string
	Ready   bool
}

func configFile() string {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		h, _ := os.UserHomeDir()
		home = filepath.Join(h, ".codex")
	}
	return filepath.Join(home, "config.toml")
}
func configBytes(path string) ([]byte, os.FileMode, bool, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, 0600, false, nil
	}
	if err != nil {
		return nil, 0, false, err
	}
	if !info.Mode().IsRegular() {
		return nil, 0, false, errors.New("配置文件须为普通文件")
	}
	data, err := os.ReadFile(path)
	return data, info.Mode().Perm(), true, err
}
func configHash(data []byte, existed bool) string {
	sum := sha256.Sum256(append([]byte{boolByte(existed)}, data...))
	return hex.EncodeToString(sum[:])
}
func boolByte(b bool) byte {
	if b {
		return 1
	}
	return 0
}
func backupConfig(path string) (string, error) {
	data, mode, exists, err := configBytes(path)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(filepath.Dir(path), ".ai-doctor-backups")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("备份目录不可用")
	}
	file, err := os.OpenFile(filepath.Join(dir, time.Now().UTC().Format("20060102T150405.000000000")+".json"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	defer file.Close()
	err = json.NewEncoder(file).Encode(snapshot{Existed: exists, Data: data, Mode: uint32(mode)})
	if err == nil {
		err = file.Sync()
	}
	return file.Name(), err
}
func atomicFile(path string, data []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".ai-doctor-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(mode); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
func finishBackup(path, backup string) error {
	b, err := os.ReadFile(backup)
	if err != nil {
		return err
	}
	var s snapshot
	if err = json.Unmarshal(b, &s); err != nil {
		return err
	}
	data, _, exists, err := configBytes(path)
	if err != nil {
		return err
	}
	s.Ready = true
	s.After = configHash(data, exists)
	b, err = json.Marshal(s)
	if err != nil {
		return err
	}
	return atomicFile(backup, b, 0600)
}
func restoreConfig(path string) error {
	files, err := filepath.Glob(filepath.Join(filepath.Dir(path), ".ai-doctor-backups", "*.json"))
	if err != nil || len(files) == 0 {
		return errors.New("没有可恢复的配置备份")
	}
	backup := files[len(files)-1]
	raw, err := os.ReadFile(backup)
	if err != nil {
		return err
	}
	var s snapshot
	if err = json.Unmarshal(raw, &s); err != nil {
		return err
	}
	if !s.Ready {
		return errors.New("最近一次配置操作未完成，请先检查备份文件")
	}
	current, _, exists, err := configBytes(path)
	if err != nil {
		return err
	}
	if configHash(current, exists) != s.After {
		return errors.New("配置已被其他程序修改，已保留现状。请先另行备份并核对差异")
	}
	if s.Existed {
		err = atomicFile(path, s.Data, os.FileMode(s.Mode)&0777)
	} else if exists {
		err = os.Remove(path)
	}
	if err != nil {
		return err
	}
	// Remove only the consumed snapshot, so the next restore can undo the previous change.
	return os.Remove(backup)
}
func sameConfig(path string, before []byte, exists bool) bool {
	after, _, present, err := configBytes(path)
	return err == nil && present == exists && bytes.Equal(before, after)
}
