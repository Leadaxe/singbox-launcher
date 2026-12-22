// Package services содержит сервисы приложения.
//
// srs_downloader.go — скачивание rule-set (SRS) файлов по HTTP.
// Файлы сохраняются в bin/rule-sets/{tag}.srs для локального использования sing-box.
package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
	"singbox-launcher/internal/srstag"
)

// RuleSRSPath возвращает путь к локальному SRS файлу: {DataDir}/bin/rule-sets/{tag}.srs
//
// Локальная машина. Для удалённой — RuleSRSPathFor: у каждой машины свой
// каталог .srs (SPEC 098 §2.3).
func RuleSRSPath(dataDir paths.DataDir, tag string) string {
	return platform.GetRuleSetPath(dataDir, tag)
}

// RuleSRSPathFor возвращает путь .srs в каталоге конкретной машины
// (SPEC 098 §2.3):
//
//	local          → bin/rule-sets/<tag>.srs
//	remote + <id>  → bin/wizard_states/remote/<id>/srs/<tag>.srs
//
// ВАЖНО: это путь на МАШИНЕ ЛАУНЧЕРА. Он попадает в config.json как
// rule_set[].path, поэтому для remote-конфига остаётся открытым вопросом
// SPEC 097 §6 — на самой удалённой машине такого пути нет. Пока такие наборы
// у remote следует оставлять type:remote; здесь функция отвечает только за
// то, ГДЕ лаунчер держит скачанный файл.
func RuleSRSPathFor(dataDir paths.DataDir, target, machineID, tag string) string {
	return filepath.Join(platform.GetRuleSetsDirFor(dataDir, target, machineID), srstag.FileName(tag))
}

// SRSFileExists проверяет наличие локального SRS файла
func SRSFileExists(dataDir paths.DataDir, tag string) bool {
	path := RuleSRSPath(dataDir, tag)
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// SRSFileExistsFor — SRSFileExists в границах конкретной машины.
func SRSFileExistsFor(dataDir paths.DataDir, target, machineID, tag string) bool {
	info, err := os.Stat(RuleSRSPathFor(dataDir, target, machineID, tag))
	return err == nil && !info.IsDir()
}

// SRSDownloadTimeout — таймаут на скачивание одного SRS файла (60 сек по спецификации)
const SRSDownloadTimeout = 60 * time.Second

// CreateHTTPClientFunc allows core package to inject a shared HTTP client factory.
// If not set, DownloadSRS uses a local fallback client.
var CreateHTTPClientFunc func(timeout time.Duration) *http.Client

func createSRSHTTPClient(timeout time.Duration) *http.Client {
	if CreateHTTPClientFunc != nil {
		return CreateHTTPClientFunc(timeout)
	}
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy:       http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
		},
	}
}

// DownloadSRS скачивает SRS файл по URL и сохраняет в destPath.
// При ctx.Done() прерывает загрузку; частичный файл удаляется. Скачанное
// проверяется до замены (validateSRSFile): прежний файл битым ответом не
// затирается.
func DownloadSRS(ctx context.Context, url string, destPath string) error {
	_, err := fetchSRS(ctx, url, destPath, false)
	return err
}

// RefreshSRS — обновление уже скачанного набора (SPEC 185): условный запрос
// по времени изменения файла. Возвращает changed=true, если файл заменён.
// Ответ 304 файл не трогает, но продлевает его свежесть (mtime = сейчас).
// Файла нет — обычная загрузка.
func RefreshSRS(ctx context.Context, url string, destPath string) (bool, error) {
	return fetchSRS(ctx, url, destPath, true)
}

// SRSFileModTime — время последней загрузки набора (mtime файла); ok=false,
// если файла нет. Свежесть набора нигде больше не хранится (SPEC 185 §2.1).
func SRSFileModTime(path string) (time.Time, bool) {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return time.Time{}, false
	}
	return info.ModTime(), true
}

// ErrSRSInvalidContent — сервер ответил 200, но тело не набор правил
// (страница блокировщика или портала, пустой ответ).
var ErrSRSInvalidContent = errors.New("response is not a rule-set")

// ValidateRuleSetFile проверяет файл набора до замены рабочей копии: бинарный
// набор начинается с сигнатуры "SRS", исходный (JSON) — с '{'. Битый файл на
// месте рабочего роняет ядро на старте, поэтому проверка обязательна.
// format — srstag.FormatSource: файл обязан быть JSON (SPEC 187: копия .json
// уезжает в конфиг как format:source); иначе принимается любой из двух видов,
// как до SPEC 187.
func ValidateRuleSetFile(path, format string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, 64)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	if n == 0 {
		return fmt.Errorf("%w: empty body", ErrSRSInvalidContent)
	}
	isJSON := strings.HasPrefix(strings.TrimLeft(string(head), " \t\r\n\ufeff"), "{")
	if isJSON {
		return nil
	}
	if format != srstag.FormatSource && strings.HasPrefix(string(head), "SRS") {
		return nil
	}
	return ErrSRSInvalidContent
}

// ErrSRSSourceMissing — исходный файл file://-набора не найден или не
// читается (SPEC 187). Прежняя копия остаётся на месте.
var ErrSRSSourceMissing = errors.New("rule-set source file is not available")

// fileRefMtimeSlack — допуск сравнения времени изменения исходника и копии:
// файловые системы хранят его с разной точностью.
const fileRefMtimeSlack = 2 * time.Second

// copyFileRef — «загрузка» file://-набора (SPEC 187): копия исходника в
// каталог наборов. Копия получает время изменения исходника; исходник не
// изменился = совпали размер и время. conditional=false копирует всегда.
func copyFileRef(ctx context.Context, ref, destPath string, conditional bool) (bool, error) {
	p, err := srstag.PathFromFileRef(ref)
	if err != nil {
		return false, fmt.Errorf("DownloadSRS: %w", err)
	}
	srcPath := filepath.FromSlash(p)
	src, err := os.Stat(srcPath)
	if err != nil || src.IsDir() {
		return false, fmt.Errorf("DownloadSRS: %s: %w", srcPath, ErrSRSSourceMissing)
	}
	if conditional {
		if dst, statErr := os.Stat(destPath); statErr == nil && dst.Size() == src.Size() {
			diff := dst.ModTime().Sub(src.ModTime())
			if diff < 0 {
				diff = -diff
			}
			if diff < fileRefMtimeSlack {
				return false, nil
			}
		}
	}
	in, err := os.Open(srcPath)
	if err != nil {
		return false, fmt.Errorf("DownloadSRS: %s: %w", srcPath, ErrSRSSourceMissing)
	}
	defer func() { _ = in.Close() }()
	if _, _, err := installRuleSetFile(ctx, in, destPath, false); err != nil {
		return false, err
	}
	if err := os.Chtimes(destPath, time.Now(), src.ModTime()); err != nil {
		debuglog.WarnLog("DownloadSRS: set mtime %s: %v", destPath, err)
	}
	debuglog.DebugLog("DownloadSRS: copied %s to %s", srcPath, destPath)
	return true, nil
}

const (
	// srsTempSuffix — хвост имени недокачанного набора в каталоге наборов.
	srsTempSuffix = ".tmp"
	// srsTempMaxAge — сколько уборка каталога не трогает такой файл: моложе —
	// загрузка, возможно, идёт, старше — остаток прерванной.
	srsTempMaxAge = 10 * time.Minute
)

// installRuleSetFile пишет тело набора во временный файл, проверяет содержимое
// и атомарно ставит на место destPath. Общий хвост HTTP-загрузки и копии
// file://-набора.
//
// keepIfSame — условное обновление: тело, побайтно равное уже лежащему файлу,
// файл не заменяет (replaced=false), а только продлевает его свежесть, как
// ответ 304. Сервер без If-Modified-Since (GitHub raw) отвечает 200 тем же
// телом на каждой проверке, и без этой сверки каждая проверка считалась бы
// обновлением набора.
func installRuleSetFile(ctx context.Context, body io.Reader, destPath string, keepIfSame bool) (int64, bool, error) {
	dir := filepath.Dir(destPath)
	if err := os.MkdirAll(dir, platform.DefaultDirMode); err != nil {
		return 0, false, fmt.Errorf("DownloadSRS: failed to create directory: %w", err)
	}

	// Своё имя у каждой загрузки: часовой обход и обход по событию VPN могут
	// качать один набор одновременно.
	destFile, err := os.CreateTemp(dir, filepath.Base(destPath)+".*"+srsTempSuffix)
	if err != nil {
		return 0, false, fmt.Errorf("DownloadSRS: failed to create file: %w", err)
	}
	tmpPath := destFile.Name()

	// defer гарантирует закрытие файла и удаление tmp при любом выходе (включая панику)
	closed := false
	defer func() {
		if !closed {
			_ = destFile.Close()
		}
		if _, statErr := os.Stat(tmpPath); statErr == nil {
			_ = os.Remove(tmpPath)
		}
	}()

	written, err := io.Copy(destFile, body)
	if err != nil {
		return 0, false, fmt.Errorf("DownloadSRS: write error: %w", err)
	}

	if err := destFile.Close(); err != nil {
		return 0, false, fmt.Errorf("DownloadSRS: failed to close file: %w", err)
	}
	closed = true

	if ctx.Err() != nil {
		return 0, false, ctx.Err()
	}

	if err := ValidateRuleSetFile(tmpPath, srstag.Format(filepath.Base(destPath))); err != nil {
		return 0, false, fmt.Errorf("DownloadSRS: %w", err)
	}

	if keepIfSame && sameFileBytes(tmpPath, destPath) {
		now := time.Now()
		if err := os.Chtimes(destPath, now, now); err != nil {
			debuglog.WarnLog("RefreshSRS: touch %s: %v", destPath, err)
		}
		debuglog.DebugLog("RefreshSRS: same bytes, kept: %s", destPath)
		return written, false, nil
	}

	// CreateTemp даёт 0600, у наборов права прежние.
	if err := os.Chmod(tmpPath, platform.DefaultFileMode); err != nil {
		return 0, false, fmt.Errorf("DownloadSRS: failed to save file: %w", err)
	}
	if err := os.Rename(tmpPath, destPath); err != nil {
		return 0, false, fmt.Errorf("DownloadSRS: failed to save file: %w", err)
	}
	return written, true, nil
}

// sameFileBytes — true, если оба файла есть и побайтно равны.
func sameFileBytes(a, b string) bool {
	ia, err := os.Stat(a)
	if err != nil {
		return false
	}
	ib, err := os.Stat(b)
	if err != nil || ia.Size() != ib.Size() {
		return false
	}
	da, err := os.ReadFile(a)
	if err != nil {
		return false
	}
	db, err := os.ReadFile(b)
	if err != nil {
		return false
	}
	return bytes.Equal(da, db)
}

func fetchSRS(ctx context.Context, url string, destPath string, conditional bool) (bool, error) {
	if url == "" || destPath == "" {
		return false, fmt.Errorf("DownloadSRS: url and destPath are required")
	}
	if srstag.IsFileRef(url) {
		return copyFileRef(ctx, url, destPath, conditional)
	}

	// Создаём контекст с таймаутом
	ctx, cancel := context.WithTimeout(ctx, SRSDownloadTimeout)
	defer cancel()

	client := createSRSHTTPClient(SRSDownloadTimeout)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false, fmt.Errorf("DownloadSRS: failed to create request: %w", err)
	}
	req.Header.Set("User-Agent", "LxBox/1.0")
	if conditional {
		if mod, ok := SRSFileModTime(destPath); ok {
			req.Header.Set("If-Modified-Since", mod.UTC().Format(http.TimeFormat))
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
			return false, fmt.Errorf("connection timeout")
		}
		return false, fmt.Errorf("DownloadSRS: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if conditional && resp.StatusCode == http.StatusNotModified {
		now := time.Now()
		if err := os.Chtimes(destPath, now, now); err != nil {
			debuglog.WarnLog("RefreshSRS: touch %s: %v", destPath, err)
		}
		debuglog.DebugLog("RefreshSRS: not modified: %s", destPath)
		return false, nil
	}
	if resp.StatusCode == http.StatusNotFound {
		return false, fmt.Errorf("DownloadSRS: HTTP 404: %w", ErrSRSNotFound)
	}
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("DownloadSRS: HTTP %d", resp.StatusCode)
	}

	written, replaced, err := installRuleSetFile(ctx, resp.Body, destPath, conditional)
	if err != nil {
		return false, err
	}

	debuglog.DebugLog("DownloadSRS: downloaded %d bytes to %s (replaced=%v)", written, destPath, replaced)
	return replaced, nil
}

// SRSEntry — один rule_set, требующий загрузки (tag + url)
type SRSEntry struct {
	Tag string
	URL string
}

// AllSRSDownloadedForEntries проверяет, что для всех переданных SRS-энтри существуют локальные файлы.
// Используется и для встроенных, и для пользовательских SRS-правил.
func AllSRSDownloadedForEntries(dataDir paths.DataDir, entries []SRSEntry) bool {
	return AllSRSDownloadedIn(dataDir, "", entries)
}

// AllSRSDownloadedIn — проверка наличия в каталоге КОНКРЕТНОЙ машины
// (SPEC 098). srsDir пуст = локальная машина, bin/rule-sets/.
//
// Разделение обязательно: каталоги у профилей разные, и проверка по общему
// показывала бы «скачано» для машины, у которой файла нет, — правило молча
// выпадало бы из её конфига при сборке.
func AllSRSDownloadedIn(dataDir paths.DataDir, srsDir string, entries []SRSEntry) bool {
	if dataDir == "" || len(entries) == 0 {
		return true
	}
	for _, e := range entries {
		path := RuleSRSPath(dataDir, e.Tag)
		if srsDir != "" {
			path = filepath.Join(srsDir, srstag.FileName(e.Tag))
		}
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			return false
		}
	}
	return true
}

// GetSRSEntries извлекает все remote rule-set'ы (type == "remote") из ruleSets и возвращает
// их в виде списка (tag, URL) для дальнейшей работы (проверка наличия локальных файлов,
// скачивание и т.п.).
//
// Перед добавлением в результат URL проходят через NormalizeSRSURL — там чинятся только
// GitHub blob-ссылки вида https://github.com/owner/repo/blob/branch/path/file.srs.
// Все остальные URL (включая локальные пути, нестандартные схемы и уже "сырые" ссылки)
// не трогаются и не отфильтровываются.
func GetSRSEntries(ruleSets []json.RawMessage) []SRSEntry {
	var result []SRSEntry
	for _, raw := range ruleSets {
		var item map[string]interface{}
		if err := json.Unmarshal(raw, &item); err != nil {
			continue
		}
		typ, _ := item["type"].(string)
		rawURL, _ := item["url"].(string)
		tag, _ := item["tag"].(string)
		if typ != "remote" || tag == "" || rawURL == "" {
			continue
		}
		normalizedURL := NormalizeSRSURL(rawURL)
		result = append(result, SRSEntry{Tag: tag, URL: normalizedURL})
	}
	return result
}

// NormalizeSRSURL приводит URL SRS к удобному для скачивания виду.
//
// Единственная "умная" логика, заложенная сюда:
//   - если URL указывает на GitHub blob-страницу
//     (https://github.com/{owner}/{repo}/blob/{branch}/{path/to/file.srs}),
//     он конвертируется в raw-вариант:
//     https://raw.githubusercontent.com/{owner}/{repo}/{branch}/{path/to/file.srs}.
//
// Все остальные URL (включая:
//   - https://github.com/.../raw/...;
//   - https://raw.githubusercontent.com/...;
//   - любые другие https/http-хосты;
//   - локальные пути и нестандартные схемы, если они уже попали в конфиг)
//
// возвращаются без изменений. Это позволяет поддерживать как удалённые, так и локальные
// SRS-источники, не навязывая жёстких ограничений по схеме/хосту.
func NormalizeSRSURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}

	host := strings.ToLower(parsed.Host)
	if host != "github.com" {
		return rawURL
	}

	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	// Ожидаемый формат blob-ссылки:
	//   /{owner}/{repo}/blob/{branch}/{path...}
	if len(parts) < 5 || parts[2] != "blob" {
		// Для github.com/.../raw/... и любых других вариантов ничего не меняем.
		return rawURL
	}

	owner := parts[0]
	repo := parts[1]
	branch := parts[3]
	filePath := strings.Join(parts[4:], "/")

	return fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s/%s", owner, repo, branch, filePath)
}

// ErrSRSNotFound — сервер ответил 404: файла по этой ссылке нет. Повтор и
// ручная загрузка не помогут, ссылку надо убрать из правила.
var ErrSRSNotFound = errors.New("rule-set not found at URL")

// SRSDownloadFailure — один файл группы, который не скачался.
type SRSDownloadFailure struct {
	Entry SRSEntry
	Err   error
}

// SRSGroupError — итог группы, в которой скачалось не всё.
type SRSGroupError struct {
	Total  int
	Failed []SRSDownloadFailure
}

func (e *SRSGroupError) Error() string {
	parts := make([]string, len(e.Failed))
	for i, f := range e.Failed {
		parts[i] = fmt.Sprintf("tag=%q url=%s: %v", f.Entry.Tag, f.Entry.URL, f.Err)
	}
	return fmt.Sprintf("DownloadSRSGroup: %d of %d failed: %s", len(e.Failed), e.Total, strings.Join(parts, "; "))
}

// DownloadSRSGroupTo скачивает по очереди все SRS из entries в bin/rule-sets/{tag}.srs.
// Сбой одного файла группу не останавливает: качаются все, а ошибка
// (*SRSGroupError) перечисляет каждый нескачанный. Остановка на первом сбое
// прятала остальные мёртвые ссылки — правило с битой седьмой строкой выглядело
// как «больше семи наборов не работает». При отмене ctx возвращает ctx.Err().
// destDir (SPEC 098) — каталог .srs той машины, для которой качаем. Пусто =
// локальная, файлы ложатся в bin/rule-sets/ как раньше.
//
// Разделение обязательно: у каждой машины свой профиль, и складывать её
// наборы в общий каталог значило бы, что окно ресурсов машины их не видит, а
// GC одной машины удаляет файлы другой.
func DownloadSRSGroupTo(ctx context.Context, dataDir paths.DataDir, destDir string, entries []SRSEntry) error {
	var failed []SRSDownloadFailure
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		destPath := RuleSRSPath(dataDir, e.Tag)
		if destDir != "" {
			destPath = filepath.Join(destDir, srstag.FileName(e.Tag))
		}
		if err := DownloadSRS(ctx, e.URL, destPath); err != nil {
			debuglog.WarnLog("DownloadSRSGroup: tag=%q url=%s: %v", e.Tag, e.URL, err)
			failed = append(failed, SRSDownloadFailure{Entry: e, Err: err})
		}
	}
	if len(failed) > 0 {
		return &SRSGroupError{Total: len(entries), Failed: failed}
	}
	return nil
}

// DownloadSRSGroup — загрузка для ЛОКАЛЬНОЙ машины (bin/rule-sets/).
func DownloadSRSGroup(ctx context.Context, dataDir paths.DataDir, entries []SRSEntry) error {
	return DownloadSRSGroupTo(ctx, dataDir, "", entries)
}

// DeleteOrphanRuleSets удаляет файлы из bin/rule-sets/, чьих tags нет в knownTags.
// Каноничная папка launcher-managed (как bin/subscriptions/) — третьим файлам
// тут не место, удаляем всё что не в множестве, без exception'ов на расширение.
//
// Возвращает список удалённых имён файлов (для логов/метрик).
//
// Используется как orphan GC после Rebuild: build pipeline проходит по всем
// enabled rules, собирает live tags, эта функция чистит остальное.
// Multi-stage safety: caller должен передать union tags из ВСЕХ
// bin/wizard_states/*.json (см. collectAllStageRuleSetTags), иначе rebuild
// активного state'а сметёт .srs нужные другому (неактивному) stage'у.
//
// Локальная машина. Для удалённой — DeleteOrphanRuleSetsFor.
func DeleteOrphanRuleSets(dataDir paths.DataDir, knownTags []string) ([]string, error) {
	return DeleteOrphanRuleSetsFor(dataDir, constants.ConfigTargetLocal, "", knownTags)
}

// DeleteOrphanRuleSetsFor чистит каталог .srs КОНКРЕТНОЙ машины
// (SPEC 098 §3.1.10).
//
// Границы машины — не оптимизация, а корректность: knownTags считается по
// состояниям этой же машины (collectAllStageRuleSetTags с тем же
// target/machineID). Смешать одно с другим — значит либо удалить чужой живой
// файл, либо вечно держать свой мёртвый.
func DeleteOrphanRuleSetsFor(dataDir paths.DataDir, target, machineID string, knownTags []string) ([]string, error) {
	knownSet := make(map[string]struct{}, len(knownTags))
	for _, tag := range knownTags {
		knownSet[tag] = struct{}{}
	}

	dir := platform.GetRuleSetsDirFor(dataDir, target, machineID)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("DeleteOrphanRuleSets: readdir %s: %w", dir, err)
	}

	deleted := make([]string, 0)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		// Каноничное имя — srstag.FileName(tag): <tag>.srs либо сам тег с
		// хвостом .json (SPEC 187). Прочие файлы тоже чистим — папка целиком
		// launcher-managed; .tmp — только старый: свежий ещё качается.
		tag := srstag.TagFromFileName(name)
		if _, ok := knownSet[tag]; ok {
			continue
		}
		if strings.HasSuffix(name, srsTempSuffix) {
			if info, err := e.Info(); err != nil || time.Since(info.ModTime()) < srsTempMaxAge {
				continue
			}
		}
		if err := os.Remove(filepath.Join(dir, name)); err == nil {
			deleted = append(deleted, name)
		}
	}
	return deleted, nil
}
