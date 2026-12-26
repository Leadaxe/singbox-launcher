package state

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Сохранённые состояния: `<имя>.json` рядом с текущим `state.json` профиля.

const (
	currentFile = "state.json"
	// machineConfigFile — собранный конфиг машины; он лежит в той же папке.
	machineConfigFile = "config.json"
)

// SavedInfo — сохранённое состояние в списке. Name "" — текущее.
type SavedInfo struct {
	Name      string
	Comment   string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// SavedNameTaken — имя занято самим профилем: под ним лежит текущее состояние
// или, у машины, её собранный конфиг.
func SavedNameTaken(name string, machine bool) bool {
	file := strings.ToLower(name + ".json")
	return file == currentFile || machine && file == machineConfigFile
}

// SavedPath — файл сохранённого состояния name в папке профиля dir. Имя может
// не проходить ValidateStateID (файл положили руками), но за пределы папки не
// уводит.
func SavedPath(dir, name string) (string, error) {
	if name == "" || strings.ContainsAny(name, `/\`) || filepath.Base(name) != name {
		return "", fmt.Errorf("invalid state name %q", name)
	}
	return filepath.Join(dir, name+".json"), nil
}

// ListSaved — состояния папки dir, вместе с текущим; порядок — имён файлов.
func ListSaved(dir string, machine bool) ([]SavedInfo, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []SavedInfo
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), ".json")
		current := e.Name() == currentFile
		if e.IsDir() || name == e.Name() || !current && SavedNameTaken(name, machine) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var changed time.Time
		if info, err := e.Info(); err == nil {
			changed = info.ModTime()
		}
		info := savedInfoOf(data, changed)
		if !current {
			info.Name = name
		}
		out = append(out, info)
	}
	return out, nil
}

// savedInfoOf — шапка файла состояния: нынешняя (meta) или прежняя (поля в
// корне). Времени в файле нет — время записи файла.
func savedInfoOf(data []byte, changed time.Time) SavedInfo {
	type header struct {
		Comment   string `json:"comment"`
		CreatedAt string `json:"created_at"`
		UpdatedAt string `json:"updated_at"`
	}
	var file struct {
		header
		Meta header `json:"meta"`
	}
	_ = json.Unmarshal(data, &file)
	first := func(a, b string) string {
		if a != "" {
			return a
		}
		return b
	}
	at := func(text string) time.Time {
		if t, err := time.Parse(time.RFC3339, text); err == nil {
			return t
		}
		return changed
	}
	return SavedInfo{
		Comment:   first(file.Meta.Comment, file.Comment),
		CreatedAt: at(first(file.Meta.CreatedAt, file.CreatedAt)),
		UpdatedAt: at(first(file.Meta.UpdatedAt, file.UpdatedAt)),
	}
}

// BeforeCloneName — имя, под которым настройки сохраняются перед копированием
// чужих поверх них. Дата в имени: в списке его узнают через недели.
func BeforeCloneName(now time.Time) string {
	return "before-clone-" + now.Format("20060102-150405")
}
