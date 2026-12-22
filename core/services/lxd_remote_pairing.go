package services

// Сопряжение машины: ключи клиента, повторное сопряжение, перенос
// машин из чужого реестра.

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/lxdclient"
	"singbox-launcher/internal/platform"
)

const (
	// identityRepairMark — папка с новой парой, пока идёт пересопряжение:
	// `<id>.repair-*`. Точки в ID не бывает (slugifyRemote).
	identityRepairMark = ".repair-"
	// identityRepairMaxAge — старше — остаток прерванного пересопряжения.
	identityRepairMaxAge = 10 * time.Minute
	// identityPrevSuffix — прежняя пара, пока новая запись не легла в реестр.
	identityPrevSuffix = ".prev"
)

// recoverIdentityDirs доводит до конца пересопряжения, оборванные вместе с
// программой: в брошенных папках лежат приватные ключи. Прежняя пара
// возвращается, только если новая не успела встать на место; встала — значит,
// демон её уже принял, и рабочая именно она.
func (r *RemoteRegistry) recoverIdentityDirs() {
	root := filepath.Dir(r.identityDir("x"))
	entries, err := os.ReadDir(root)
	if err != nil {
		return // машин ещё не было
	}
	remove := func(path string) {
		if err := os.RemoveAll(path); err != nil {
			debuglog.WarnLog("remote registry: remove leftover %s: %v", path, err)
		}
	}
	for _, e := range entries {
		path := filepath.Join(root, e.Name())
		if strings.Contains(e.Name(), identityRepairMark) {
			if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > identityRepairMaxAge {
				remove(path)
			}
			continue
		}
		dir := strings.TrimSuffix(path, identityPrevSuffix)
		if dir == path {
			continue
		}
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			if err := os.Rename(path, dir); err != nil {
				debuglog.WarnLog("remote registry: restore client keys %s: %v", dir, err)
			}
			continue
		}
		remove(path)
	}
}

// swapIdentityDir ставит папку ключей fresh на место dir целиком: пара никогда
// не бывает составлена из старого сертификата и нового ключа. Прежняя пара
// ждёт рядом: commit убирает её, rollback возвращает. Звать под mu.
func swapIdentityDir(fresh, dir string) (commit, rollback func(), err error) {
	prev := dir + identityPrevSuffix
	if err := os.RemoveAll(prev); err != nil {
		return nil, nil, err
	}
	hadPrev := true
	if err := os.Rename(dir, prev); os.IsNotExist(err) {
		hadPrev = false
	} else if err != nil {
		return nil, nil, err
	}
	rollback = func() {
		if err := os.RemoveAll(dir); err != nil {
			debuglog.ErrorLog("remote registry: drop new client keys %s: %v", dir, err)
			return
		}
		if hadPrev {
			if err := os.Rename(prev, dir); err != nil {
				debuglog.ErrorLog("remote registry: restore client keys %s: %v", dir, err)
			}
		}
	}
	if err := os.Rename(fresh, dir); err != nil {
		rollback()
		return nil, nil, err
	}
	return func() {
		if err := os.RemoveAll(prev); err != nil {
			debuglog.WarnLog("remote registry: remove old client keys %s: %v", prev, err)
		}
	}, rollback, nil
}

// Pair сопрягается с удалённым демоном по приглашению `адрес#отпечаток#код`
// и сохраняет подключение под именем name.
//
// Код приглашения одноразовый и сгорает после первого enroll, поэтому запись
// в реестр делается ТОЛЬКО после успешного enroll: иначе при ошибке сети мы
// сохранили бы подключение, которым уже нельзя воспользоваться повторно.
func (r *RemoteRegistry) Pair(inviteRaw, name, secret string) (RemoteDaemon, error) {
	return r.PairWithAddr(inviteRaw, name, "", secret)
}

// PairWithAddr — сопряжение с явным адресом подключения (SPEC 097).
//
// Демон печатает в приглашении СВОЙ listen-адрес. При listen 0.0.0.0 оттуда
// приезжает нерабочее значение, а при listen на LAN-интерфейсе — адрес,
// по которому мы можем быть недоступны. Пользователь указывает адрес, по
// которому реально достучится; пустой addr = взять из приглашения.
//
// Enroll всё равно идёт на АДРЕС ПОЛЬЗОВАТЕЛЯ: сопрягаться по одному адресу,
// а работать по другому — верный способ получить «сопряглись, но не
// подключается».
func (r *RemoteRegistry) PairWithAddr(inviteRaw, name, addr, secret string) (RemoteDaemon, error) {
	invite, err := lxdclient.ParseInvite(inviteRaw)
	if err != nil {
		return RemoteDaemon{}, err
	}
	if a := strings.TrimSpace(addr); a != "" {
		if _, _, splitErr := net.SplitHostPort(a); splitErr != nil {
			return RemoteDaemon{}, fmt.Errorf("address %q is not a valid host:port: %w", a, splitErr)
		}
		invite.Addr = a
	}

	// Enroll — без блокировки реестра; ID на это время занят.
	id, release, err := r.reserveID(name, invite.Addr)
	if err != nil {
		return RemoteDaemon{}, err
	}
	defer release()

	identity, err := lxdclient.LoadOrCreateIdentity(r.identityDir(id))
	if err != nil {
		return RemoteDaemon{}, fmt.Errorf("remote pair: identity: %w", err)
	}
	client := lxdclient.New(lxdclient.Config{
		Addr:              invite.Addr,
		ServerFingerprint: invite.ServerFingerprint,
		Identity:          identity,
		Secret:            secret,
	})
	if err := client.Enroll(invite.Code, "singbox-launcher"); err != nil {
		// Ключи оставляем: повторная попытка с новым кодом переиспользует их,
		// и на демоне не появится второй мусорный клиентский сертификат.
		return RemoteDaemon{}, fmt.Errorf("remote pair: enroll at %s: %w", invite.Addr, err)
	}

	entry := RemoteDaemon{
		ID:                id,
		Name:              strings.TrimSpace(name),
		Addr:              invite.Addr,
		ServerFingerprint: invite.ServerFingerprint,
		Secret:            secret,
		AddedAt:           time.Now().UTC().Format(time.RFC3339),
	}
	if entry.Name == "" {
		entry.Name = invite.Addr
	}
	// Список перечитывается: за время enroll его могли поменять.
	r.mu.Lock()
	defer r.mu.Unlock()
	list, err := r.listLocked()
	if err != nil {
		return RemoteDaemon{}, err
	}
	if err := r.saveLocked(append(list, entry)); err != nil {
		return RemoteDaemon{}, err
	}
	debuglog.InfoLog("remote pair: enrolled %q at %s", entry.Name, entry.Addr)
	return entry, nil
}

// RePair переcопрягает СУЩЕСТВУЮЩУЮ запись реестра по свежему приглашению.
//
// Зачем отдельно от Pair: сопряжение рвётся на ровном месте — демон
// переустановили, его state-каталог вычистили, клиента отозвали
// (`sing-box lxd client remove`) или у демона сменился серверный сертификат и
// пин перестал сходиться. Через Pair это лечилось «удалить машину и завести
// заново», а вместе с записью уходило ВСЁ её имущество: состояние визарда,
// снапшоты, собранный конфиг, .srs и тела подписок (Remove сносит
// GetRemoteMachineDir целиком). Пере-сопряжение — это про канал, а не про
// настройки, и терять настройки ради него незачем.
//
// Что меняется: пин сервера, клиентская пара и (если задан) адрес с секретом.
// Что остаётся: ID, а значит папка машины со всем содержимым, имя и платформа.
//
// Ключ ПЕРЕВЫПУСКАЕТСЯ, а не переиспользуется. Прежний мог быть отозван на той
// стороне — тогда enroll со старым сертификатом прошёл бы, а работа по mTLS
// всё равно упиралась бы в отзыв, и пользователь получил бы «сопряглись, но не
// подключается». Новая пара снимает этот класс отказа целиком; старая на
// демоне остаётся мусором, убрать её может только он сам.
//
// Блокирующий сетевой вызов — звать из горутины.
func (r *RemoteRegistry) RePair(id, inviteRaw, addr, secret string) (RemoteDaemon, error) {
	invite, err := lxdclient.ParseInvite(inviteRaw)
	if err != nil {
		return RemoteDaemon{}, err
	}
	if a := strings.TrimSpace(addr); a != "" {
		if _, _, splitErr := net.SplitHostPort(a); splitErr != nil {
			return RemoteDaemon{}, fmt.Errorf("address %q is not a valid host:port: %w", a, splitErr)
		}
		invite.Addr = a
	}

	if _, ok, err := r.Get(id); err != nil {
		return RemoteDaemon{}, err
	} else if !ok {
		return RemoteDaemon{}, fmt.Errorf("remote registry: unknown id %q", id)
	}

	// Новая пара рождается в своей папке и встаёт на место прежней только
	// после enroll: неудачная попытка не должна стоить живого сопряжения.
	dir := r.identityDir(id)
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return RemoteDaemon{}, fmt.Errorf("remote repair: identity: %w", err)
	}
	fresh, err := os.MkdirTemp(filepath.Dir(dir), filepath.Base(dir)+identityRepairMark+"*")
	if err != nil {
		return RemoteDaemon{}, fmt.Errorf("remote repair: identity: %w", err)
	}
	defer func() {
		if err := os.RemoveAll(fresh); err != nil {
			debuglog.WarnLog("remote repair: remove %s: %v", fresh, err)
		}
	}()
	identity, err := lxdclient.LoadOrCreateIdentity(fresh)
	if err != nil {
		return RemoteDaemon{}, fmt.Errorf("remote repair: identity: %w", err)
	}
	client := lxdclient.New(lxdclient.Config{
		Addr:              invite.Addr,
		ServerFingerprint: invite.ServerFingerprint,
		Identity:          identity,
		Secret:            secret,
	})
	if err := client.Enroll(invite.Code, "singbox-launcher"); err != nil {
		// Реестр не трогаем: код приглашения сгорел, но прежняя запись
		// (со старым пином и ключами) остаётся ровно такой, какой была. Перезаписать её
		// сейчас значило бы сломать ещё и то сопряжение, которое, может быть,
		// живо — а не отвечает, скажем, сама сеть.
		return RemoteDaemon{}, fmt.Errorf("remote repair: enroll at %s: %w", invite.Addr, err)
	}

	// Список читается после enroll: за это время его могли поменять, а саму
	// машину — удалить.
	r.mu.Lock()
	defer r.mu.Unlock()
	list, err := r.listLocked()
	if err != nil {
		return RemoteDaemon{}, err
	}
	idx := -1
	for i := range list {
		if list[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return RemoteDaemon{}, fmt.Errorf("remote registry: unknown id %q", id)
	}
	commit, rollback, err := swapIdentityDir(fresh, dir)
	if err != nil {
		return RemoteDaemon{}, fmt.Errorf("remote repair: identity: %w", err)
	}

	list[idx].Addr = invite.Addr
	list[idx].ServerFingerprint = invite.ServerFingerprint
	list[idx].Secret = secret
	// StateDir — свойство ТОЙ стороны, и после переустановки демона он мог
	// переехать. Забываем: следующий Health перечитает его из /admin/info.
	// Оставить прежний значило бы собирать конфиг с путями к ресурс-стору,
	// которого на машине больше нет.
	list[idx].StateDir = ""
	list[idx].ResourcesDir = ""
	if err := r.saveLocked(list); err != nil {
		rollback()
		return RemoteDaemon{}, err
	}
	commit()
	debuglog.InfoLog("remote repair: %q re-enrolled at %s (new client key)", list[idx].Name, list[idx].Addr)
	return list[idx], nil
}

// ImportPairedDaemon добавляет в реестр УЖЕ сопряжённое подключение —
// без enroll (SPEC 097).
//
// Зачем: сопряжение с демоном (адрес + пин + клиентский ключ) до этой спеки
// делалось единственным путём — PairDaemonWithInvite, который пишет в
// settings.json. Если сопрягались с чужой машиной, её данные затирали
// подключение к своему демону: поля-то одни. Импорт разрывает эту связь —
// реестр забирает подключение себе, а settings.json можно вернуть локальному
// демону.
//
// identitySrcDir — папка, откуда скопировать клиентскую пару (для
// импортируемого сопряжения это bin/daemon/). Ключ копируется, а не
// переиспользуется по ссылке: у каждой записи реестра свои ключи, иначе
// отзыв доступа на одной машине отзывал бы его на всех.
func (r *RemoteRegistry) ImportPairedDaemon(name, addr, fingerprint, secret, identitySrcDir string) (RemoteDaemon, error) {
	if strings.TrimSpace(addr) == "" {
		return RemoteDaemon{}, fmt.Errorf("remote import: empty address")
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	list, err := r.listLocked()
	if err != nil {
		return RemoteDaemon{}, err
	}
	// Уже импортировано (тот же адрес) — возвращаем существующую запись,
	// чтобы повторный импорт не плодил дубликаты.
	for _, d := range list {
		if strings.EqualFold(d.Addr, strings.TrimSpace(addr)) {
			return d, nil
		}
	}

	id := r.newIDLocked(name, addr, list)
	if strings.TrimSpace(identitySrcDir) != "" {
		if err := copyIdentity(identitySrcDir, r.identityDir(id)); err != nil {
			return RemoteDaemon{}, fmt.Errorf("remote import: copy identity: %w", err)
		}
	}
	entry := RemoteDaemon{
		ID:                id,
		Name:              strings.TrimSpace(name),
		Addr:              strings.TrimSpace(addr),
		ServerFingerprint: strings.ToLower(strings.TrimSpace(fingerprint)),
		Secret:            secret,
		AddedAt:           time.Now().UTC().Format(time.RFC3339),
	}
	if entry.Name == "" {
		entry.Name = entry.Addr
	}
	if err := r.saveLocked(append(list, entry)); err != nil {
		return RemoteDaemon{}, err
	}
	debuglog.InfoLog("remote import: %q at %s taken into the registry", entry.Name, entry.Addr)
	return entry, nil
}

// copyIdentity копирует клиентскую пару (cert+key) из src в dst.
func copyIdentity(src, dst string) error {
	if err := os.MkdirAll(dst, platform.DefaultDirMode); err != nil {
		return err
	}
	for _, name := range []string{"client_cert.pem", "client_key.pem"} {
		raw, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			return err
		}
		// 0600: приватный ключ клиента = полный мандат на демон.
		if err := os.WriteFile(filepath.Join(dst, name), raw, 0o600); err != nil {
			return err
		}
	}
	return nil
}

// ImportFrom сливает в реестр машины из remote-daemons.json ДРУГОЙ папки
// данных — прежней portable-копии, которую перенос SPEC 135 не видит.
//
// Слияние, не замена: машина с уже известным адресом пропускается, свои
// записи не трогаются. Вместе с записью едут клиентская пара (без неё mTLS не
// пустит, и запись была бы пустышкой) и state.json визарда машины; собранный
// config.json, .srs и тела подписок — нет, их Save и Deploy восстановят сами
// (как в CopyProfileFrom). Не нашлась пара — запись всё равно берём: канал
// чинится Edit → re-pair, который сохраняет запись и её настройки.
//
// Возвращает число добавленных машин.
func (r *RemoteRegistry) ImportFrom(path string) (int, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, fmt.Errorf("remote import: read: %w", err)
	}
	var src []RemoteDaemon
	if err := json.Unmarshal(raw, &src); err != nil {
		return 0, fmt.Errorf("remote import: parse %s: %w", path, err)
	}
	srcBin := filepath.Dir(path)

	r.mu.Lock()
	defer r.mu.Unlock()
	list, err := r.listLocked()
	if err != nil {
		return 0, err
	}
	added := 0
next:
	for _, d := range src {
		d.Addr = strings.TrimSpace(d.Addr)
		if d.Addr == "" {
			continue
		}
		for _, have := range list {
			if strings.EqualFold(have.Addr, d.Addr) {
				continue next
			}
		}
		// ID из чужого файла идёт в пути — берём только чистый slug.
		srcID := d.ID
		if srcID == "" || slugifyRemote(srcID) != srcID {
			srcID = ""
		}
		d.ID = srcID
		for _, have := range list {
			if have.ID == d.ID {
				d.ID = ""
				break
			}
		}
		if r.pairing[d.ID] {
			d.ID = ""
		}
		if d.ID == "" {
			d.ID = r.newIDLocked(d.Name, d.Addr, list)
		}
		if srcID != "" {
			if err := copyIdentity(filepath.Join(srcBin, constants.RemoteDaemonsDirName, srcID), r.identityDir(d.ID)); err != nil {
				debuglog.WarnLog("remote import: %q: client keys not copied: %v", d.Name, err)
			}
			srcState := filepath.Join(srcBin, constants.WizardStatesDirName, constants.ConfigTargetRemote, srcID, constants.WizardStateFileName)
			dstState := platform.GetWizardStatePathFor(r.dataDir, constants.ConfigTargetRemote, d.ID)
			if st, err := os.ReadFile(srcState); err == nil {
				if _, statErr := os.Stat(dstState); os.IsNotExist(statErr) {
					_ = os.MkdirAll(filepath.Dir(dstState), platform.DefaultDirMode)
					if err := os.WriteFile(dstState, st, platform.DefaultFileMode); err != nil {
						debuglog.WarnLog("remote import: %q: state not copied: %v", d.Name, err)
					}
				}
			}
		}
		if strings.TrimSpace(d.Name) == "" {
			d.Name = d.Addr
		}
		list = append(list, d)
		added++
		debuglog.InfoLog("remote import: %q at %s taken from %s", d.Name, d.Addr, path)
	}
	if added == 0 {
		return 0, nil
	}
	if err := r.saveLocked(list); err != nil {
		return 0, err
	}
	return added, nil
}
