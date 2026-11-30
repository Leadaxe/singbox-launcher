package certpin

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestDiagnoseChainClasses — класс по тексту ядра и уточнение unknown
// authority по цепочке (SPEC 196 §1): сервер без промежуточного →
// incomplete chain с издателем, докачанным по AIA и проверенным; полная
// цепочка, которой доверяет этот компьютер → missing root с корнем;
// самоподписанный лист; подложный издатель по AIA не принимается.
func TestDiagnoseChainClasses(t *testing.T) {
	if got := ClassifyText(`send Fortinet authentication request: Get "https://h:1": tls: failed to verify certificate: x509: certificate signed by unknown authority`); got != ClassUnknownAuthority {
		t.Fatalf("ClassifyText unknown authority = %v", got)
	}
	if got := ClassifyText("TLS peer certificate does not match any configured fingerprint"); got != ClassPinMismatch {
		t.Fatalf("ClassifyText pin = %v", got)
	}
	if got := ClassifyText("dial tcp: i/o timeout"); got != ClassNone {
		t.Fatalf("ClassifyText timeout = %v", got)
	}

	now := time.Now()
	mk := func(cn string, ca bool, parent *x509.Certificate, parentKey *ecdsa.PrivateKey, aia string) (*x509.Certificate, *ecdsa.PrivateKey) {
		key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		tpl := &x509.Certificate{
			SerialNumber: big.NewInt(now.UnixNano()), Subject: pkix.Name{CommonName: cn},
			NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour),
			IsCA: ca, BasicConstraintsValid: true,
			KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
			ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		}
		if aia != "" {
			tpl.IssuingCertificateURL = []string{aia}
		}
		if parent == nil {
			parent, parentKey = tpl, key
		}
		der, err := x509.CreateCertificate(rand.Reader, tpl, parent, &key.PublicKey, parentKey)
		if err != nil {
			t.Fatal(err)
		}
		c, _ := x509.ParseCertificate(der)
		return c, key
	}
	root, rootKey := mk("Test Root", true, nil, nil, "")
	inter, interKey := mk("Test Intermediate", true, root, rootKey, "")
	fake, _ := mk("Test Intermediate", true, nil, nil, "")

	serve := inter
	aiaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(serve.Raw) }))
	defer aiaSrv.Close()
	leaf, _ := mk("vpn.example", false, inter, interKey, aiaSrv.URL+"/i.cer")

	verifyRoots = x509.NewCertPool()
	verifyRoots.AddCert(root)
	defer func() { verifyRoots = nil }()
	ctx := context.Background()

	d := Diagnose(ctx, ClassUnknownAuthority, []*x509.Certificate{leaf})
	if d.Class != ClassIncompleteChain || d.Trust == nil || !d.Trust.Equal(inter) || d.TrustURL == "" {
		t.Fatalf("incomplete chain: %+v", d)
	}
	lines := PEMLines(d.Trust)
	if lines[0] != "-----BEGIN CERTIFICATE-----" || !strings.HasPrefix(lines[len(lines)-1], "-----END") {
		t.Fatalf("PEMLines = %q…", lines[0])
	}

	d = Diagnose(ctx, ClassUnknownAuthority, []*x509.Certificate{leaf, inter})
	if d.Class != ClassMissingRoot || d.Trust == nil || !d.Trust.Equal(root) {
		t.Fatalf("missing root: %+v", d)
	}

	d = Diagnose(ctx, ClassUnknownAuthority, []*x509.Certificate{root})
	if d.Class != ClassSelfSigned {
		t.Fatalf("self-signed: %+v", d)
	}

	serve = fake
	d = Diagnose(ctx, ClassUnknownAuthority, []*x509.Certificate{leaf})
	if d.Class != ClassUnknownAuthority || d.Trust != nil || !d.IssuerMissing || d.IssuerErr == nil {
		t.Fatalf("fake issuer accepted: %+v", d)
	}
}
