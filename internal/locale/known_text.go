package locale

import "regexp"

var keyVerb = regexp.MustCompile("%[dqs]")

// KnownText — готовая английская строка text, составленная по одному из ключей keys,
// на языке окна: для причин, которые хранятся или едут уже текстом. deeper (может
// быть nil) переводит то, что стояло на месте %s. false — ключ не узнан.
func KnownText(text string, keys []string, deeper func(string) string) (string, bool) {
	for _, key := range keys {
		pattern := "(?s)^" + keyVerb.ReplaceAllStringFunc(regexp.QuoteMeta(key), func(verb string) string {
			if verb == "%d" {
				return "([0-9]+)"
			}
			return "(.+)"
		}) + "$"
		found := regexp.MustCompile(pattern).FindStringSubmatch(text)
		if found == nil {
			continue
		}
		verbs := keyVerb.FindAllString(key, -1)
		out := ""
		for i, part := range keyVerb.Split(T(key), -1) {
			if i > 0 && i < len(found) {
				value := found[i]
				if deeper != nil && verbs[i-1] == "%s" {
					value = deeper(value)
				}
				out += value
			}
			out += part
		}
		return out, true
	}
	return text, false
}
