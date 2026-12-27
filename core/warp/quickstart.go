package warp

// quickstart.go — WARP одной кнопкой (SPEC 191): регистрация WireGuard и MASQUE,
// затем до 15 кандидатов на транспорт; кандидаты одного транспорта
// проверяются строго по очереди (у всех один ключ аккаунта, сервер держит одну
// сессию на ключ — одновременные пробы выбивают друг друга), два транспорта —
// параллельно. От транспорта остаётся первый ответивший кандидат.
//
// Пакет не знает, как проверять узел: проверку даёт вызывающий (Deps.Probe) —
// лаунчер запускает для неё временное ядро без TUN.

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"net"
	"strconv"
	"sync"
	"time"
)

// CandidatesPerTransport — кандидатов на транспорт за одно нажатие.
const CandidatesPerTransport = 15

// Transport — транспорт WARP-узла быстрого старта.
type Transport string

const (
	TransportAWG    Transport = "AWG"
	TransportMasque Transport = "MASQUE"
)

// Candidate — один кандидат: готовая ссылка узла и то, чем он отличается.
type Candidate struct {
	Index  int    // с единицы
	URI    string // wireguard:// или masque://
	Addr   string // host:port
	Domain string // домен маскировки AWG или SNI MASQUE
}

// awgQuickParams — общее для всех AWG-кандидатов: QUIC, Chrome, Jc/Jmin/Jmax
// 4/40/70; s1–s4 = 0 и h1–h4 = 1..4 (WARP — плейн-WG сервер).
func awgQuickParams(domain string) QuicParams {
	return QuicParams{JC: 4, JMin: 40, JMax: 70, H1: 1, H2: 2, H3: 3, H4: 4, IP: "quic", SNI: domain, IB: "chrome"}
}

// AWGCandidates — AWG-кандидаты (CandidatesPerTransport) на одной регистрации: первый — умолчания,
// остальные — случайные адрес, порт и домен из пула без повторов.
func AWGCandidates(acc *Account, rng *rand.Rand) ([]Candidate, error) {
	if acc == nil {
		return nil, fmt.Errorf("warp: no WireGuard account")
	}
	seen := map[string]bool{}
	var out []Candidate
	add := func(endpoint, domain string) error {
		key := endpoint + "|" + domain
		if seen[key] {
			return nil
		}
		seen[key] = true
		c := *acc
		c.Endpoint = endpoint
		c.AWG = buildAWGFields(awgQuickParams(domain))
		c.KeepAlive = 25
		uri, err := c.ToWireguardURI()
		if err != nil {
			return err
		}
		out = append(out, Candidate{Index: len(out) + 1, URI: uri, Addr: endpoint, Domain: domain})
		return nil
	}
	if err := add(quickStart.WireGuard.Endpoint, quickStart.WireGuard.Domain); err != nil {
		return nil, err
	}
	for tries := 0; len(out) < CandidatesPerTransport && tries < 500; tries++ {
		if err := add(RandomEndpoint(rng), RandomSNI(rng)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// MasqueCandidates — MASQUE-кандидаты (транспорт Auto: h3 → h2): сперва имена
// quickMasqueSNI на рекомендованном адресе, дальше случайные адреса, а имена
// вперемешку и без повторов, пока не кончатся.
func MasqueCandidates(acc *MasqueAccount, rng *rand.Rand) ([]Candidate, error) {
	if acc == nil {
		return nil, fmt.Errorf("warp: no MASQUE account")
	}
	seen := map[string]bool{}
	var out []Candidate
	add := func(host string, port int, sni string) error {
		addr := net.JoinHostPort(host, strconv.Itoa(port))
		key := addr + "|" + sni
		if seen[key] {
			return nil
		}
		seen[key] = true
		c := *acc
		c.Server, c.Port = host, port
		c.ApplyNodeOptions("auto", sni)
		uri, err := c.ToMasqueURI()
		if err != nil {
			return err
		}
		out = append(out, Candidate{Index: len(out) + 1, URI: uri, Addr: addr, Domain: sni})
		return nil
	}
	qs := quickStart.Masque
	first, rest := quickMasqueSNI()
	for _, name := range first {
		if err := add(qs.Host, qs.Port, name); err != nil {
			return nil, err
		}
	}
	pick := func(n int) int {
		if rng != nil {
			return rng.Intn(n)
		}
		return rand.Intn(n)
	}
	shuffle := rand.Shuffle
	if rng != nil {
		shuffle = rng.Shuffle
	}
	var left []string
	for tries := 0; len(out) < CandidatesPerTransport && tries < 500; tries++ {
		var host string
		if len(masqueH2Prefixes) == 0 || (len(masqueH3Hosts) > 0 && pick(2) == 0) {
			host = masqueH3Hosts[pick(len(masqueH3Hosts))]
		} else {
			// h2-блок без .1 (адреса .1 — только h3).
			host = masqueH2Prefixes[pick(len(masqueH2Prefixes))] + strconv.Itoa(2+pick(253))
		}
		port := masquePorts[pick(len(masquePorts))]
		if len(left) == 0 {
			left = append(left, rest...)
			shuffle(len(left), func(i, j int) { left[i], left[j] = left[j], left[i] })
		}
		if err := add(host, port, left[0]); err != nil {
			return nil, err
		}
		left = left[1:]
	}
	return out, nil
}

// ProbeResult — результат проверки одного кандидата.
type ProbeResult struct {
	Candidate Candidate
	Delay     time.Duration
	Err       error
}

// notStarted — проба не дошла до сервера: пробное ядро не запустилось или вышло само.
type notStarted struct{ err error }

func (e notStarted) Error() string { return e.err.Error() }
func (e notStarted) Unwrap() error { return e.err }

// NotStarted помечает ошибку пробы: дело в ядре, а не в сервере и не в сети.
func NotStarted(err error) error { return notStarted{err: err} }

// ProbesNotStarted — причина ядра, если до сервера не дошла ни одна проба; nil —
// хоть одна дошла либо проб не было.
func ProbesNotStarted(tested []ProbeResult) error {
	var first error
	for _, r := range tested {
		var e notStarted
		if !errors.As(r.Err, &e) {
			return nil
		}
		if first == nil {
			first = r.Err
		}
	}
	return first
}

// FindWorking проверяет кандидатов по очереди и останавливается на первом
// ответившем. onResult — после каждого кандидата (лог и прогресс).
func FindWorking(ctx context.Context, cands []Candidate, probe func(ctx context.Context, uri string) (time.Duration, error), onResult func(ProbeResult)) (*ProbeResult, []ProbeResult) {
	var all []ProbeResult
	for _, c := range cands {
		if ctx.Err() != nil {
			break
		}
		d, err := probe(ctx, c.URI)
		r := ProbeResult{Candidate: c, Delay: d, Err: err}
		all = append(all, r)
		if onResult != nil {
			onResult(r)
		}
		if err == nil {
			return &r, all
		}
	}
	return nil, all
}

// ParallelFind — поиск в двух транспортах параллельно; nil-список транспорта
// пропускается.
func ParallelFind(ctx context.Context, awg, masque []Candidate, probe func(ctx context.Context, uri string) (time.Duration, error), onResult func(Transport, ProbeResult)) (awgWin, masqueWin *ProbeResult, awgAll, masqueAll []ProbeResult) {
	var wg sync.WaitGroup
	run := func(t Transport, cands []Candidate, win **ProbeResult, all *[]ProbeResult) {
		defer wg.Done()
		*win, *all = FindWorking(ctx, cands, probe, func(r ProbeResult) {
			if onResult != nil {
				onResult(t, r)
			}
		})
	}
	if len(awg) > 0 {
		wg.Add(1)
		go run(TransportAWG, awg, &awgWin, &awgAll)
	}
	if len(masque) > 0 {
		wg.Add(1)
		go run(TransportMasque, masque, &masqueWin, &masqueAll)
	}
	wg.Wait()
	return
}

// TermsURL — условия Cloudflare WARP (строка «By using WARP…»).
const TermsURL = "https://www.cloudflare.com/application/terms/"
