// File body_params.go — параметры запроса в теле: команда, у которой нет своего
// тела, берёт параметры и из адреса, и из JSON-тела, как в L×Box.
package debugapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// takesBodyParams — параметры команды принимаются и в теле. Команда со своим
// телом разбирает его сама и лишних полей не берёт; GET тела не имеет.
func takesBodyParams(method string, doc endpointDoc) bool {
	return method != http.MethodGet && doc.Body == nil && len(doc.Query) > 0
}

// withBodyParams — обработчик строки e, который видит параметры из тела так,
// будто они пришли в адресе. Имена параметров — из справки команды.
func withBodyParams(e apiEndpoint) http.HandlerFunc {
	doc := docOf(e)
	if !takesBodyParams(e.Method, doc) {
		return e.handler
	}
	names := make([]string, 0, len(doc.Query))
	for _, p := range doc.Query {
		names = append(names, p.Name)
	}
	return func(w http.ResponseWriter, r *http.Request) {
		merged, err := mergeBodyParams(r, names)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		e.handler(w, merged)
	}
}

// mergeBodyParams — копия запроса с параметрами тела в адресе; значение, которое
// уже есть в адресе, важнее. Сам r не меняется: его адрес идёт в журнал, а тело
// запроса туда не пишется.
func mergeBodyParams(r *http.Request, names []string) (*http.Request, error) {
	if r.Body == nil {
		return r, nil
	}
	raw, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("invalid body: %w", err)
	}
	merged, address := *r, *r.URL
	merged.URL, merged.Body, merged.ContentLength = &address, http.NoBody, 0
	if strings.TrimSpace(string(raw)) == "" {
		return &merged, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, errors.New("invalid body: it must be a JSON object with the parameters of the command")
	}
	q := address.Query()
	for name, value := range fields {
		if !contains(names, name) {
			if len(names) == 0 {
				return nil, fmt.Errorf("unknown field %q: this command takes no parameters", name)
			}
			return nil, fmt.Errorf("unknown field %q: this command takes %s", name, strings.Join(names, ", "))
		}
		text, err := paramText(value)
		if err != nil {
			return nil, fmt.Errorf("%q %w", name, err)
		}
		if !q.Has(name) {
			q.Set(name, text)
		}
	}
	address.RawQuery = q.Encode()
	return &merged, nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// paramText — значение поля в том виде, в каком оно стояло бы в адресе.
func paramText(value json.RawMessage) (string, error) {
	switch value[0] {
	case '"':
		var s string
		err := json.Unmarshal(value, &s)
		return s, err
	case '{', '[', 'n':
		return "", errors.New("must be a string, a number or true/false")
	}
	return string(value), nil
}

// boolParam — параметр «да/нет»; нет его или он пуст — нет.
func boolParam(r *http.Request, name string) (bool, error) {
	switch v := r.URL.Query().Get(name); v {
	case "1", "true":
		return true, nil
	case "", "0", "false":
		return false, nil
	default:
		return false, fmt.Errorf("%q must be 1 or 0, true or false, got %q", name, v)
	}
}
