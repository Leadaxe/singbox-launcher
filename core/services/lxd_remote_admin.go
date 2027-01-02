package services

// Вызовы демона машины: команды, старт и стоп ядра, конфиг, файлы.

import (
	"context"
	"fmt"
	"time"

	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/lxdclient"
)

// Commands — именованные команды демона машины (SPEC 128 форка,
// GET /admin/commands). lxdclient.ErrCommandsUnsupported — ядро без команд
// или ключа "commands" в daemon.json нет.
//
// Блокирующий сетевой вызов — звать из горутины.
func (r *RemoteRegistry) Commands(id string) ([]lxdclient.Command, error) {
	return r.commandsCtx(context.Background(), id)
}

// CommandsWithin — тот же список со своим сроком (для heartbeat, см.
// HealthWithin). Звать из горутины.
func (r *RemoteRegistry) CommandsWithin(id string, timeout time.Duration) ([]lxdclient.Command, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return r.commandsCtx(ctx, id)
}

func (r *RemoteRegistry) commandsCtx(ctx context.Context, id string) ([]lxdclient.Command, error) {
	client, err := r.adminClient(id)
	if err != nil {
		return nil, err
	}
	return client.CommandsCtx(ctx)
}

// Command — одна команда с хвостом лога (GET /admin/commands/{name}).
// lxdclient.ErrCommandNotFound — команду убрали из конфига.
//
// Блокирующий сетевой вызов — звать из горутины.
func (r *RemoteRegistry) Command(id, name string) (lxdclient.Command, error) {
	client, err := r.adminClient(id)
	if err != nil {
		return lxdclient.Command{}, err
	}
	return client.CommandCtx(context.Background(), name)
}

// RunCommand запускает команду по имени, без входных данных
// (POST /admin/commands/{name}). *lxdclient.ErrCommandRunning — уже идёт
// (в ошибке текущий прогон); lxdclient.ErrCommandNotFound — имени нет.
//
// Блокирующий сетевой вызов — звать из горутины.
func (r *RemoteRegistry) RunCommand(id, name string) (lxdclient.Command, error) {
	client, err := r.adminClient(id)
	if err != nil {
		return lxdclient.Command{}, err
	}
	cmd, err := client.RunCommandCtx(context.Background(), name)
	if err == nil {
		debuglog.InfoLog("remote registry: command %q started on %q", name, id)
	}
	return cmd, err
}

// StartCore / StopCore — запуск и остановка ЯДРА на удалённой машине
// (SPEC 097).
//
// Демон переживает обе операции: он держит ядро внутри себя, а управляющий
// канал остаётся. Останов ядра рвёт VPN у всех, кто ходит через эту машину,
// поэтому вызывающий обязан спросить подтверждение.
//
// Блокирующие сетевые вызовы — звать из горутины.
func (r *RemoteRegistry) StartCore(id string) error {
	client, err := r.adminClient(id)
	if err != nil {
		return err
	}
	if err := client.Start(); err != nil {
		return fmt.Errorf("remote start: %w", err)
	}
	return nil
}

func (r *RemoteRegistry) StopCore(id string) error {
	client, err := r.adminClient(id)
	if err != nil {
		return err
	}
	if err := client.Stop(); err != nil {
		return fmt.Errorf("remote stop: %w", err)
	}
	return nil
}

// SyncResources заливает на машину rule-set'ы, на которые ссылается её
// конфиг (SPEC 063 форка ядра).
//
// Зачем: конфиг ссылается на `<state_dir>/resources/<name>`, и без этого шага
// ядро на той стороне не найдёт файл — apply пройдёт, а инстанс не
// поднимется. Порядок обязателен: сначала ресурсы, потом конфиг.
//
// Гоняет только изменённое: демон отдаёт sha256 каждого имени, и совпадающие
// пропускаются. На больших geo-базах это разница между «моментально» и
// «десятки мегабайт по Wi-Fi на каждый Deploy».
//
// 409 на PUT означает, что имя занято ссылкой из активного или last-good
// конфига, и демон отказался его перезаписывать (last-good лежит на диске,
// так что и при остановленном ядре тоже). Это не ошибка: прежняя копия
// согласована с конфигами машины, имя возвращается в kept и пишется в лог.
// 422 — демон не принял содержимое набора: на машине прежний файл, запись
// «имя: причина» возвращается в rejected.
//
// Блокирующие сетевые вызовы — звать из горутины.
func (r *RemoteRegistry) SyncResources(id string, files map[string][]byte) (kept, rejected []string, err error) {
	_, kept, rejected, err = r.syncResourcesCounted(id, files, func(int, int) {})
	return kept, rejected, err
}

// ApplyConfig отправляет конфиг на удалённую машину (SPEC 097).
//
// Демон валидирует конфиг сабпроцессом ДО подмены инстанса и откатывается
// на last-good, если новый не стартовал: неудачный деплой не оставит роутер
// без VPN. Ошибка 422 (ApplyError.Rejected) означает, что конфиг забракован
// и работающий инстанс не тронут вовсе.
//
// Блокирующий сетевой вызов — звать из горутины.
func (r *RemoteRegistry) ApplyConfig(id string, config []byte) ([]lxdclient.RefusedSetting, error) {
	client, err := r.adminClient(id)
	if err != nil {
		return nil, err
	}
	refused, err := client.Apply(config)
	if err != nil {
		return nil, fmt.Errorf("remote apply: %w", err)
	}
	debuglog.InfoLog("remote apply: config delivered to %q (%d bytes)", id, len(config))
	return refused, nil
}

// InfoCtx — паспорт демона машины id (GET /admin/info) со сроком ctx.
func (r *RemoteRegistry) InfoCtx(ctx context.Context, id string) (lxdclient.InfoData, error) {
	client, err := r.adminClient(id)
	if err != nil {
		return lxdclient.InfoData{}, err
	}
	return client.InfoCtx(ctx)
}

// clientConfig собирает подключение к записи реестра (адрес + пин + ключ).
// Запись и ключи читаются под одной блокировкой: пересопряжение меняет их
// вместе.
func (r *RemoteRegistry) clientConfig(id string) (lxdclient.Config, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	list, err := r.listLocked()
	if err != nil {
		return lxdclient.Config{}, err
	}
	for _, entry := range list {
		if entry.ID != id {
			continue
		}
		cfg := lxdclient.Config{
			Addr:              entry.Addr,
			ServerFingerprint: entry.ServerFingerprint,
			Secret:            entry.Secret,
			// Журнал обмена ведётся по ID записи: клиент здесь пересоздаётся на
			// каждый вызов, и без общего ключа история разговора с машиной
			// распадалась бы на одноразовые обрывки.
			LogKey: id,
		}
		// Identity нужна только TLS-каналу; plain-h2c демон (dev на loopback)
		// авторизует Bearer-секретом.
		if cfg.TLSEnabled() {
			identity, err := lxdclient.LoadOrCreateIdentity(r.identityDir(id))
			if err != nil {
				return lxdclient.Config{}, fmt.Errorf("remote registry: identity for %q: %w", id, err)
			}
			cfg.Identity = identity
		}
		return cfg, nil
	}
	return lxdclient.Config{}, fmt.Errorf("remote registry: unknown id %q", id)
}

// adminClient — REST-клиент к записи реестра.
func (r *RemoteRegistry) adminClient(id string) (*lxdclient.Client, error) {
	cfg, err := r.clientConfig(id)
	if err != nil {
		return nil, err
	}
	return lxdclient.New(cfg), nil
}

// Transport строит ProxyTransport к сохранённому подключению.
// Вызывающий отвечает за Close, когда транспорт больше не нужен.
func (r *RemoteRegistry) Transport(id string) (*LxdRemoteTransport, error) {
	cfg, err := r.clientConfig(id)
	if err != nil {
		return nil, err
	}
	return NewLxdRemoteTransport(cfg), nil
}
