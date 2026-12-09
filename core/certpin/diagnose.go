// File diagnose.go — разбор ошибки сертификата узла (SPEC 196 §1): класс по
// тексту ошибки ядра, уточнение unknown authority по цепочке, которую сервер
// прислал рукопожатию лаунчера, и докачка издателя по AIA.
//
// Сеть — только FetchChain (сам сервер) и FetchIssuer (AIA-адрес из листа).
// Непроверенный сертификат наружу не отдаётся: Diagnosis.Trust либо
// подписал лист и ведёт к системному корню, либо взят из присланной цепочки
// и показывается пользователю перед записью.
package certpin

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Class — класс ошибки сертификата.
type Class int

const (
	// ClassNone — текст не про сертификат.
	ClassNone Class = iota
	// ClassUnknownAuthority — издатель не доверен; без цепочки точнее не
	// сказать (и итог разбора, если цепочка ничего не прояснила).
	ClassUnknownAuthority
	ClassIncompleteChain
	ClassMissingRoot
	ClassSelfSigned
	ClassPrivateCA
	ClassExpired
	ClassNameMismatch
	ClassPinMismatch
	// ClassOther — прочая ошибка проверки сертификата.
	ClassOther
)

// ClassifyText — класс по тексту ошибки ядра (crypto/x509 и
// sing-openconnect). Порядок важен: пин проверяется раньше цепочки.
func ClassifyText(msg string) Class {
	m := strings.ToLower(msg)
	switch {
	case strings.Contains(m, "does not match any configured fingerprint"):
		return ClassPinMismatch
	case strings.Contains(m, "certificate has expired or is not yet valid"):
		return ClassExpired
	case strings.Contains(m, "certificate is valid for"), strings.Contains(m, "not valid for any names"):
		return ClassNameMismatch
	case strings.Contains(m, "signed by unknown authority"):
		return ClassUnknownAuthority
	case strings.Contains(m, "failed to verify certificate"), strings.Contains(m, "x509:"):
		return ClassOther
	}
	return ClassNone
}

// Diagnosis — итог разбора по цепочке.
type Diagnosis struct {
	Class Class
	// Leaf — сертификат сервера (для пина и имён).
	Leaf *x509.Certificate
	// Trust — сертификат, которому предлагается доверять (промежуточный,
	// корень или частный CA); nil — такой кнопки нет.
	Trust *x509.Certificate
	// TrustURL — откуда докачан Trust (incomplete chain).
	TrustURL string
	// IssuerMissing — издателя листа сервер не прислал, но докачать его не
	// вышло: IssuerErr — почему (nil — в листе нет AIA-адреса).
	IssuerMissing bool
	IssuerErr     error
}

// Diagnose уточняет unknown authority по присланной цепочке (лист первым).
// Сеть — только докачка издателя по AIA. Классы, понятные по тексту,
// возвращаются как есть, с листом.
func Diagnose(ctx context.Context, textClass Class, chain []*x509.Certificate) Diagnosis {
	if len(chain) == 0 {
		return Diagnosis{Class: textClass}
	}
	leaf := chain[0]
	d := Diagnosis{Class: textClass, Leaf: leaf}
	if textClass != ClassUnknownAuthority {
		return d
	}
	if selfSigned(leaf) {
		d.Class = ClassSelfSigned
		return d
	}
	inter := x509.NewCertPool()
	var issuerSent bool
	for _, c := range chain[1:] {
		inter.AddCert(c)
		if leaf.CheckSignatureFrom(c) == nil {
			issuerSent = true
		}
	}
	if !issuerSent {
		// Издателя листа сервер не прислал: докачать по AIA, как браузер.
		// Системная проверка здесь не годится — macOS сама ходит по AIA и
		// «простила» бы неполную цепочку.
		d.IssuerMissing = true
		if len(leaf.IssuingCertificateURL) == 0 {
			return d
		}
		var lastErr error
		for _, u := range leaf.IssuingCertificateURL {
			issuer, err := FetchIssuer(ctx, u)
			if err == nil {
				err = checkIssuer(leaf, issuer, inter)
			}
			if err != nil {
				lastErr = err
				continue
			}
			d.Class = ClassIncompleteChain
			d.IssuerMissing = false
			d.Trust = issuer
			d.TrustURL = u
			return d
		}
		d.IssuerErr = lastErr
		return d
	}
	if chains, err := leaf.Verify(x509.VerifyOptions{Intermediates: inter, Roots: verifyRoots}); err == nil && len(chains) > 0 && len(chains[0]) > 0 {
		// Цепочка полная и проверяется здесь — значит, у ядра нет корня.
		d.Class = ClassMissingRoot
		d.Trust = chains[0][len(chains[0])-1]
		return d
	}
	if top := chain[len(chain)-1]; top.IsCA && selfSigned(top) {
		d.Class = ClassPrivateCA
		d.Trust = top
	}
	return d
}

// checkIssuer — докачанный issuer подписал лист и сам проверяется системным
// хранилищем (AIA идёт по голому http: без этой проверки подмена).
func checkIssuer(leaf, issuer *x509.Certificate, inter *x509.CertPool) error {
	if err := leaf.CheckSignatureFrom(issuer); err != nil {
		return fmt.Errorf("the fetched certificate did not sign the server certificate: %w", err)
	}
	// Проверяется лист с докачанным издателем в промежуточных: проверка
	// самого CA-сертификата как «листа» на macOS отвергается политикой SSL.
	pool := inter.Clone()
	pool.AddCert(issuer)
	if _, err := leaf.Verify(x509.VerifyOptions{Intermediates: pool, Roots: verifyRoots}); err != nil {
		return fmt.Errorf("the server certificate is still not trusted with it: %w", err)
	}
	return nil
}

func selfSigned(c *x509.Certificate) bool {
	return bytes.Equal(c.RawIssuer, c.RawSubject) && c.CheckSignatureFrom(c) == nil
}

// verifyRoots — корни проверки; nil — системное хранилище. Подменяется
// только тестом.
var verifyRoots *x509.CertPool

// Лимиты докачки издателя.
const (
	issuerFetchTimeout = 10 * time.Second
	issuerMaxBytes     = 64 << 10
)

// FetchIssuer качает сертификат по AIA-адресу (DER или PEM). Только http и
// https; ответ больше 64 КиБ отвергается.
func FetchIssuer(ctx context.Context, rawURL string) (*x509.Certificate, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("unsupported issuer address %q", rawURL)
	}
	ctx, cancel := context.WithTimeout(ctx, issuerFetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", u.Host, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, issuerMaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > issuerMaxBytes {
		return nil, errors.New("issuer certificate is too large")
	}
	return parseCert(data)
}

func parseCert(data []byte) (*x509.Certificate, error) {
	if c, err := x509.ParseCertificate(data); err == nil {
		return c, nil
	}
	if b, _ := pem.Decode(data); b != nil && b.Type == "CERTIFICATE" {
		return x509.ParseCertificate(b.Bytes)
	}
	// PKCS#7 (.p7c) не разбирается: Go без внешних пакетов его не читает.
	return nil, errors.New("issuer certificate is not DER or PEM")
}

// PEMLines — PEM сертификата строками, как sing-box пишет listable PEM
// (ядро склеивает элементы через "\n").
func PEMLines(c *x509.Certificate) []string {
	s := strings.TrimRight(string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.Raw})), "\n")
	return strings.Split(s, "\n")
}

// Names — имена, на которые выдан сертификат (SAN DNS, иначе CN).
func Names(c *x509.Certificate) []string {
	if c == nil {
		return nil
	}
	if len(c.DNSNames) > 0 {
		return c.DNSNames
	}
	if c.Subject.CommonName != "" {
		return []string{c.Subject.CommonName}
	}
	return nil
}
