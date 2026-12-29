package config

import (
	"bytes"
	"encoding/json"

	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/config/registry"
)

const certPinField = "certificate_sha256"

// HasCertPin — несёт ли тело узла отпечаток сертификата сервера.
func HasCertPin(raw []byte) bool {
	if !bytes.Contains(raw, []byte(certPinField)) {
		return false
	}
	var body struct {
		TLS map[string]json.RawMessage `json:"tls"`
	}
	return json.Unmarshal(raw, &body) == nil && len(body.TLS[certPinField]) > 0
}

// CoreChecksCertPin — проверяет ли ядро version отпечаток: `min_core` поля в
// реестре. Неизвестная версия — нет, сборка поле ей не пишет.
func CoreChecksCertPin(version string) bool {
	reg, err := registry.Get()
	if err != nil {
		return false
	}
	f, ok := reg.Field("vless", "tls."+certPinField)
	return ok && nodeflow.CoreReached(version)(f.MinCore)
}
