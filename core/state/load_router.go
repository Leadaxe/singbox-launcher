package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
)

// ErrNotFound — state-файл не существует. Вызывающий обычно интерпретирует
// это как «свежая установка», а не как ошибку.
var ErrNotFound = errors.New("state: file not found")

// Load читает state.json по пути path.
//
// Поведение:
//   - файл отсутствует → ErrNotFound;
//   - v8 (meta.version >= 8) → parseV8 напрямую;
//   - v7 → миграция по сырому документу (migration_v7_to_v8.go) → parseV8;
//     перед миграцией рядом с файлом пишется копия `<path>.v7.bak`;
//   - v6 / v5 / v2–4 → легаси-парс + структурный перенос W1 + семантическая
//     миграция (SPEC 118 Т7); перед миграцией рядом с файлом пишется
//     бэкап-копия `<path>.v6.bak` (страховка необратимого шага 8, риск Р5);
//   - неизвестная версия → ошибка «regenerate via wizard»;
//   - битый JSON → ошибка с понятным контекстом.
//
// Save после Load всегда пишет v9.
//
// Чтение блокировку пути не ждёт: файл заменяется атомарно. Берётся она, когда
// чтению есть что записать (миграция), — и файл тогда читается заново.
func Load(path string) (*State, error) {
	s, needsWrite, err := load(path, false)
	if !needsWrite {
		return s, err
	}
	defer lockFile(path)()
	s, _, err = load(path, true)
	return s, err
}

// load — тело Load. locked=true: блокировка пути взята, итог миграции
// записывается. locked=false: ничего не пишет; если писать есть что,
// возвращает needsWrite=true и состояния не отдаёт.
func load(path string, locked bool) (s *State, needsWrite bool, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, ErrNotFound
		}
		return nil, false, fmt.Errorf("state: read %s: %w", path, err)
	}

	lc := deriveLoadContext(path)

	// SPEC 197: пробник версии — один раз на загрузку; разбор ниже получает
	// его итог, а не разбирает те же 7 МБ ещё дважды.
	sn := sniffSchema(data)
	if top, meta, probeErr := sn.top, sn.meta, sn.err; probeErr == nil {
		legacy := meta >= 2 && meta <= 6 || (meta == 0 && top >= 2 && top <= 4)
		if !locked && (legacy || meta == SchemaVersionV7) {
			return nil, true, nil
		}
		if legacy {
			// Бэкап исходника ПЕРЕД миграцией; идемпотентно (существующая
			// копия не перетирается — первая и есть исходник).
			if bak, bakErr := writeLegacyBackupOnce(path, data, legacyBackupSuffix); bakErr != nil {
				debuglog.WarnLog("state: backup before migration failed: %v", bakErr)
			} else if bak != "" {
				debuglog.InfoLog("state: legacy state backed up to %s before schema migration", bak)
			}
		}
		if meta == SchemaVersionV7 {
			// Своя копия у шага v7→v8: файл v7 — законная форма, и рядом с
			// ним должен остаться ровно тот файл, который был до перезаписи.
			if bak, bakErr := writeLegacyBackupOnce(path, data, v7BackupSuffix); bakErr != nil {
				debuglog.WarnLog("state: backup before v8 migration failed: %v", bakErr)
			} else if bak != "" {
				debuglog.InfoLog("state: v7 state backed up to %s before v8 migration", bak)
			}
		}
	}

	s, err = parseWithContextSniffed(data, lc, sn)
	if err != nil {
		return nil, false, err
	}
	if s.Migration != nil && s.Migration.BackupPath == "" {
		s.Migration.BackupPath = legacyBackupPath(path)
	}
	dropRemoteTargetOnLocalProfile(s, path)
	// SPEC 131 W2c: разовый пересчёт кодов на узлах, сохранённых до
	// конвейера (node_warnings_migration.go). Персистится ТОЛЬКО когда
	// санитайзер переписал хотя бы одно тело: коды производные и считаются
	// заново на каждой загрузке, а лишняя перезапись файла означала бы
	// «изменилось тело» у всех узлов разом (Л3).
	// Контракт 1.1.165 (PARSING_PRINCIPLES §11 п.6): старый вид `json` и
	// JSON под видом `uri` → вид-диалект по реестру. До пересчёта кодов: от
	// вида источника зависит, авторское ли тело.
	if n := MigrateLegacyOriginKinds(s); n > 0 {
		if !locked {
			return nil, true, nil
		}
		if err := s.save(path); err != nil {
			debuglog.WarnLog("state: %d node origin kinds migrated, not persisted: %v", n, err)
		}
	}
	if n := recountNodeWarnings(s); n > 0 {
		if !locked {
			return nil, true, nil
		}
		if err := s.save(path); err != nil {
			debuglog.WarnLog("state: sanitizer rewrote %d node bodies, not persisted: %v", n, err)
		} else {
			debuglog.WarnLog("state: sanitizer rewrote %d node bodies, persisted to %s", n, path)
		}
	}
	if !locked && s.Migration != nil {
		return nil, true, nil
	}
	// SPEC 118 W6 (хвост W2): отчёт — на диск. Мигрирует ПЕРВЫЙ, кто откроет
	// состояние, а на старте лаунчера это фоновая загрузка без окна: к
	// открытию конфигуратора файл уже в текущей схеме, и отчёта в памяти нет
	// ни у кого. Файл рядом в bin/ переживает эту дистанцию.
	PersistMigrationReport(lc.BinDir, s.Migration, path)

	if s.Migration != nil {
		// Мигрированное состояние уезжает на диск сразу: иначе следующий
		// старт мигрировал бы тот же файл заново, а рядом уже лежит копия
		// исходника.
		if err := s.save(path); err != nil {
			debuglog.WarnLog("state: migrated state not persisted (%v) — legacy purge skipped", err)
		} else if migrationPurgesLegacy && s.Migration.FromVersion <= SchemaVersionV6 {
			// Шаг 8 миграции (снос легаси) — гейт до W5 (PLAN §6): включается
			// migrationPurgesLegacy. Порядок обязателен: сначала успешная
			// запись файла, только потом необратимый снос raw-кэша и
			// легаси-полей. У v7 ни raw-кэша подписок, ни defaults в файле
			// нет — сносить нечего.
			purgeLegacyAfterMigration(s, lc)
			if err := s.save(path); err != nil {
				debuglog.WarnLog("state: save after legacy purge: %v", err)
			}
		}
	}
	return s, false, nil
}

// Parse — Load из уже прочитанных байтов. Контекста путей нет: миграция
// легаси-схемы выполняется без материализации raw-кэша (nodes[] остаются
// пустыми с предупреждением) и без бэкап-копии.
func Parse(data []byte) (*State, error) {
	s, err := parseWithContext(data, LoadContext{})
	if err != nil {
		return nil, err
	}
	MigrateLegacyOriginKinds(s)
	recountNodeWarnings(s)
	return s, nil
}

func parseWithContext(data []byte, lc LoadContext) (*State, error) {
	return parseWithContextSniffed(data, lc, sniffSchema(data))
}

// schemaSniff — итог sniffSchemaVersion по одним и тем же байтам.
type schemaSniff struct {
	top, meta int
	err       error
}

func sniffSchema(data []byte) schemaSniff {
	top, meta, err := sniffSchemaVersion(data)
	return schemaSniff{top: top, meta: meta, err: err}
}

func parseWithContextSniffed(data []byte, lc LoadContext, sn schemaSniff) (*State, error) {
	s, err := parseWithContextRaw(data, lc, sn)
	if err != nil {
		return nil, err
	}
	// SPEC 195: режимы автовыбора. Файл до v10 несёт прежние имена, и его
	// `failover` значит «держать» — переводим по версии файла; v10 —
	// приводим к форме хранения (fastest без ключа). В памяти: файл
	// перепишет ближайшее сохранение.
	meta := sn.meta
	if n := normalizeAutoModes(s, meta < SchemaVersionV10); n > 0 {
		debuglog.InfoLog("state: %d auto-select modes moved to the core names (state v%d)", n, meta)
	}
	applyStateMigrations(s)
	return s, nil
}

func parseWithContextRaw(data []byte, lc LoadContext, sn schemaSniff) (*State, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("state: empty payload")
	}

	top, meta, err := sn.top, sn.meta, sn.err
	if err != nil {
		return nil, fmt.Errorf("state: parse json: %w", err)
	}

	switch {
	case meta >= SchemaVersionV8:
		// v8, v9 и минорные добавки поверх (PLAN §1.3: незнакомые ключи
		// игнорируются; неизвестный kind внутри — отказ). v8 от v9 отличает
		// только место `refs` правила — его выравнивает parseV8.
		return parseV8(data)
	case meta == SchemaVersionV7:
		// Форму записей сменил SPEC 127: v7-файл читается миграцией по
		// сырому документу, и только её результат разбирается в типы.
		rep := &MigrationReport{FromVersion: SchemaVersionV7}
		migrated, err := migrateV7DocToV8(data, rep)
		if err != nil {
			return nil, err
		}
		s, err := parseV8(migrated)
		if err != nil {
			return nil, err
		}
		s.Migration = rep
		return s, nil
	case meta == 6:
		return parseV6Legacy(data, lc)
	case meta == 5:
		return parseV5Legacy(data, lc)
	case top >= 2 && top <= 4:
		return parseLegacyAndMigrate(data, lc)
	case top == 0 && meta == 0:
		return nil, fmt.Errorf("state: unknown schema (neither legacy version nor meta.version present)")
	default:
		return nil, fmt.Errorf("state: unsupported version (top=%d, meta.version=%d) — regenerate via Configurator",
			top, meta)
	}
}

// sniffSchemaVersion — быстрый пробник формата: top-level "version"
// (v2–v4) и "meta.version" (v5+).
func sniffSchemaVersion(data []byte) (top, meta int, err error) {
	var probe struct {
		TopLevelVersion int `json:"version"`
		Meta            struct {
			Version int `json:"version"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return 0, 0, err
	}
	return probe.TopLevelVersion, probe.Meta.Version, nil
}

// deriveLoadContext — вывод путей контекста из пути state-файла:
//
//	local  → <bin>/wizard_states/<file>.json  → subs=<bin>/subscriptions
//	remote → …/wizard_states/remote/<id>/state.json → subs=<dir>/subscriptions
//
// BinDir — ближайший предок с именем bin: настройки приложения одни на все
// состояния (features/state.md «Что ушло из состояния в настройки»).
func deriveLoadContext(path string) LoadContext {
	dir := filepath.Dir(path)
	lc := LoadContext{StatePath: path}

	if filepath.Base(dir) == constants.WizardStatesDirName {
		bin := filepath.Dir(dir)
		lc.BinDir = bin
		lc.SubsDir = filepath.Join(bin, constants.SubscriptionsDirName)
		return lc
	}

	// Машинная директория remote/<id>/ — raw-кэш лежит рядом (SPEC 098).
	lc.SubsDir = filepath.Join(dir, constants.SubscriptionsDirName)
	for p := dir; ; {
		parent := filepath.Dir(p)
		if parent == p {
			break
		}
		if filepath.Base(parent) == constants.BinDirName {
			lc.BinDir = parent
			break
		}
		p = parent
	}
	return lc
}

// Суффиксы бэкап-копий: у каждого шага миграции свой, иначе вторая миграция
// не оставила бы следа (O_EXCL считал бы чужую копию своей).
const (
	legacyBackupSuffix = ".v6.bak"
	v7BackupSuffix     = ".v7.bak"
)

// legacyBackupPath — путь бэкап-копии исходного файла: сначала копия того
// шага, который сейчас выполняется (v7), затем легаси-копия v2–v6.
func legacyBackupPath(path string) string {
	for _, suffix := range []string{v7BackupSuffix, legacyBackupSuffix} {
		bak := path + suffix
		if _, err := os.Stat(bak); err == nil {
			return bak
		}
	}
	return ""
}

// writeLegacyBackupOnce — копия исходных байтов рядом с файлом (O_EXCL:
// существующая копия — самый первый исходник, его не перетираем).
// Возвращает путь копии, если она записана этим вызовом.
func writeLegacyBackupOnce(path string, data []byte, suffix string) (string, error) {
	bak := path + suffix
	f, err := os.OpenFile(bak, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if os.IsExist(err) {
			return "", nil
		}
		return "", err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(bak)
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	return bak, nil
}

// dropRemoteTargetOnLocalProfile снимает пометку «для удалённой машины» с
// файла локального профиля (issue #178).
//
// Чей это профиль, решает каталог, а не meta: файлы прямо в
// bin/wizard_states/ — профиль этой машины, профили машин живут в
// bin/wizard_states/remote/<id>/. Пометка target=remote в локальном файле
// (скопирован из профиля машины или остался от 1.4.x) уводила Save
// Конфигуратора в remote/ и собирала bin/config.json как для чужой машины —
// без Clash API. Снимается только в памяти: следующий Save запишет файл уже
// без неё.
func dropRemoteTargetOnLocalProfile(s *State, path string) {
	if s == nil || s.Target != constants.ConfigTargetRemote {
		return
	}
	if filepath.Base(filepath.Dir(path)) != constants.WizardStatesDirName {
		return
	}
	debuglog.WarnLog("state: %s is the local profile but meta.target=%q — ignored, built for this machine", path, s.Target)
	s.Target = ""
	s.TargetPlatform = ""
	s.TargetArch = ""
}
