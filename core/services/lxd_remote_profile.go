package services

// Перенос профиля Конфигуратора с машины на машину.

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"singbox-launcher/core/state"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/platform"
)

// CopyProfileFrom переносит НАСТРОЙКИ одной машины на другую (SPEC 098 §2.3).
//
// Настройки — это состояние визарда: источники, правила, DNS, переменные.
// Ровно то, что человек собирал руками и не хочет повторять на второй машине.
//
// Сопряжение при этом НЕ копируется, и это не упущение: клиентский ключ и пин
// сервера — мандат на КОНКРЕТНУЮ машину, общий ключ на две означал бы, что
// отзыв доступа на одном роутере отзывает его и на другом. Канал у каждой
// машины остаётся своим.
//
// Не копируются также собранный config.json, .srs и тела подписок: конфиг
// собран под платформу и ресурс-стор ИСХОДНОЙ машины, а .srs с телами
// подписок — производные, которые Save и Deploy восстановят у приёмника сами,
// уже под её пути. Копировать их значило бы разложить в папке машины файлы,
// про которые она не знает, откуда они.
//
// Целевое state.json перезаписывается — вызывающий обязан спросить
// подтверждение, если оно существует (StateExists).
func (r *RemoteRegistry) CopyProfileFrom(srcID, dstID string) error {
	if srcID == dstID {
		return fmt.Errorf("remote profile copy: source and target are the same machine")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	list, err := r.listLocked()
	if err != nil {
		return err
	}
	var dst *RemoteDaemon
	srcFound := false
	for i := range list {
		switch list[i].ID {
		case srcID:
			srcFound = true
		case dstID:
			dst = &list[i]
		}
	}
	if !srcFound {
		return fmt.Errorf("remote registry: unknown id %q", srcID)
	}
	if dst == nil {
		return fmt.Errorf("remote registry: unknown id %q", dstID)
	}

	srcPath := platform.GetWizardStatePathFor(r.dataDir, constants.ConfigTargetRemote, srcID)
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("machine %q has nothing to copy yet — configure it first", srcID)
		}
		return fmt.Errorf("remote profile copy: read %s: %w", srcPath, err)
	}

	// Платформа приёмника остаётся ЕГО собственной: state несёт
	// meta.target_platform/arch исходной машины, и копия «как есть» собрала бы
	// на mips-роутере конфиг под amd64 — молча, потому что визард читает
	// платформу как раз отсюда. Правим на месте, до записи.
	patched, err := retargetStateJSON(raw, dst.Target().GOOS, dst.Target().GOARCH)
	if err != nil {
		return fmt.Errorf("remote profile copy: %w", err)
	}

	dstPath := platform.GetWizardStatePathFor(r.dataDir, constants.ConfigTargetRemote, dstID)
	if err := state.WriteFile(dstPath, patched); err != nil {
		return fmt.Errorf("remote profile copy: %w", err)
	}
	debuglog.InfoLog("remote profile copy: %q → %q (%d bytes, retargeted to %s/%s)",
		srcID, dstID, len(patched), dst.Target().GOOS, dst.Target().GOARCH)
	return nil
}

// SetProfilePlatform ставит системе и архитектуре профиля машины то же, что в
// списке машин: сборка берёт их из профиля. nil — не менять. Правка для
// state.Update; менять нечего — state.ErrUnchanged.
func SetProfilePlatform(st *state.State, goos, goarch *string) error {
	if st.Target != constants.ConfigTargetRemote {
		return state.ErrUnchanged // платформы в профиле нет: действует список
	}
	platform, arch := st.TargetPlatform, st.TargetArch
	if goos != nil {
		platform = strings.TrimSpace(*goos)
	}
	if goarch != nil {
		arch = strings.TrimSpace(*goarch)
	}
	if platform == st.TargetPlatform && arch == st.TargetArch {
		return state.ErrUnchanged
	}
	st.TargetPlatform, st.TargetArch = platform, arch
	return nil
}

// retargetStateJSON переписывает meta.target_platform/target_arch в снятом
// состоянии визарда.
//
// Через generic map, а не через corestate.Load/Save: сквозной цикл прогнал бы
// чужое состояние через миграцию схемы и обратную сериализацию, и всё, что
// текущая in-memory модель не знает, потерялось бы при копировании. Здесь
// правятся два поля, остальной файл доезжает байт в байт.
func retargetStateJSON(raw []byte, goos, goarch string) ([]byte, error) {
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse source state: %w", err)
	}
	meta, ok := doc["meta"].(map[string]any)
	if !ok {
		// v2-v4: target-полей в файле ещё нет вовсе, и дописывать их в
		// legacy-раскладку нельзя — их читателя там нет. Отдаём как есть,
		// платформу приёмник возьмёт из реестра (RemoteDaemon.Target).
		return raw, nil
	}
	meta["target"] = constants.ConfigTargetRemote
	meta["target_platform"] = goos
	meta["target_arch"] = goarch
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("serialize state: %w", err)
	}
	return out, nil
}
