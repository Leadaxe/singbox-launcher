package config

import "singbox-launcher/internal/locale"

// chainReasonKeys — причины кода chain_invalid (ChainEmitRefusal,
// ChainRewriteRefusal). В параметр кода причина едет готовой английской строкой, и
// окну её приходится узнавать по ключу.
var chainReasonKeys = []string{
	"chain is empty: no positions set",
	"chain has a single position: the core needs at least two",
	"position %d is empty",
	"position %d references the chain itself",
	"position %d repeats %q",
	"rewrite: empty outbound type name",
	"rewrite: a server type is empty: use the type from sing-box, for example \"vless\"",
	"rewrite.%s must be an object with the options of this server type",
	"rewrite.%s: the name of an option is empty",
}

// LocalReason — параметры кода, где причина reason на языке окна; незнакомая
// остаётся как есть. Сами params не меняются.
func LocalReason(params map[string]string) map[string]string {
	text, ok := locale.KnownText(params["reason"], chainReasonKeys, nil)
	if !ok {
		return params
	}
	out := make(map[string]string, len(params))
	for k, v := range params {
		out[k] = v
	}
	out["reason"] = text
	return out
}
