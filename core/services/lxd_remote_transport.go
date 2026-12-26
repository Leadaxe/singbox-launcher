package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	"singbox-launcher/api"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	daemonpb "singbox-launcher/internal/daemonpb"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/lxdclient"
	"singbox-launcher/internal/textnorm"
	"singbox-launcher/internal/traffic"
)

// LxdRemoteTransport — ProxyTransport поверх gRPC-канала УДАЛЁННОГО демона
// `sing-box lxd` (SPEC 097).
//
// Зачем отдельно от daemonProxyTransport (core/backend_daemon_darwin.go): тот
// обслуживает демон, которым лаунчер сам управляет на ЭТОЙ машине — он привязан
// к жизненному циклу DaemonBackend (старт/стоп службы, supervise-стримы,
// state-dir). Здесь ничего этого нет: мы только клиент к чужому процессу на
// роутере/сервере, у которого свой жизненный цикл, и единственное, что нам
// нужно, — говорить те же RPC (GetGroups / SelectOutbound / URLTestOutbound).
//
// Реализует services.ProxyTransport, поэтому вкладка Servers работает с
// удалённым демоном ровно тем же кодом, что и с локальным ядром: смена
// endpoint'а не трогает UI (тот же шов, что SPEC 064 сделал для Clash-API).
//
// Транспорт независим от платформы: лаунчер на Windows может управлять
// linux-роутером. Демонный движок — macOS-only, но это про запуск СВОЕГО
// демона, а не про клиента к чужому.
type LxdRemoteTransport struct {
	client *lxdclient.Client

	mu   sync.Mutex
	conn *grpc.ClientConn

	// Кэш справочника устройств. Он опрашивается на каждой перерисовке
	// таблицы (раз в секунду), а меняется в масштабе часов — без кэша это
	// был бы HTTP-запрос к роутеру на каждый тик.
	clientsMu   sync.Mutex
	clientsAt   time.Time
	clientsMap  map[string]lxdclient.ClientInfo
	clientsErr  error
	clientsBusy bool

	// ts — ленивый стрим статуса tailnet и его кеш (SPEC 130,
	// lxd_remote_tailscale.go).
	ts tailscaleStream

	// oc — ленивый стрим статуса openconnect и его кеш (SPEC 167,
	// lxd_remote_openconnect.go).
	oc openConnectStream
}

// clientsInfoTTL — срок жизни кэша справочника устройств.
//
// Совпадает с кэшем самого демона: свой TTL короче означал бы запросы, на
// которые демон всё равно отвечает из своего кэша — те же данные ценой
// лишнего похода к роутеру.
const clientsInfoTTL = time.Minute

// streamResubscribeDelay — пауза между попытками переподписки оборвавшегося
// стрима. Обрыв штатен: Deploy/Start/Stop пересоздают инстанс ядра, и
// server-side стрим StartedService умирает вместе с ним.
const streamResubscribeDelay = 2 * time.Second

// streamConn возвращает живое gRPC-соединение (ленивый dial под mutex'ом) —
// общий пролог всех Subscribe*.
func (t *LxdRemoteTransport) streamConn() (*grpc.ClientConn, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.conn == nil {
		conn, dialErr := t.client.DialGRPC()
		if dialErr != nil {
			return nil, fmt.Errorf("lxd remote: dial %s: %w", t.client.AddrString(), dialErr)
		}
		t.conn = conn
	}
	return t.conn, nil
}

// runResilientStream держит подписку живой до cancel.
//
// Deploy/Start/Stop ядра рвёт server-side стрим, и одноразовая горутина,
// умирая вместе с ним, оставляла профайлер/статус немыми до Disconnect/
// Connect машины. Теперь обрыв — не конец: onDrop() сбрасывает накопленное
// состояние (закрытые ядром соединения не должны отображаться живыми), пауза,
// переподписка. Единственный штатный выход — отмена ctx вызывающим.
//
// attempt открывает стрим и потребляет его до терминальной ошибки; ошибка
// первой же подписки равнозначна обрыву — ядро могло быть остановлено в
// момент открытия окна, и подписка догонит его на старте.
func runResilientStream(ctx context.Context, name string, attempt func() error, onDrop func()) {
	go func() {
		for {
			err := attempt()
			if onDrop != nil {
				onDrop()
			}
			if ctx.Err() != nil {
				return
			}
			debuglog.DebugLog("lxd remote %s: stream closed: %v — resubscribe in %s", name, err, streamResubscribeDelay)
			select {
			case <-ctx.Done():
				return
			case <-time.After(streamResubscribeDelay):
			}
		}
	}()
}

// NewLxdRemoteTransport строит транспорт к удалённому демону по готовой
// конфигурации подключения (адрес + пин сервера + клиентская identity).
func NewLxdRemoteTransport(cfg lxdclient.Config) *LxdRemoteTransport {
	return &LxdRemoteTransport{client: lxdclient.New(cfg)}
}

// lxdRemoteRPCTimeout — дедлайн одного вызова. Заметно больше локального
// (15s в daemonProxyTransport): канал до роутера может идти через сам VPN,
// и на плохой линии 15s даёт ложные таймауты на ровном месте.
const lxdRemoteRPCTimeout = 25 * time.Second

// Addr — адрес удалённого демона (для статус-бейджа и логов).
func (t *LxdRemoteTransport) Addr() string { return t.client.AddrString() }

// Close закрывает gRPC-соединение. Идемпотентен: повторный вызов и вызов на
// неподключённом транспорте безопасны.
func (t *LxdRemoteTransport) Close() error {
	// Стрим статуса tailnet живёт с транспортом — гасим до соединения,
	// иначе runResilientStream переподпишется на закрытом conn и будет
	// молотить ошибки до отмены контекста.
	t.stopTailscaleStream()
	t.stopOpenConnectStream()
	t.client.CloseIdleConnections()
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.conn == nil {
		return nil
	}
	err := t.conn.Close()
	t.conn = nil
	return err
}

// Reconnect заставляет транспорт набрать соединение с машиной заново, не
// дожидаясь, пока прежнее умрёт само. Зовёт heartbeat на двух переходах.
//
// force=true — машина замолчала: сокет рвётся безусловно. Его маршрут мог
// пропасть (сменился Wi-Fi, роутер перезагрузился), а для ОС он ещё минуты
// «открыт» до TCP keepalive, и вызовы на нём висят по 25 секунд.
//
// force=false — машина ответила снова: готовый канал не трогаем — после
// срыва на первом переходе это уже новый рабочий сокет, и рвать его значило
// бы ронять только что прошедшие запросы и стримы. Иначе gRPC либо держит
// недонабранный сокет, либо пережидает backoff, который растёт до двух
// минут: сбрасываем и набираем сразу.
//
// Объект соединения остаётся прежним: рвётся только сокет под ним, поэтому
// стримы статуса переподписываются сами (runResilientStream), а висящие
// вызовы сразу получают ошибку. Может ждать до reconnectNoticeTimeout —
// не звать с UI-потока.
func (t *LxdRemoteTransport) Reconnect(force bool) {
	t.mu.Lock()
	conn := t.conn
	t.mu.Unlock()
	if conn == nil {
		return
	}
	ready := conn.GetState() == connectivity.Ready
	if ready && !force {
		return
	}
	dropped := t.client.DropGRPCSockets()
	debuglog.DebugLog("lxd remote: reconnect %s (%d socket(s) dropped)", t.client.AddrString(), dropped)
	// gRPC замечает обрыв сокета не мгновенно: долю секунды канал ещё числится
	// готовым, и вызов, ушедший в этот зазор, попал бы на умирающий транспорт.
	// Дожидаемся, пока канал сам признает разрыв.
	if dropped > 0 && ready {
		ctx, cancel := context.WithTimeout(context.Background(), reconnectNoticeTimeout)
		conn.WaitForStateChange(ctx, connectivity.Ready)
		cancel()
	}
	// Сокета могло и не быть — соединение пережидает backoff после неудачных
	// наборов. Сбрасываем ожидание и набираем сразу.
	conn.ResetConnectBackoff()
	conn.Connect()
}

// reconnectNoticeTimeout — сколько Reconnect ждёт, пока канал заметит обрыв
// своего сокета. Обычно это миллисекунды; срок — страховка от вечного
// ожидания, поэтому Reconnect зовут вне UI-потока.
const reconnectNoticeTimeout = time.Second

// WaitReady ждёт, пока соединение с машиной будет готово к вызовам, не дольше
// timeout; true — готово. Соединения ещё нет (ни одного вызова не было) —
// ждать нечего: первый же вызов наберёт его сам.
func (t *LxdRemoteTransport) WaitReady(timeout time.Duration) bool {
	t.mu.Lock()
	conn := t.conn
	t.mu.Unlock()
	if conn == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	for {
		state := conn.GetState()
		if state == connectivity.Ready {
			return true
		}
		if !conn.WaitForStateChange(ctx, state) {
			return false
		}
	}
}

// rpc возвращает клиента StartedService с контекстом под один вызов.
//
// Соединение создаётся лениво и переиспользуется: grpc.NewClient не
// коннектится немедленно, поэтому «дозвон» происходит на первом RPC, а
// разрывы канала grpc-go лечит сам (reconnect с backoff внутри ClientConn).
func (t *LxdRemoteTransport) rpc() (daemonpb.StartedServiceClient, context.Context, context.CancelFunc, error) {
	t.mu.Lock()
	if t.conn == nil {
		conn, err := t.client.DialGRPC()
		if err != nil {
			t.mu.Unlock()
			return nil, nil, nil, fmt.Errorf("lxd remote: dial %s: %w", t.client.AddrString(), err)
		}
		t.conn = conn
	}
	conn := t.conn
	t.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), lxdRemoteRPCTimeout)
	return daemonpb.NewStartedServiceClient(conn), ctx, cancel, nil
}

// rpcForURLTest — как rpc, но дедлайн не короче бюджета url-теста: при
// бюджете выше 25 секунд медленный узел возвращал бы транспортную ошибку
// вместо честной цифры, причём локальная проба той же цепочки при этом
// работала бы — расхождение транспортов на ровном месте.
func (t *LxdRemoteTransport) rpcForURLTest() (daemonpb.StartedServiceClient, context.Context, context.CancelFunc, error) {
	return t.rpcForURLTestWithin(api.GetPingTestTimeoutMs())
}

func (t *LxdRemoteTransport) rpcForURLTestWithin(timeoutMs int) (daemonpb.StartedServiceClient, context.Context, context.CancelFunc, error) {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return nil, nil, nil, err
	}
	budget := time.Duration(timeoutMs)*time.Millisecond + 5*time.Second
	if budget <= lxdRemoteRPCTimeout {
		return client, ctx, cancel, nil
	}
	cancel()
	longCtx, longCancel := context.WithTimeout(context.Background(), budget)
	return client, longCtx, longCancel, nil
}

// GroupProxies implements ProxyTransport через GetGroups.
func (t *LxdRemoteTransport) GroupProxies(group string) ([]api.ProxyInfo, string, error) {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return nil, "", err
	}
	defer cancel()
	groups, err := client.GetGroups(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, "", fmt.Errorf("lxd remote GetGroups: %w", err)
	}
	// Пустая группа = список ещё не прочитан у машины (панель успела дёрнуть
	// refresh раньше). Спрашивать ядро про группу "" бессмысленно, а
	// «group "" not found» читается как поломка на той стороне.
	if strings.TrimSpace(group) == "" {
		return nil, "", errRemoteGroupUnknown
	}
	proxies, selected, ok, err := ProxyInfosFromGroups(groups, group, func(tag string) (*daemonpb.Group, error) {
		return FetchGroup(ctx, client, tag)
	})
	if err != nil {
		return nil, "", fmt.Errorf("lxd remote: %w", err)
	}
	if !ok {
		return nil, "", fmt.Errorf("lxd remote: group %q not found", group)
	}
	return proxies, selected, nil
}

// GroupDetail implements GroupDetailSource: одна группа целиком (GetGroup).
func (t *LxdRemoteTransport) GroupDetail(tag string) (*daemonpb.Group, error) {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return nil, err
	}
	defer cancel()
	g, err := FetchGroup(ctx, client, tag)
	if err != nil {
		return nil, fmt.Errorf("lxd remote: %w", err)
	}
	return g, nil
}

// GroupsSnapshot implements GroupsSnapshotSource: один GetGroups (RPC есть
// у любого демона, поэтому со старыми машинами совместимо).
func (t *LxdRemoteTransport) GroupsSnapshot() (func(group string) ([]api.ProxyInfo, string, error), error) {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return nil, err
	}
	defer cancel()
	groups, err := client.GetGroups(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, fmt.Errorf("lxd remote GetGroups: %w", err)
	}
	return func(group string) ([]api.ProxyInfo, string, error) {
		if strings.TrimSpace(group) == "" {
			return nil, "", errRemoteGroupUnknown
		}
		// Урезанная группа дочитывается своим вызовом: контекст снимка к
		// этому моменту уже закрыт.
		proxies, selected, ok, err := ProxyInfosFromGroups(groups, group, t.GroupDetail)
		if err != nil {
			return nil, "", err
		}
		if !ok {
			return nil, "", fmt.Errorf("lxd remote: group %q not found", group)
		}
		return proxies, selected, nil
	}, nil
}

// ProxyInfosFromGroups разворачивает ответ GetGroups в строки группы group;
// ok=false — такой группы в ответе нет.
//
// Общий для обоих gRPC-транспортов — удалённого и локального демона
// (core/backend_daemon_darwin.go): цикл жил копией в каждом, и одна ошибка
// сидела в обоих.
//
// Now строки — выбор САМОЙ строки, когда она группа, как поле "now" на
// Clash-пути. Не отметка «эту строку выбрала просматриваемая группа»: выбор
// группы уходит вторым значением, и подсветка выбранной строки рисуется по
// нему. Прежняя подстановка Now=selected у выбранной строки давала подпись
// «🚩 [3] fastest ‣ proxy-out-auto» — вложенная группа показывала саму себя
// вместо узла, через который идёт трафик. GetGroups отдаёт все группы разом,
// поэтому выбор вложенной берётся из того же ответа, без запроса на строку.
//
// Урезанную группу (lx.51: в списке не больше 10 узлов) дочитывает full;
// ошибка дочитывания — ошибка вызова: показать первые 10 как всю группу
// нельзя. full = nil — дочитывать нечем, отдаётся то, что пришло.
func ProxyInfosFromGroups(groups *daemonpb.Groups, group string, full GroupFetcher) (proxies []api.ProxyInfo, selected string, ok bool, err error) {
	selectedByTag := make(map[string]string, len(groups.GetGroup()))
	var target *daemonpb.Group
	for _, g := range groups.GetGroup() {
		selectedByTag[g.GetTag()] = g.GetSelected()
		if target == nil && g.GetTag() == group {
			target = g
		}
	}
	if target == nil {
		return nil, "", false, nil
	}
	if groupTruncated(target) && full != nil {
		whole, ferr := full(group)
		if ferr != nil {
			return nil, "", true, ferr
		}
		target = whole
	}
	proxies = make([]api.ProxyInfo, 0, len(target.GetItems()))
	for _, item := range target.GetItems() {
		info := api.ProxyInfo{
			Name:      item.GetTag(),
			ClashType: item.GetType(),
			Delay:     int64(item.GetUrlTestDelay()),
		}
		// Задержка в ответе GetGroups — замер ядра, не пинг лаунчера.
		info.DelayFromCore = info.Delay > 0
		info.CoreDelay = info.Delay
		if now := selectedByTag[item.GetTag()]; now != "" {
			info.Now = now
			info.NowDisplay = textnorm.NormalizeProxyDisplay(now)
		}
		proxies = append(proxies, info)
	}
	return proxies, target.GetSelected(), true, nil
}

// SwitchProxy implements ProxyTransport через SelectOutbound.
func (t *LxdRemoteTransport) SwitchProxy(group, name string) error {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return err
	}
	defer cancel()
	if _, err := client.SelectOutbound(ctx, &daemonpb.SelectOutboundRequest{
		GroupTag: group, OutboundTag: name,
	}); err != nil {
		return fmt.Errorf("lxd remote SelectOutbound: %w", err)
	}
	return nil
}

// Delay implements ProxyTransport через URLTestOutbound (точечный URL-тест
// одного узла на СТОРОНЕ роутера — меряется его канал, а не наш).
func (t *LxdRemoteTransport) Delay(proxyName string) (int64, error) {
	return t.DelayTo(proxyName, "", 0)
}

// DelayTo — тот же замер до своего адреса и со своим сроком; "" и 0 — адрес и
// срок пинга из настроек.
func (t *LxdRemoteTransport) DelayTo(proxyName, link string, timeoutMs int) (int64, error) {
	if link == "" {
		link = api.GetPingTestURL()
	}
	if timeoutMs <= 0 {
		timeoutMs = api.GetPingTestTimeoutMs()
	}
	client, ctx, cancel, err := t.rpcForURLTestWithin(timeoutMs)
	if err != nil {
		return 0, err
	}
	defer cancel()
	resp, err := client.URLTestOutbound(ctx, &daemonpb.URLTestOutboundRequest{
		OutboundTag: proxyName,
		Link:        link,
		// Timeout — миллисекунды (uint32); Interval у Subscribe* —
		// наносекунды, их легко перепутать.
		// Бюджет настраиваемый и единый во всех трёх транспортах: classic
		// GetDelay шлёт его же в query-параметре timeout.
		Timeout: uint32(timeoutMs),
	})
	if err != nil {
		return 0, fmt.Errorf("lxd remote URLTestOutbound: %w", err)
	}
	// Ядро сообщает неуспех теста полем error, а не gRPC-ошибкой: без этой
	// ветки недоступный узел показывался бы задержкой 0 мс, то есть «самым
	// быстрым» в списке.
	if msg := resp.GetError(); msg != "" {
		return 0, fmt.Errorf("%s", msg)
	}
	return int64(resp.GetDelay()), nil
}

// Убедимся на компиляции, что транспорт реализует интерфейс.
var _ ProxyTransport = (*LxdRemoteTransport)(nil)
var _ GroupDetailSource = (*LxdRemoteTransport)(nil)

// SubscribeGroupSelection следит за выбранным узлом группы (SPEC 097).
//
// Поток пушится ядром по событию перевыбора, а не по таймеру, поэтому окно
// узла отражает смену само — без опроса. Разовый GetGroups показал бы снимок
// на момент открытия и «замёрз» бы: у least_test перевыбор случается по
// результатам url-теста, то есть в любой момент.
//
// onSelected зовётся при КАЖДОМ кадре, включая повтор того же значения:
// фильтрацию оставляем вызывающему (у UI свой критерий «изменилось»).
// Пустой selected — валидное состояние (ядро не в STARTED), не ошибка.
//
// Возвращает функцию отмены: вызывающий обязан её позвать при закрытии окна,
// иначе стрим и горутина переживут его.
func (t *LxdRemoteTransport) SubscribeGroupSelection(group string, onSelected func(string)) (cancel func(), err error) {
	conn, err := t.streamConn()
	if err != nil {
		return nil, err
	}
	return SubscribeGroupSelectionOn(conn, group, onSelected), nil
}

// SubscribeGroupsChanged зовёт onChange на каждый кадр SubscribeGroups: ядро
// шлёт его при перевыборе узла и при каждом обновлении задержек своих
// url-тестов. Окна, показывающие замеры ядра, перечитывают их по этому
// сигналу, а не только при открытии. Отмена — как у SubscribeGroupSelection.
func (t *LxdRemoteTransport) SubscribeGroupsChanged(onChange func()) (cancel func(), err error) {
	conn, err := t.streamConn()
	if err != nil {
		return nil, err
	}
	return SubscribeGroupsOn(conn, func(*daemonpb.Groups) { onChange() }), nil
}

// SubscribeGroupsOn держит стрим SubscribeGroups на готовом соединении и
// отдаёт каждый кадр в onGroups. Общий для удалённой машины и своего демона
// (core/backend_daemon.go): RPC один и тот же. Стрим переподписывается после
// обрыва сам; единственный выход — вызов возвращённой отмены.
func SubscribeGroupsOn(conn *grpc.ClientConn, onGroups func(*daemonpb.Groups)) (cancel func()) {
	// Собственный контекст: стрим живёт, пока открыто окно, и не связан с
	// дедлайном одиночного RPC.
	ctx, cancelCtx := context.WithCancel(context.Background())
	runResilientStream(ctx, "groups", func() error {
		stream, serr := daemonpb.NewStartedServiceClient(conn).SubscribeGroups(ctx, &emptypb.Empty{})
		if serr != nil {
			return serr
		}
		for {
			groups, recvErr := stream.Recv()
			if recvErr != nil {
				return recvErr
			}
			onGroups(groups)
		}
	}, nil)
	return cancelCtx
}

// SubscribeGroupSelectionOn — SubscribeGroupsOn, суженный до выбранного узла
// одной группы.
func SubscribeGroupSelectionOn(conn *grpc.ClientConn, group string, onSelected func(string)) (cancel func()) {
	return SubscribeGroupsOn(conn, func(groups *daemonpb.Groups) {
		for _, g := range groups.GetGroup() {
			if g.GetTag() == group {
				onSelected(g.GetSelected())
				break
			}
		}
	})
}

// ChainPositionInfo / ChainInfo — состояние цепочки удалённого ядра
// (SPEC 110).
//
// Общие для своего демона и удалённой машины: core держит на них алиасы
// (core.ChainInfo), RPC один и тот же.
type ChainPositionInfo struct {
	Tag         string
	Now         string
	IsGroup     bool
	Transparent bool
	// Disabled — позиция выключена пользователем в рантайме (SPEC 075 ядра),
	// состояние живёт в cache-file удалённого ядра.
	Disabled bool
	// Errors — отказы дозвона через хоп этой позиции у ядра.
	Errors int64
}

type ChainInfo struct {
	Tag       string
	Positions []ChainPositionInfo
	// Dials, Errors — счётчики дозвонов цепочки и их отказов у ядра.
	Dials  int64
	Errors int64
}

// ChainInfoFromPB переводит ответ GetChainStatus во внутренний тип.
func ChainInfoFromPB(c *daemonpb.ChainState) ChainInfo {
	out := ChainInfo{
		Tag:       c.GetTag(),
		Positions: make([]ChainPositionInfo, 0, len(c.GetPositions())),
		Dials:     c.GetDials(),
		Errors:    c.GetErrors(),
	}
	for _, p := range c.GetPositions() {
		if p == nil {
			continue
		}
		out.Positions = append(out.Positions, ChainPositionInfo{
			Tag:         p.GetTag(),
			Now:         p.GetNow(),
			IsGroup:     p.GetIsGroup(),
			Transparent: p.GetTransparent(),
			Disabled:    p.GetDisabled(),
			Errors:      p.GetErrors(),
		})
	}
	return out
}

// ChainStatus — состояние цепочки удалённого ядра по тегу (lx-RPC
// GetChainStatus, SPEC 165 ядра).
func (t *LxdRemoteTransport) ChainStatus(tag string) (ChainInfo, error) {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return ChainInfo{}, err
	}
	defer cancel()
	st, err := client.GetChainStatus(ctx, &daemonpb.GetChainStatusRequest{Tag: tag})
	if err != nil {
		return ChainInfo{}, fmt.Errorf("lxd remote GetChainStatus: %w", err)
	}
	return ChainInfoFromPB(st), nil
}

// ProbeLayer — задержка префикса цепочки НА СТОРОНЕ роутера: меряется его
// канал, а не наш, как и обычный Delay выше.
//
// pos < 0 — сама цепочка целиком. Схема служебного тега принадлежит ядру и
// собирается общим config.ChainLayerTag, чтобы локальный и удалённый пути
// не разошлись.
func (t *LxdRemoteTransport) ProbeLayer(chainTag string, pos int) (int64, string, error) {
	client, ctx, cancel, err := t.rpcForURLTest()
	if err != nil {
		return 0, "", err
	}
	defer cancel()
	tag := chainTag
	if pos >= 0 {
		tag = config.ChainLayerTag(chainTag, pos)
	}
	resp, err := client.URLTestOutbound(ctx, &daemonpb.URLTestOutboundRequest{
		OutboundTag: tag,
		Link:        api.GetPingTestURL(),
		Timeout:     uint32(api.GetPingTestTimeoutMs()),
	})
	if err != nil {
		return 0, "", fmt.Errorf("lxd remote URLTestOutbound: %w", err)
	}
	// Ошибка ЯДРА приходит полем, а не gRPC-ошибкой: «хоп не поднялся» —
	// это диагноз для пользователя, и глотать его нельзя.
	return int64(resp.GetDelay()), resp.GetError(), nil
}

// ErrChainToggleUnsupported — удалённое ядро старше lx.28: метод объявлен
// в proto, реализации нет. Дубль core.ErrChainToggleUnsupported по той же
// причине, что и типы выше: core импортирует services, не наоборот.
var ErrChainToggleUnsupported = errors.New("core does not support chain position toggle — update the core")

// SetPositionEnabled — тумблер позиции цепочки на УДАЛЁННОМ ядре
// (SPEC 075 ядра). Состояние хранит его cache-file, не наш state.
func (t *LxdRemoteTransport) SetPositionEnabled(chainTag string, pos int, enabled bool) error {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return err
	}
	defer cancel()
	_, err = client.SetChainPositionEnabled(ctx, &daemonpb.SetChainPositionEnabledRequest{
		ChainTag: chainTag,
		Position: int32(pos),
		Enabled:  enabled,
	})
	if err != nil {
		if status.Code(err) == codes.Unimplemented {
			return ErrChainToggleUnsupported
		}
		return fmt.Errorf("lxd remote SetChainPositionEnabled: %w", err)
	}
	return nil
}

// OutboundConfig — узел, как его видит работающее ядро (GetOutboundConfig,
// SPEC 165 ядра). Original — как написано в конфиге, Effective — как работает
// после lx-предобработки (перехват цепочкой, rewrite, выравнивание MTU),
// Changes — что, откуда и чем изменено, в порядке применения. У хопа цепочки
// (`chain-hop`) Original и Changes пусты.
type OutboundConfig struct {
	Tag       string                 `json:"tag"`
	Original  json.RawMessage        `json:"original,omitempty"`
	Effective json.RawMessage        `json:"effective"`
	Changes   []OutboundConfigChange `json:"changes,omitempty"`
}

// OutboundConfigChange — одна правка ядра. From/To — JSON-значения поля; нет
// From — поле появилось, нет To — снято. By — кто правил: `type` из закрытого
// списка ядра (`chain`, `chain_rewrite`, `mtu_align`) и его подробности.
type OutboundConfigChange struct {
	Field string          `json:"field"`
	From  json.RawMessage `json:"from,omitempty"`
	To    json.RawMessage `json:"to,omitempty"`
	By    map[string]any  `json:"by,omitempty"`
}

// ParseOutboundConfig разбирает ответ GetOutboundConfig.
func ParseOutboundConfig(content string) (OutboundConfig, error) {
	var out OutboundConfig
	if err := json.Unmarshal([]byte(content), &out); err != nil {
		return OutboundConfig{}, fmt.Errorf("outbound config: %w", err)
	}
	return out, nil
}

// OutboundConfig — узел удалённого ядра по тегу (lx-RPC GetOutboundConfig).
func (t *LxdRemoteTransport) OutboundConfig(tag string) (OutboundConfig, error) {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return OutboundConfig{}, err
	}
	defer cancel()
	resp, err := client.GetOutboundConfig(ctx, &daemonpb.GetOutboundConfigRequest{Tag: tag})
	if err != nil {
		return OutboundConfig{}, fmt.Errorf("lxd remote GetOutboundConfig: %w", err)
	}
	return ParseOutboundConfig(resp.GetContent())
}

// EffectiveConfig — весь конфиг удалённого ядра после lx-предобработки
// (lx-RPC GetEffectiveConfig).
func (t *LxdRemoteTransport) EffectiveConfig() (string, error) {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return "", err
	}
	defer cancel()
	resp, err := client.GetEffectiveConfig(ctx, &emptypb.Empty{})
	if err != nil {
		return "", fmt.Errorf("lxd remote GetEffectiveConfig: %w", err)
	}
	return resp.GetContent(), nil
}

// PoolSlot — слот пула балансировщика (SPEC 097). Общий для своего демона и
// удалённой машины: RPC один и тот же.
//
// Quarantined, Connections, ConfirmedFailures — самовосстановление round_robin
// (SPEC 138 ядра): узел выведен из ротации за то, что рвёт соединения чаще
// соседей; счётчики слота с момента, как узел его занял (ядро делит их пополам
// на 256 соединениях — это не итог за всё время). Ядро без SPEC 138 отдаёт нули.
type PoolSlot struct {
	Slot              uint32
	Tag               string
	Delay             uint32
	Quarantined       bool
	Connections       uint32
	ConfirmedFailures uint32
}

// PoolState — пул группы целиком: слоты и состояние самовосстановления
// группы (SPEC 138 ядра). ShiftedKeys — ключи закрепления, сдвинутые со своего
// слота; MarkedKeys — ключи, помеченные как проблема адреса; Frozen —
// самовосстановление после сигнала платформы (сон, смена сети, скачок часов)
// пока ничего не выводит, FrozenSeconds — сколько осталось, с округлением вверх.
type PoolState struct {
	Slots         []PoolSlot
	ShiftedKeys   uint32
	MarkedKeys    uint32
	Frozen        bool
	FrozenSeconds uint32
}

// PoolStateFromPB переводит ответ GetPool в PoolState.
func PoolStateFromPB(pool *daemonpb.PoolList) PoolState {
	out := PoolState{
		Slots:         make([]PoolSlot, 0, len(pool.GetSlots())),
		ShiftedKeys:   pool.GetShiftedKeys(),
		MarkedKeys:    pool.GetMarkedKeys(),
		Frozen:        pool.GetFrozen(),
		FrozenSeconds: pool.GetFrozenSeconds(),
	}
	for _, s := range pool.GetSlots() {
		out.Slots = append(out.Slots, PoolSlot{
			Slot:              s.GetSlot(),
			Tag:               s.GetTag(),
			Delay:             s.GetDelay(),
			Quarantined:       s.GetQuarantined(),
			Connections:       s.GetConnections(),
			ConfirmedFailures: s.GetConfirmedFailures(),
		})
	}
	return out
}

// PoolState — живой пул urltest-группы удалённого ядра (lx-RPC GetPool).
//
// Тот же RPC, что у локального демона: активный узел группы виден только
// работающему ядру, из конфига его не вычислить.
func (t *LxdRemoteTransport) PoolState(group string) (PoolState, error) {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return PoolState{}, err
	}
	defer cancel()
	pool, err := client.GetPool(ctx, &daemonpb.GetPoolRequest{GroupTag: group})
	if err != nil {
		return PoolState{}, fmt.Errorf("lxd remote GetPool: %w", err)
	}
	return PoolStateFromPB(pool), nil
}

// Groups возвращает список тегов selector-групп удалённого ядра. Нужен
// вкладке Servers, чтобы наполнить выпадающий список групп: локальный путь
// берёт их из config.json, а для чужой машины файла у нас нет.
func (t *LxdRemoteTransport) Groups() ([]string, error) {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return nil, err
	}
	defer cancel()
	groups, err := client.GetGroups(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, fmt.Errorf("lxd remote GetGroups: %w", err)
	}
	// Только РУЧНЫЕ группы (selector) — те, где узел выбирает пользователь.
	//
	// GetGroups отдаёт все группы ядра подряд, включая urltest (`auto-proxy-out`,
	// «Авто | Лучший сервер») и группы-обёртки вокруг отдельных узлов. В
	// дропдауне селектора им не место: выбор внутри urltest делает само ядро по
	// задержке, и подмена его руками ничего не решает.
	//
	// Тот же критерий, что у локальной стороны (GetSelectorGroupsFromConfig
	// отбирает outbounds с type=="selector"), — иначе список групп на Remote и
	// на Local означал бы разное.
	tags := make([]string, 0, len(groups.GetGroup()))
	for _, g := range groups.GetGroup() {
		if !strings.EqualFold(g.GetType(), "selector") {
			continue
		}
		if tag := g.GetTag(); tag != "" {
			tags = append(tags, tag)
		}
	}
	return tags, nil
}

// errRemoteGroupUnknown — группа машины ещё не известна лаунчеру.
//
// Не ошибка машины: список групп читается у неё после соединения, и до этого
// момента спрашивать «дай узлы группы ""» нечего. Вызывающий показывает
// подсказку вместо диалога с сырым RPC-текстом.
var errRemoteGroupUnknown = errors.New("remote group is not known yet")

// IsRemoteGroupUnknown — проверка для UI-слоя.
func IsRemoteGroupUnknown(err error) bool { return errors.Is(err, errRemoteGroupUnknown) }

// SubscribeConnections открывает стрим соединений УДАЛЁННОЙ машины и
// возвращает источник снимков для traffic-профайлера (SPEC 059).
//
// Профайлер у каждой машины свой, как и список каналов: смотреть на свои
// соединения, когда открыт профайлер роутера, — то же самое, что показывать
// узлы чужого ядра под именем выбранной машины.
//
// Стрим живёт до вызова cancel (закрытия окна), поэтому контекст собственный,
// не связанный с дедлайном одиночного RPC.
//
// Трекер отдаёт снимок соединений (Snapshot) и отказы правил (Rejected).
func (t *LxdRemoteTransport) SubscribeConnections() (tracker *traffic.ConnTracker, cancel func(), err error) {
	conn, err := t.streamConn()
	if err != nil {
		return nil, nil, err
	}

	ctx, cancelCtx := context.WithCancel(context.Background())
	tracker = traffic.NewConnTracker()
	runResilientStream(ctx, "conns", func() error {
		stream, serr := daemonpb.NewStartedServiceClient(conn).SubscribeConnections(ctx,
			&daemonpb.SubscribeConnectionsRequest{
				// Интервал в НАНОСЕКУНДАХ (демон клампит снизу 200 мс). Прислать
				// сюда «1000», подумав про миллисекунды, — значит попросить тикер
				// раз в микросекунду и сжечь CPU на той стороне; так уже было.
				Interval:       int64(time.Second),
				IncludeRefused: true, // отказы правил reject, SPEC 216
			})
		if serr != nil {
			return serr
		}
		for {
			events, recvErr := stream.Recv()
			if recvErr != nil {
				return recvErr
			}
			tracker.ApplyBatch(events)
		}
		// Обрыв стрима: соединения, которые мы помним, больше не
		// подтверждены — Reset делает runResilientStream через onDrop.
	}, tracker.Reset)

	return tracker, cancelCtx, nil
}

// SubscribeDNSQueries открывает стрим DNS-запросов машины.
//
// includeAnswers=true обязателен: без ответов не восстановить CNAME-цепочку,
// а именно она отвечает на вопрос «куда на самом деле ушёл домен».
func (t *LxdRemoteTransport) SubscribeDNSQueries(onQuery func(DNSQuery)) (cancel func(), err error) {
	conn, err := t.streamConn()
	if err != nil {
		return nil, err
	}

	ctx, cancelCtx := context.WithCancel(context.Background())
	runResilientStream(ctx, "dns", func() error {
		stream, serr := daemonpb.NewStartedServiceClient(conn).SubscribeDNSQueries(ctx,
			&daemonpb.SubscribeDNSQueriesRequest{IncludeAnswers: true})
		if serr != nil {
			return serr
		}
		for {
			ev, recvErr := stream.Recv()
			if recvErr != nil {
				return recvErr
			}
			onQuery(DNSQueryFromProto(ev))
		}
	}, nil)
	return cancelCtx, nil
}

// --- Справочники и статус машины (SPEC 059, рецепт из lxd-grpc-api.md) ----

// RemoteRule — одно правило маршрутизации машины.
type RemoteRule struct {
	Type    string
	Payload string
	Action  string
}

// Rules возвращает таблицу правил ядра машины.
//
// Нужна, чтобы расшифровать Connection.rule: в соединении лежит строка
// правила, и без таблицы она читается как невнятный индекс.
func (t *LxdRemoteTransport) Rules() ([]RemoteRule, error) {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return nil, err
	}
	defer cancel()
	list, err := client.GetRules(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, fmt.Errorf("lxd remote GetRules: %w", err)
	}
	out := make([]RemoteRule, 0, len(list.GetRules()))
	for _, r := range list.GetRules() {
		out = append(out, RemoteRule{
			Type:    r.GetType(),
			Payload: r.GetPayload(),
			Action:  r.GetAction(),
		})
	}
	return out, nil
}

// Outbounds возвращает теги outbound'ов машины — для резолва цепочек. Хопы
// цепочек (`chain-hop`, SPEC 165 ядра) не узлы и в список не входят.
func (t *LxdRemoteTransport) Outbounds() ([]string, error) {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return nil, err
	}
	defer cancel()
	list, err := client.GetOutbounds(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, fmt.Errorf("lxd remote GetOutbounds: %w", err)
	}
	out := make([]string, 0, len(list.GetOutbounds()))
	for _, o := range list.GetOutbounds() {
		if o.GetType() == configtypes.ChainHopOutboundType {
			continue
		}
		out = append(out, o.GetTag())
	}
	return out, nil
}

// Состояния WG/AWG-endpoint'а из GroupItem.endpointState (SPEC 097/106 ядра).
const (
	EndpointStateNeverBuilt = "never_built"
	EndpointStateBuilding   = "building"
	EndpointStateUp         = "up"
	EndpointStateAsleep     = "asleep"
	EndpointStateTornDown   = "torn_down"
	EndpointStateDown       = "down"
	EndpointStateDisabled   = "disabled"
)

// EndpointStatus — состояние WG/AWG-узла в работающем ядре.
type EndpointStatus struct {
	State string
	// IdleSince — сколько прошло с последнего dial через узел.
	IdleSince time.Duration
	// Peers — пиры устройства; только у EndpointStatus (GetWireGuardStatus),
	// список EndpointStatuses их не несёт.
	Peers []EndpointPeer
}

// EndpointPeer — состояние одного пира WG/AWG. Вывода «подключён» ядро не
// делает: порог считает UI по возрасту хендшейка и росту rx.
type EndpointPeer struct {
	PublicKey string
	// Endpoint — последний известный ip:port; остаётся после ухода пира.
	Endpoint string
	// LastHandshake — нулевое время, если хендшейка не было.
	LastHandshake time.Time
	// RxBytes/TxBytes обнуляются при пересборке устройства.
	RxBytes, TxBytes int64
}

// ErrEndpointToggleUnsupported — ядро старше 1.14.2-lx.4, SetEndpointEnabled
// в нём не реализован.
var ErrEndpointToggleUnsupported = errors.New("core does not support WireGuard on/off — update the core")

// EndpointSource — транспорт, отдающий состояния WG/AWG-узлов и выключатель
// (gRPC: локальный демон или удалённая машина; у Clash API этого нет).
type EndpointSource interface {
	// EndpointStatuses — состояния всех WG/AWG-узлов по тегу. Узлы других
	// типов и ядро без endpointState в карту не попадают.
	EndpointStatuses() (map[string]EndpointStatus, error)
	// EndpointStatus — состояние и пиры одного узла; ok=false — тега нет или
	// это не WG/AWG.
	EndpointStatus(tag string) (EndpointStatus, bool, error)
	// SetEndpointEnabled возвращает состояние узла после вызова.
	SetEndpointEnabled(tag string, enabled bool) (string, error)
}

// EndpointStatusesRPC читает состояния из одного GetOutbounds.
func EndpointStatusesRPC(ctx context.Context, client daemonpb.StartedServiceClient) (map[string]EndpointStatus, error) {
	list, err := client.GetOutbounds(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, fmt.Errorf("GetOutbounds: %w", err)
	}
	out := make(map[string]EndpointStatus)
	for _, o := range list.GetOutbounds() {
		if o.GetEndpointState() == "" {
			continue
		}
		out[o.GetTag()] = EndpointStatus{
			State:     o.GetEndpointState(),
			IdleSince: time.Duration(o.GetIdleSinceSeconds()) * time.Second,
		}
	}
	return out, nil
}

// EndpointStatusRPC — состояние и пиры одного WG/AWG-узла (GetWireGuardStatus,
// SPEC 114 ядра). ok=false — тега нет или это не WG/AWG. Ядро без этого RPC
// (≤ 1.14.2-lx.12-rc.1) — состояние из GetOutbounds, без пиров.
func EndpointStatusRPC(ctx context.Context, client daemonpb.StartedServiceClient, tag string) (EndpointStatus, bool, error) {
	resp, err := client.GetWireGuardStatus(ctx, &daemonpb.WireGuardStatusRequest{Tag: tag})
	if err != nil {
		if st, ok := status.FromError(err); ok {
			switch st.Code() {
			case codes.Unimplemented:
				states, err := EndpointStatusesRPC(ctx, client)
				if err != nil {
					return EndpointStatus{}, false, err
				}
				s, ok := states[tag]
				return s, ok, nil
			case codes.NotFound, codes.InvalidArgument:
				return EndpointStatus{}, false, nil
			}
			return EndpointStatus{}, false, errors.New(st.Message())
		}
		return EndpointStatus{}, false, err
	}
	out := EndpointStatus{
		State:     resp.GetEndpointState(),
		IdleSince: time.Duration(resp.GetIdleSinceSeconds()) * time.Second,
	}
	for _, p := range resp.GetPeers() {
		peer := EndpointPeer{
			PublicKey: p.GetPublicKey(),
			Endpoint:  p.GetEndpoint(),
			RxBytes:   p.GetRxBytes(),
			TxBytes:   p.GetTxBytes(),
		}
		if hs := p.GetLastHandshakeUnix(); hs > 0 {
			peer.LastHandshake = time.Unix(hs, 0)
		}
		out.Peers = append(out.Peers, peer)
	}
	return out, true, nil
}

// SetEndpointEnabledRPC включает/выключает WG/AWG-узел и возвращает его
// состояние после вызова. Ошибка ядра (NotFound, FailedPrecondition,
// Unavailable) отдаётся своим текстом: это диагноз, показываемый человеку.
func SetEndpointEnabledRPC(ctx context.Context, client daemonpb.StartedServiceClient, tag string, enabled bool) (string, error) {
	resp, err := client.SetEndpointEnabled(ctx, &daemonpb.SetEndpointEnabledRequest{Tag: tag, Enabled: enabled})
	if err != nil {
		if st, ok := status.FromError(err); ok {
			if st.Code() == codes.Unimplemented {
				return "", ErrEndpointToggleUnsupported
			}
			return "", errors.New(st.Message())
		}
		return "", err
	}
	return resp.GetState(), nil
}

// URLViaOutboundResult — ответ GET через узел (вкладка Diagnostics окна узла).
// Не-2xx — результат, а не сбой; Error — запрос не дошёл.
type URLViaOutboundResult struct {
	Status      int
	Body        []byte
	Truncated   bool
	ContentType string
	RemoteAddr  string
	Elapsed     time.Duration
	Error       string
	// Headers — заголовки итогового ответа (ядро с SPEC 058 §2.4; у старого
	// ядра пусто). HeadersTruncated — общий бюджет заголовков исчерпан.
	Headers          []HTTPHeader
	HeadersTruncated bool
	// Redirects — цепочка редиректов, приведшая к итоговому ответу, по порядку.
	Redirects []URLRedirect
}

// HTTPHeader — одна пара заголовка ответа в порядке сервера.
type HTTPHeader struct {
	Name  string
	Value string
}

// URLRedirect — один хоп редиректа: запрошенный адрес, его статус и Location.
type URLRedirect struct {
	Link       string
	Status     int
	Location   string
	RemoteAddr string
	Headers    []HTTPHeader
}

func headerPairs(in []*daemonpb.HttpHeaderPair) []HTTPHeader {
	if len(in) == 0 {
		return nil
	}
	out := make([]HTTPHeader, 0, len(in))
	for _, h := range in {
		out = append(out, HTTPHeader{Name: h.GetKey(), Value: h.GetValue()})
	}
	return out
}

// URLViaOutboundSource — транспорт, умеющий сделать GET через узел работающего
// ядра (gRPC GetURLViaOutbound: локальный демон или удалённая машина; у Clash
// API этого нет).
type URLViaOutboundSource interface {
	GetURLViaOutbound(tag, url string, headers []HTTPHeader) (URLViaOutboundResult, error)
}

// URLViaOutboundTimeout и URLViaOutboundMaxBytes — бюджет запроса и потолок
// тела, как у LxBox.
const (
	URLViaOutboundTimeout  = 10 * time.Second
	URLViaOutboundMaxBytes = 64 << 10
)

// ErrURLViaOutboundUnsupported — ядро не знает GetURLViaOutbound.
var ErrURLViaOutboundUnsupported = errors.New("core does not support requests through a node — update the core")

// GetURLViaOutboundRPC — GET через узел tag. Активный selector не меняется.
// headers — заголовки запроса (Origin и т. п.); nil — без них.
func GetURLViaOutboundRPC(ctx context.Context, client daemonpb.StartedServiceClient, tag, url string, headers []HTTPHeader) (URLViaOutboundResult, error) {
	resp, err := client.GetURLViaOutbound(ctx, &daemonpb.GetURLViaOutboundRequest{
		OutboundTag: tag,
		Link:        url,
		Timeout:     uint32(URLViaOutboundTimeout / time.Millisecond),
		MaxBytes:    URLViaOutboundMaxBytes,
		Headers:     requestHeaderPairs(headers),
	})
	if err != nil {
		if st, ok := status.FromError(err); ok {
			if st.Code() == codes.Unimplemented {
				return URLViaOutboundResult{}, ErrURLViaOutboundUnsupported
			}
			return URLViaOutboundResult{}, errors.New(st.Message())
		}
		return URLViaOutboundResult{}, err
	}
	redirects := make([]URLRedirect, 0, len(resp.GetRedirects()))
	for _, r := range resp.GetRedirects() {
		redirects = append(redirects, URLRedirect{
			Link:       r.GetLink(),
			Status:     int(r.GetHttpStatus()),
			Location:   r.GetLocation(),
			RemoteAddr: r.GetRemoteAddr(),
			Headers:    headerPairs(r.GetResponseHeaders()),
		})
	}
	return URLViaOutboundResult{
		Status:           int(resp.GetHttpStatus()),
		Body:             resp.GetBody(),
		Truncated:        resp.GetTruncated(),
		ContentType:      resp.GetContentType(),
		RemoteAddr:       resp.GetRemoteAddr(),
		Elapsed:          time.Duration(resp.GetElapsedMs()) * time.Millisecond,
		Error:            resp.GetError(),
		Headers:          headerPairs(resp.GetResponseHeaders()),
		HeadersTruncated: resp.GetHeadersTruncated(),
		Redirects:        redirects,
	}, nil
}

// GetURLViaOutbound — GET через узел УДАЛЁННОГО ядра.
func (t *LxdRemoteTransport) GetURLViaOutbound(tag, url string, headers []HTTPHeader) (URLViaOutboundResult, error) {
	client, _, cancel, err := t.rpc()
	if err != nil {
		return URLViaOutboundResult{}, err
	}
	cancel()
	ctx, longCancel := context.WithTimeout(context.Background(), URLViaOutboundTimeout+5*time.Second)
	defer longCancel()
	return GetURLViaOutboundRPC(ctx, client, tag, url, headers)
}

// requestHeaderPairs — заголовки запроса в форме ядра.
func requestHeaderPairs(headers []HTTPHeader) []*daemonpb.HttpHeaderPair {
	if len(headers) == 0 {
		return nil
	}
	out := make([]*daemonpb.HttpHeaderPair, 0, len(headers))
	for _, h := range headers {
		out = append(out, &daemonpb.HttpHeaderPair{Key: h.Name, Value: h.Value})
	}
	return out
}

// EndpointStatuses — состояния WG/AWG-узлов УДАЛЁННОГО ядра.
func (t *LxdRemoteTransport) EndpointStatuses() (map[string]EndpointStatus, error) {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return nil, err
	}
	defer cancel()
	return EndpointStatusesRPC(ctx, client)
}

// EndpointStatus — состояние и пиры WG/AWG-узла УДАЛЁННОГО ядра.
func (t *LxdRemoteTransport) EndpointStatus(tag string) (EndpointStatus, bool, error) {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return EndpointStatus{}, false, err
	}
	defer cancel()
	return EndpointStatusRPC(ctx, client, tag)
}

// SetEndpointEnabled — выключатель WG/AWG-узла на УДАЛЁННОМ ядре. Бюджет как
// у URL-теста: включение будит устройство (хендшейк).
func (t *LxdRemoteTransport) SetEndpointEnabled(tag string, enabled bool) (string, error) {
	client, ctx, cancel, err := t.rpcForURLTest()
	if err != nil {
		return "", err
	}
	defer cancel()
	return SetEndpointEnabledRPC(ctx, client, tag, enabled)
}

// StartedAt — момент запуска ядра машины (точка отсчёта uptime).
func (t *LxdRemoteTransport) StartedAt() (time.Time, error) {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return time.Time{}, err
	}
	defer cancel()
	resp, err := client.GetStartedAt(ctx, &emptypb.Empty{})
	if err != nil {
		return time.Time{}, fmt.Errorf("lxd remote GetStartedAt: %w", err)
	}
	ms := resp.GetStartedAt()
	if ms <= 0 {
		return time.Time{}, nil
	}
	return time.UnixMilli(ms), nil
}

// RemoteStatus — сводка ядра машины для шапки профайлера.
type RemoteStatus struct {
	Memory         uint64
	Goroutines     int32
	ConnectionsIn  int32
	ConnectionsOut int32
	Uplink         int64
	Downlink       int64
	UplinkTotal    int64
	DownlinkTotal  int64
}

// SubscribeStatus открывает стрим сводки ядра машины.
func (t *LxdRemoteTransport) SubscribeStatus(onStatus func(RemoteStatus)) (cancel func(), err error) {
	conn, err := t.streamConn()
	if err != nil {
		return nil, err
	}

	ctx, cancelCtx := context.WithCancel(context.Background())
	runResilientStream(ctx, "status", func() error {
		stream, serr := daemonpb.NewStartedServiceClient(conn).SubscribeStatus(ctx,
			// Наносекунды, как и у прочих Subscribe*.
			&daemonpb.SubscribeStatusRequest{Interval: int64(time.Second)})
		if serr != nil {
			return serr
		}
		for {
			st, recvErr := stream.Recv()
			if recvErr != nil {
				return recvErr
			}
			onStatus(RemoteStatus{
				Memory:         st.GetMemory(),
				Goroutines:     st.GetGoroutines(),
				ConnectionsIn:  st.GetConnectionsIn(),
				ConnectionsOut: st.GetConnectionsOut(),
				Uplink:         st.GetUplink(),
				Downlink:       st.GetDownlink(),
				UplinkTotal:    st.GetUplinkTotal(),
				DownlinkTotal:  st.GetDownlinkTotal(),
			})
		}
	}, nil)
	return cancelCtx, nil
}

// ClientsInfo — справочник устройств локальной сети машины, из кэша.
//
// Никогда не ходит по сети синхронно: зовётся из UI-потока на каждой
// перерисовке таблицы, и HTTP к роутеру там подвесил бы окно на время
// запроса. Просроченный кэш обновляется в фоне, а вызывающему сразу отдаётся
// то, что есть, — устаревшее имя устройства безобиднее замершего интерфейса.
//
// Второе значение — ok=false, пока справочник ни разу не получен: пустая карта
// тогда означает «ещё не знаем», а не «устройств нет».
func (t *LxdRemoteTransport) ClientsInfo() (map[string]lxdclient.ClientInfo, bool) {
	t.clientsMu.Lock()
	cur, at, busy := t.clientsMap, t.clientsAt, t.clientsBusy
	fresh := time.Since(at) < clientsInfoTTL
	if !fresh && !busy {
		// Флаг занятости не даёт запустить второе обновление, пока идёт
		// первое: таблица перерисовывается раз в секунду, и без него на
		// просроченном кэше стартовал бы запрос на каждый тик.
		t.clientsBusy = true
		go t.refreshClientsInfo()
	}
	t.clientsMu.Unlock()
	return cur, cur != nil
}

// refreshClientsInfo обновляет кэш справочника. Работает в своей горутине.
func (t *LxdRemoteTransport) refreshClientsInfo() {
	m, err := t.client.ClientsInfo()
	t.clientsMu.Lock()
	defer t.clientsMu.Unlock()
	t.clientsBusy = false
	t.clientsErr = err
	if err != nil {
		// Прошлую карту при ошибке НЕ выбрасываем: связь могла моргнуть, а
		// имена устройств от этого не перестали быть верными. Метку времени
		// тоже не двигаем — иначе следующая попытка отложилась бы на минуту.
		return
	}
	// Пустой ответ — это ответ: справочник может не знать ни одного устройства
	// (вне Linux молчат все провайдеры, кроме меток). Оставить nil значило бы
	// «ещё не получали», и кэш перезапрашивался бы вечно.
	if m == nil {
		m = map[string]lxdclient.ClientInfo{}
	}
	t.clientsMap = m
	t.clientsAt = time.Now()
}

// ClientsInfoError — последняя ошибка обновления справочника (nil, если всё
// хорошо). Демон старых версий эндпоинта не знает, и это не повод шуметь.
func (t *LxdRemoteTransport) ClientsInfoError() error {
	t.clientsMu.Lock()
	defer t.clientsMu.Unlock()
	return t.clientsErr
}

// SetClientLabel задаёт собственное имя устройства и сбрасывает кэш, чтобы
// имя появилось в таблице сразу, а не через минуту.
func (t *LxdRemoteTransport) SetClientLabel(key, name string) error {
	if err := t.client.SetClientLabel(key, name); err != nil {
		return err
	}
	t.invalidateClientsInfo()
	return nil
}

// DeleteClientLabel снимает собственное имя устройства.
func (t *LxdRemoteTransport) DeleteClientLabel(key string) error {
	if err := t.client.DeleteClientLabel(key); err != nil {
		return err
	}
	t.invalidateClientsInfo()
	return nil
}

func (t *LxdRemoteTransport) invalidateClientsInfo() {
	t.clientsMu.Lock()
	t.clientsAt = time.Time{}
	t.clientsMu.Unlock()
}

// HostInfo — снимок машины: CPU, память, термодатчики, диски, дескрипторы
// (GET /admin/host, SPEC 068 форка).
//
// Без кэша, в отличие от справочника устройств: там данные меняются в
// масштабе часов, а здесь смысл ровно в свежести. Темп задаёт вызывающий —
// проценты демон считает как дельту между ДВУМЯ соседними запросами, и
// частота опроса прямо определяет окно усреднения.
//
// Звать из горутины: это поход к роутеру.
func (t *LxdRemoteTransport) HostInfo() (lxdclient.HostInfo, error) {
	return t.client.Host()
}

// HostInterfaces — интерфейсы машины со счётчиками и скоростями
// (GET /admin/host/interfaces).
//
// Скорости появятся со второго вызова по той же причине, что и проценты CPU.
func (t *LxdRemoteTransport) HostInterfaces() (lxdclient.HostInterfaces, error) {
	return t.client.HostInterfaces()
}

// HostInterfacesWithin — тот же список, но со своим сроком ожидания вместо
// общего REST-дедлайна клиента.
//
// Для справочных потребителей (пикер интерфейсов в конфигураторе): там ответ
// нужен, только пока пользователь готов его ждать, а неотвечающая машина
// иначе держит очередь запроса десятки секунд (SPEC 113-E M6).
func (t *LxdRemoteTransport) HostInterfacesWithin(timeout time.Duration) (lxdclient.HostInterfaces, error) {
	return t.client.HostInterfacesWithin(timeout)
}

// CloseConnection обрывает одно соединение машины по его UUID.
func (t *LxdRemoteTransport) CloseConnection(id string) error {
	client, ctx, cancel, err := t.rpc()
	if err != nil {
		return err
	}
	defer cancel()
	if _, err := client.CloseConnection(ctx, &daemonpb.CloseConnectionRequest{Id: id}); err != nil {
		return fmt.Errorf("lxd remote CloseConnection: %w", err)
	}
	return nil
}
