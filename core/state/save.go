package state

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/platform"
)

// Save атомарно записывает s в path.
//
// Единственный формат записи — v8 (SPEC 127). Ветвления по версии схемы
// нет и быть не может: старые формы существуют только на чтении (Load
// роутит их в миграцию), а на диск состояние уходит всегда каноническим —
// иначе один и тот же state давал бы разные файлы в зависимости от того,
// откуда он приехал.
//
// SPEC 058-R-N: backup перед первым перезаписыванием когда outbounds содержат
// referenced entries (post-migration shape). Lossless rollback гарантирован.
//
// Save мутирует UpdatedAt текущим временем (UTC); CreatedAt — только если zero.
//
// Файл заменяется целиком, под блокировкой пути. Чтобы изменить часть
// состояния, нужен Update: между своими Load и Save запись соседа теряется.
func (s *State) Save(path string) error {
	if s == nil {
		return fmt.Errorf("state: Save called on nil receiver")
	}
	defer lockFile(path)()
	return s.save(path)
}

// save — Save под уже взятой блокировкой пути.
func (s *State) save(path string) error {
	now := time.Now().UTC()
	if s.CreatedAt.IsZero() {
		s.CreatedAt = now
	}
	s.UpdatedAt = now

	// SPEC 117 (W4): обратного синка legacy → canonical больше нет. Save
	// сериализует ТОЛЬКО canonical (s.Sources/s.Directions/...); s.ParserConfig
	// — read-only Load-проекция, Save её не читает. Все мутации обязаны идти
	// в canonical-поля. SPEC 195: единственный формат записи — v10.
	s.Version = SchemaVersionV10

	// SPEC 058-R-N: backup перед первым перезаписыванием когда outbounds
	// содержат referenced entries (post-migration shape). Gate idempotent
	// (maybeBackupSPEC058 skip если .pre-058.bak уже есть) — backup создаётся
	// единственный раз. Lossless rollback гарантирован.
	if hasReferencedOutbounds(s) {
		if err := maybeBackupSPEC058(path); err != nil {
			_ = err // non-fatal
		}
	}

	data, err := s.marshalDisk()
	if err != nil {
		return err
	}

	// SPEC 188: прежняя версия приложения файл v9 не читает, а её
	// конфигуратор после отказа открывается с шаблоном — Save там перезапишет
	// состояние без следа. Поэтому первая запись, превращающая файл старой
	// схемы в v9, оставляет рядом копию исходника. Не блокирует сохранение.
	if bak, bakErr := keepPreV9File(path); bakErr != nil {
		debuglog.WarnLog("state: copy of the pre-v9 state file not kept: %v", bakErr)
	} else if bak != "" {
		debuglog.InfoLog("state: pre-v9 state file kept as %s before the first v9 save", bak)
	}

	dir := filepath.Dir(path)
	// Каталога состояний на свежей установке нет: его создавал только визард
	// при своём первом сохранении (StateStore.ensureStatesDir). Первая запись
	// мимо визарда — POST /backup/import на новой машине, «вот файл» — падала
	// 500 «no such file or directory», и перенос настроек не работал ровно в
	// том сценарии, ради которого импорт в пустое состояние и заведён.
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("state: mkdir %s: %w", dir, err)
	}
	return writeAtomic(path, data)
}

// writeAtomic — запись через временный файл рядом: читатель видит либо
// прежний файл целиком, либо новый. Имя временного файла одно на путь, и
// зовётся функция только под блокировкой пути.
func writeAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("state: open %s: %w", tmp, err)
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("state: write %s: %w", tmp, err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("state: fsync %s: %w", tmp, err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("state: close %s: %w", tmp, err)
	}
	if err := platform.ReplaceFile(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("state: rename %s → %s: %w", tmp, path, err)
	}

	// Best-effort fsync на каталог. На Windows — no-op.
	if dirF, err := os.Open(filepath.Dir(path)); err == nil {
		_ = dirF.Sync()
		_ = dirF.Close()
	}
	return nil
}

// MarshalV8 — состояние в форме v8, БЕЗ записи на диск и без мутаций
// (SPEC 118 Т10, форма — SPEC 127).
//
// Нужна отладочным поверхностям (`GET /state/full` и близнец машины). Без неё
// они отдавали Go-структуру `State` как есть: PascalCase-ключи, мёртвые
// легаси-поля (`Defaults`, `SelectableRuleStates`, `RulesLibraryMerged`,
// `DNSOptions:null`) и read-only Load-проекция `ParserConfig`. То есть ответ
// показывал ВНУТРЕННОСТИ загрузчика, а не состояние, и расходился с тем, что
// лежит в файле, — при отладке миграции v7 это худшая из возможных подмен.
//
// Форма следует за схемой без обязательств совместимости: это локальный
// интерфейс, а контракт переноса — бэкап 0.11.
func (s *State) MarshalV8() ([]byte, error) {
	if s == nil {
		return nil, fmt.Errorf("state: MarshalV8 called on nil receiver")
	}
	return s.marshalDisk()
}

// marshalDisk — сериализация State в canonical (v8) shape (SPEC 127).
//
//	{
//	  "meta":       { version: 9, schema: "sources_v8", ... },
//	  "sources":    [ {kind, tag, enabled, ...} ],
//	  "directions": [ ... ],
//	  "rules":      [ {kind, ref|name, enabled, num, refs|vars, body} ],
//	  "vars":       [ ... ],                                 // dns_* scalars
//	  "dns":        { servers: [...], rules: [...] },        // бывший dns_options
//	  "warp":       { ... }                                  // бывший warp_accounts
//	}
//
// Legacy `s.CustomRules` / `s.DNSOptions` НЕ сериализуются — источник истины
// Rules / DNS. Легаси-ключей v6 нет ни в корне, ни внутри sources[]: их
// читает только вход миграции, и записывать их некуда (SPEC Т1).
func (s *State) marshalDisk() ([]byte, error) {
	out := diskStateV8{
		Meta: MetaSection{
			Version:   SchemaVersionV10,
			Schema:    SchemaMetaV10(),
			Comment:   s.Comment,
			CreatedAt: s.CreatedAt.Format(time.RFC3339),
			UpdatedAt: s.UpdatedAt.Format(time.RFC3339),

			Target:         s.Target,
			TargetPlatform: s.TargetPlatform,
			TargetArch:     s.TargetArch,

			LatePresetsSeeded: s.LatePresetsSeeded,
			Migrations:        KnownStateMigrations(),
		},
		Sources:    s.Sources,
		Directions: s.Directions,
		Rules:      s.Rules,
		Vars:       s.Vars,
		DNS:        s.DNS,
		Mixins:     s.Mixins,
		Warp:       s.WarpAccounts,
	}
	if out.Rules == nil {
		out.Rules = []Rule{}
	}
	if out.Sources == nil {
		out.Sources = []Source{}
	}
	if out.Directions == nil {
		out.Directions = []configtypes.Direction{}
	}
	// SetEscapeHTML(false): по умолчанию encoding/json экранирует «&», «<» и
	// «>» в & и подобное — защита для вставки JSON в HTML-страницу,
	// которая здесь не нужна. В state.json попадают URL подписок и строки
	// превью с query-параметрами, и в файле они превращались в нечитаемое
	// «members=11&outbounds[]=…». Значение при чтении то же самое, но
	// файл смотрят глазами.
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		return nil, err
	}
	// Encode дописывает перевод строки — MarshalIndent его не давал, и
	// golden-тесты сравнивают точный байт-в-байт результат.
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// keepPreV9File — копия файла состояния схемы ниже v9 перед его первой
// перезаписью в v9 (SPEC 188). Имя — по шагам миграции Load: `<path>.v8.bak`,
// `<path>.v7.bak`, для v2–v6 — `<path>.v6.bak`. Существующая копия не
// перетирается (первая и есть исходник). Запись атомарна: байты уходят во
// временный файл, на место копии он встаёт жёсткой ссылкой — она, в отличие от
// rename, не заменяет существующий файл. Возвращает путь копии, если она
// создана этим вызовом; "" — копия не нужна или уже есть.
func keepPreV9File(path string) (string, error) {
	old, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil // свежая установка
		}
		return "", err
	}
	top, meta, err := sniffSchemaVersion(old)
	if err != nil {
		return "", nil // битый файл — Load его не принял бы, копировать нечего
	}
	var suffix string
	switch {
	case meta >= SchemaVersionV10:
		return "", nil
	case meta == SchemaVersionV9 || meta == SchemaVersionV8 || meta == SchemaVersionV7:
		suffix = fmt.Sprintf(".v%d.bak", meta)
	case meta >= 2 && meta <= 6 || (meta == 0 && top >= 2 && top <= 4):
		suffix = legacyBackupSuffix
	default:
		return "", nil
	}
	bak := path + suffix
	if _, err := os.Stat(bak); err == nil {
		return "", nil
	}
	tmp := bak + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return "", err
	}
	if _, err := f.Write(old); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	defer func() { _ = os.Remove(tmp) }()
	if err := os.Link(tmp, bak); err != nil {
		if os.IsExist(err) {
			return "", nil
		}
		// Файловая система без жёстких ссылок: rename, проверив ещё раз, что
		// копии нет.
		if _, statErr := os.Stat(bak); statErr == nil {
			return "", nil
		}
		if err := os.Rename(tmp, bak); err != nil {
			return "", err
		}
	}
	return bak, nil
}

// hasReferencedOutbounds — true если хотя бы одно Направление в s.Directions
// имеет непустой Ref (referenced shape, SPEC 058).
func hasReferencedOutbounds(s *State) bool {
	for _, ob := range s.Directions {
		if ob.Ref != "" {
			return true
		}
	}
	return false
}

// maybeBackupSPEC058 — копирует существующий state.json в state.json.pre-058.bak,
// если backup ещё не создан. Создаётся однократно перед первым перезаписыванием
// после миграции в SPEC 058 referenced shape (Lossless rollback гарантирован —
// юзер может вернуть .bak → state.json и установить предыдущий build).
//
// Идемпотентно: повторные вызовы — no-op.
func maybeBackupSPEC058(path string) error {
	backupPath := path + ".pre-058.bak"
	if _, err := os.Stat(backupPath); err == nil {
		return nil // backup уже есть
	}
	src, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // fresh install
		}
		return err
	}
	defer func() { _ = src.Close() }()
	dst, err := os.OpenFile(backupPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	defer func() { _ = dst.Close() }()
	_, err = io.Copy(dst, src)
	return err
}
