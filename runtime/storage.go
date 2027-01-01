package runtime

import (
	"crypto/rand"
	"errors"
	"io"
	"os"
	"runtime"
	"unicode/utf8"
)

const saveDirectory = "scratch-go"
const maxSaveBytes = 64 * 1024

var (
	errSaveID        = errors.New("invalid save ID")
	errSaveText      = errors.New("save text is not valid UTF-8")
	errSaveSize      = errors.New("save exceeds 64 KiB")
	errSaveStorage   = errors.New("save storage unavailable")
	errSaveRead      = errors.New("cannot read save")
	errSaveWrite     = errors.New("cannot write save")
	browserReadSave  func(string) (string, error)
	browserWriteSave func(string, string) error
)

func validSaveID(id string) bool {
	if len(id) == 0 || len(id) > 48 {
		return false
	}
	for index := 0; index < len(id); index++ {
		letter := id[index]
		if (letter >= 'a' && letter <= 'z') || (letter >= '0' && letter <= '9') ||
			(index != 0 && (letter == '_' || letter == '-')) {
			continue
		}
		return false
	}
	return true
}

func validateSaveText(text string) error {
	if len(text) > maxSaveBytes {
		return errSaveSize
	}
	if !utf8.ValidString(text) {
		return errSaveText
	}
	return nil
}

func readSave(id string) (string, error) {
	if !validSaveID(id) {
		return "", errSaveID
	}
	var text string
	var err error
	if runtime.GOOS == "js" {
		text, err = browserReadSave(id)
	} else {
		text, err = readDiskSave("save-" + id + ".txt")
	}
	if err != nil {
		return "", err
	}
	if err := validateSaveText(text); err != nil {
		return "", err
	}
	return text, nil
}

func writeSave(id, text string) error {
	if !validSaveID(id) {
		return errSaveID
	}
	if err := validateSaveText(text); err != nil {
		return err
	}
	if runtime.GOOS == "js" {
		return browserWriteSave(id, text)
	}
	return writeDiskSave("save-"+id+".txt", text)
}

func openSaveRoot(create bool) (*os.Root, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return nil, errSaveStorage
	}
	if create {
		if err := os.MkdirAll(config, 0700); err != nil {
			return nil, errSaveStorage
		}
	}
	parent, err := os.OpenRoot(config)
	if err != nil {
		if !create && errors.Is(err, os.ErrNotExist) {
			return nil, os.ErrNotExist
		}
		return nil, errSaveStorage
	}
	defer parent.Close()
	if create {
		if err := parent.Mkdir(saveDirectory, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, errSaveStorage
		}
	}
	directory, err := parent.Lstat(saveDirectory)
	if !create && errors.Is(err, os.ErrNotExist) {
		return nil, os.ErrNotExist
	}
	if err != nil || !directory.IsDir() {
		return nil, errSaveStorage
	}
	root, err := parent.OpenRoot(saveDirectory)
	if err != nil {
		return nil, errSaveStorage
	}
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(directory, opened) {
		root.Close()
		return nil, errSaveStorage
	}
	return root, nil
}

func readDiskSave(name string) (string, error) {
	root, err := openSaveRoot(false)
	if err != nil {
		return "", err
	}
	defer root.Close()
	var file *os.File
	for attempts := 0; attempts < 8; attempts++ {
		file, err = openSaveFile(root, name)
		if err != nil {
			return "", err
		}
		if file != nil {
			break
		}
	}
	if file == nil {
		return "", errSaveRead
	}
	defer file.Close()
	contents, err := io.ReadAll(io.LimitReader(file, maxSaveBytes+1))
	if err != nil {
		return "", errSaveRead
	}
	return string(contents), nil
}

func openSaveFile(root *os.Root, name string) (*os.File, error) {
	info, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, os.ErrNotExist
	}
	if err != nil || !info.Mode().IsRegular() {
		return nil, errSaveRead
	}
	file, err := root.Open(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, os.ErrNotExist
	}
	if err != nil {
		return nil, errSaveRead
	}
	opened, err := file.Stat()
	if err != nil || !opened.Mode().IsRegular() {
		file.Close()
		return nil, errSaveRead
	}
	if os.SameFile(info, opened) {
		return file, nil
	}
	latest, err := root.Lstat(name)
	if err == nil && latest.Mode().IsRegular() && os.SameFile(latest, opened) {
		return file, nil
	}
	file.Close()
	return nil, nil
}

func writeDiskSave(name, text string) error {
	root, err := openSaveRoot(true)
	if err != nil {
		return err
	}
	defer root.Close()
	if info, err := root.Lstat(name); (err == nil && !info.Mode().IsRegular()) || (err != nil && !errors.Is(err, os.ErrNotExist)) {
		return errSaveWrite
	}
	temp := ".save-" + rand.Text() + ".tmp"
	file, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return errSaveWrite
	}
	defer root.Remove(temp)
	_, writeErr := io.WriteString(file, text)
	if writeErr == nil {
		writeErr = file.Sync()
	}
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		return errSaveWrite
	}
	if err := root.Rename(temp, name); err != nil {
		return errSaveWrite
	}
	return nil
}
