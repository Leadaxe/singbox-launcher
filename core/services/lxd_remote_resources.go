package services

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/muhammadmuzzammil1998/jsonc"

	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// Сведение ресурсов машины: что лежит у нас в её srs/ против того, что
// реально есть в её ресурс-сторе (SPEC 063).
//
// Зачем отдельный слой: до него единственным способом узнать состояние было
// «задеплоить и посмотреть, поднимется ли ядро». Расхождение файлов при этом
// не видно вовсе — конфиг ссылается на имя, а что под именем лежит на той
// стороне, знает только демон.

// ResourceState — как соотносятся локальная и серверная копии.
type ResourceState string

const (
	// ResourceMatch — на сервере ровно наш файл (хеши совпали).
	ResourceMatch ResourceState = "match"
	// ResourceMissing — есть локально, на сервере нет.
	ResourceMissing ResourceState = "missing"
	// ResourceDiffers — есть с обеих сторон, содержимое разное.
	ResourceDiffers ResourceState = "differs"
	// ResourceOrphan — есть только на сервере: положен вручную или остался от
	// прежнего конфига.
	ResourceOrphan ResourceState = "orphan"
)

// ResourceEntry — одна строка сведённого списка.
type ResourceEntry struct {
	Name       string
	State      ResourceState
	LocalSize  int64
	ServerSize int64
	LocalSHA   string
	ServerSHA  string
	// LocalModTime — время изменения локальной копии (нулевое, если её нет).
	// Даты файла на машине демон не отдаёт.
	LocalModTime time.Time
	// InUse — на имя ссылается активный конфиг машины. Удалять и
	// перезаписывать такой ресурс демон не даёт (409).
	InUse bool
}

// ResourceOverview собирает состояние ресурсов машины.
//
// Сетевой вызов — звать из горутины. Локальную часть читает даже когда машина
// недоступна: увидеть свои файлы полезно и без связи.
func (r *RemoteRegistry) ResourceOverview(id string) ([]ResourceEntry, error) {
	local, err := localResourceFiles(r.dataDir, id)
	if err != nil {
		return nil, err
	}

	client, err := r.adminClient(id)
	if err != nil {
		return nil, err
	}
	remote, err := client.Resources()
	if err != nil {
		return nil, fmt.Errorf("remote resources: list: %w", err)
	}

	// Активный конфиг нужен, чтобы отличить «можно удалить» от «демон
	// откажет»: показывать кнопку, которая заведомо вернёт 409, нечестно.
	inUse := map[string]bool{}
	if cfg, cfgErr := client.ActiveConfig(); cfgErr == nil {
		text := string(cfg)
		resourceDir := ""
		if d, found, _ := r.Get(id); found {
			resourceDir = d.ResourceDir()
		}
		// Каталог, перенесённый в daemon.json (lx.53), ищется по разобранным
		// путям rule_set: в сыром JSON обратные слэши Windows экранированы.
		for _, name := range activeResourceNames(cfg, resourceDir) {
			inUse[name] = true
		}
		for _, res := range remote {
			if strings.Contains(text, "/resources/"+res.Name) {
				inUse[res.Name] = true
			}
		}
	}

	byName := map[string]*ResourceEntry{}
	for name, f := range local {
		byName[name] = &ResourceEntry{
			Name: name, State: ResourceMissing,
			LocalSize: f.size, LocalSHA: f.sha, LocalModTime: f.modTime,
		}
	}
	for _, res := range remote {
		e := byName[res.Name]
		if e == nil {
			e = &ResourceEntry{Name: res.Name, State: ResourceOrphan}
			byName[res.Name] = e
		}
		e.ServerSize = res.Size
		e.ServerSHA = strings.ToLower(res.SHA256)
		e.InUse = inUse[res.Name]
		if e.LocalSHA != "" {
			if e.LocalSHA == e.ServerSHA {
				e.State = ResourceMatch
			} else {
				e.State = ResourceDiffers
			}
		}
	}

	out := make([]ResourceEntry, 0, len(byName))
	for _, e := range byName {
		out = append(out, *e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

type localResource struct {
	sha     string
	size    int64
	modTime time.Time
}

// removeStaleSRSTemp убирает из каталога наборов машины остатки прерванных
// загрузок — тем же правилом возраста, что уборка наборов этого компьютера
// (DeleteOrphanRuleSetsFor), которая каталогов машин не касается.
func removeStaleSRSTemp(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return // каталога нет — наборов у машины ещё не было
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), srsTempSuffix) {
			continue
		}
		if info, err := e.Info(); err != nil || time.Since(info.ModTime()) < srsTempMaxAge {
			continue
		}
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
			debuglog.WarnLog("remote resources: remove leftover %s: %v", e.Name(), err)
		}
	}
}

// localResourceFiles читает srs/ машины и считает хеши.
func localResourceFiles(dataDir paths.DataDir, id string) (map[string]localResource, error) {
	dir := platform.GetRuleSetsDirFor(dataDir, constants.ConfigTargetRemote, id)
	removeStaleSRSTemp(dir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]localResource{}, nil // ни одного набора — не ошибка
		}
		return nil, fmt.Errorf("remote resources: read %s: %w", dir, err)
	}
	out := make(map[string]localResource, len(entries))
	for _, e := range entries {
		if e.IsDir() || strings.HasSuffix(e.Name(), srsTempSuffix) {
			continue // недокачанный набор — не ресурс
		}
		body, readErr := os.ReadFile(filepath.Join(dir, e.Name()))
		if readErr != nil {
			continue // битый файл пропускаем: он не помешает показать остальные
		}
		sum := sha256.Sum256(body)
		lr := localResource{sha: hex.EncodeToString(sum[:]), size: int64(len(body))}
		if info, infoErr := e.Info(); infoErr == nil {
			lr.modTime = info.ModTime()
		}
		out[e.Name()] = lr
	}
	return out, nil
}

// CollectDeployResources собирает файлы, на которые ссылается конфиг машины
// через её ресурс-стор (SPEC 063).
//
// Источник истины — сам конфиг: пробегаем его rule_set[] и берём те записи,
// чей path указывает в каталог ресурсов машины resourceDir (`resources_dir`
// паспорта, ядро lx.53+) или, как раньше, в `/resources/<name>`. Так список заливаемого не может
// разойтись с тем, что реально нужно ядру: имя в path и имя в PUT берутся из
// одной строки.
//
// Файл ищется в каталоге .srs ЭТОЙ машины (SPEC 098 §2.3). Отсутствие —
// ошибка, а не пропуск: залить конфиг со ссылкой на файл, которого нет,
// значит уронить ядро на той стороне.
func CollectDeployResources(dataDir paths.DataDir, machineID, resourceDir string, config []byte) (map[string][]byte, error) {
	var parsed struct {
		Route struct {
			RuleSet []struct {
				Tag  string `json:"tag"`
				Type string `json:"type"`
				Path string `json:"path"`
			} `json:"rule_set"`
		} `json:"route"`
	}
	// Конфиг — jsonc (с комментариями), поэтому чистим их перед разбором тем
	// же путём, что и остальной код лаунчера.
	clean := jsonc.ToJSON(config)
	if err := json.Unmarshal(clean, &parsed); err != nil {
		return nil, fmt.Errorf("deploy: parse config: %w", err)
	}

	out := make(map[string][]byte)
	srsDir := platform.GetRuleSetsDirFor(dataDir, constants.ConfigTargetRemote, machineID)
	removeStaleSRSTemp(srsDir)
	for _, rs := range parsed.Route.RuleSet {
		if rs.Type != "local" || rs.Path == "" {
			continue
		}
		name, ours := deployResourceName(rs.Path, resourceDir)
		if !ours {
			continue // не наш стор — путь оператор прописал руками
		}
		body, readErr := os.ReadFile(filepath.Join(srsDir, name))
		if readErr != nil {
			return nil, fmt.Errorf("deploy: rule-set %q: %w — open Configure → Rules and re-download",
				rs.Tag, readErr)
		}
		out[name] = body
	}
	return out, nil
}

// UploadResource заливает один локальный файл машине.
func (r *RemoteRegistry) UploadResource(id, name string) error {
	dir := platform.GetRuleSetsDirFor(r.dataDir, constants.ConfigTargetRemote, id)
	body, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return fmt.Errorf("remote resources: read %q: %w", name, err)
	}
	client, err := r.adminClient(id)
	if err != nil {
		return err
	}
	if _, err := client.PutResource(name, body); err != nil {
		return err
	}
	return nil
}

// DownloadResource забирает файл с машины в её локальный srs/.
func (r *RemoteRegistry) DownloadResource(id, name string) error {
	client, err := r.adminClient(id)
	if err != nil {
		return err
	}
	body, err := client.ResourceContent(name)
	if err != nil {
		return err
	}
	dir := platform.GetRuleSetsDirFor(r.dataDir, constants.ConfigTargetRemote, id)
	if err := os.MkdirAll(dir, platform.DefaultDirMode); err != nil {
		return fmt.Errorf("remote resources: mkdir %s: %w", dir, err)
	}
	return os.WriteFile(filepath.Join(dir, name), body, platform.DefaultFileMode)
}

// DeleteRemoteResource удаляет ресурс на машине.
func (r *RemoteRegistry) DeleteRemoteResource(id, name string) error {
	client, err := r.adminClient(id)
	if err != nil {
		return err
	}
	return client.DeleteResource(name)
}

// deployResourceName — имя ресурса в path rule_set'а: файл прямо в каталоге
// ресурсов машины resourceDir или в `…/resources/`. false — путь не в
// ресурс-сторе.
func deployResourceName(path, resourceDir string) (string, bool) {
	name := ""
	if dir := strings.TrimRight(resourceDir, "/"); dir != "" && strings.HasPrefix(path, dir+"/") {
		name = path[len(dir)+1:]
	} else if idx := strings.LastIndex(path, "/resources/"); idx >= 0 {
		name = path[idx+len("/resources/"):]
	} else {
		return "", false
	}
	if name == "" || strings.Contains(name, "/") {
		return "", false
	}
	return name, true
}

// activeResourceNames — имена ресурсов, на которые ссылаются rule_set[]
// конфига (по deployResourceName). Битый конфиг — пустой список.
func activeResourceNames(config []byte, resourceDir string) []string {
	var parsed struct {
		Route struct {
			RuleSet []struct {
				Path string `json:"path"`
			} `json:"rule_set"`
		} `json:"route"`
	}
	if json.Unmarshal(jsonc.ToJSON(config), &parsed) != nil {
		return nil
	}
	var out []string
	for _, rs := range parsed.Route.RuleSet {
		if name, ok := deployResourceName(rs.Path, resourceDir); ok {
			out = append(out, name)
		}
	}
	return out
}
