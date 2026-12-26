package services

// Скачивание файла правил по адресу из ссылки lxbox://rules/https://…
// (BACKUP.md §12, SPEC 220): только https, и на переадресациях тоже; файл не
// больше 5 МБ; ожидание не больше 30 с; отмена — через ctx.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"singbox-launcher/core/backup"
)

// RuleLinkFetchTimeout — предел ожидания файла правил.
const RuleLinkFetchTimeout = 30 * time.Second

// FetchRulesFile качает файл правил. Ошибка — *backup.RuleLinkError с
// текстом для человека.
func FetchRulesFile(ctx context.Context, url string) ([]byte, error) {
	if !strings.HasPrefix(strings.ToLower(url), "https://") {
		return nil, &backup.RuleLinkError{Text: backup.RuleLinkTextOnlyHTTPS}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, &backup.RuleLinkError{Text: backup.RuleLinkTextDownload, Arg: err.Error()}
	}
	client := &http.Client{Timeout: RuleLinkFetchTimeout}
	if CreateHTTPClientFunc != nil {
		client = CreateHTTPClientFunc(RuleLinkFetchTimeout)
	}
	client.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != "https" {
			return &backup.RuleLinkError{Text: backup.RuleLinkTextOnlyHTTPS}
		}
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		return nil
	}
	resp, err := client.Do(req)
	if err != nil {
		var le *backup.RuleLinkError
		if errors.As(err, &le) {
			return nil, le
		}
		return nil, &backup.RuleLinkError{Text: backup.RuleLinkTextDownload, Arg: err.Error()}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, &backup.RuleLinkError{Text: backup.RuleLinkTextDownload, Arg: fmt.Sprintf("HTTP %d", resp.StatusCode)}
	}
	if resp.ContentLength > backup.RulesFileMaxBytes {
		return nil, &backup.RuleLinkError{Text: backup.RuleLinkTextTooLarge}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, backup.RulesFileMaxBytes+1))
	if err != nil {
		return nil, &backup.RuleLinkError{Text: backup.RuleLinkTextDownload, Arg: err.Error()}
	}
	if len(data) > backup.RulesFileMaxBytes {
		return nil, &backup.RuleLinkError{Text: backup.RuleLinkTextTooLarge}
	}
	return data, nil
}
