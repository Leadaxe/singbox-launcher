package services

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"singbox-launcher/internal/srstag"
)

// Почему файл не годится набором правил; ещё одна причина —
// srstag.ErrNetworkPath, прочее — путь не разбирается.
var (
	ErrRuleSetFileMissing = errors.New("rule-set file not found")
	ErrRuleSetFileFormat  = errors.New("not a rule-set file (.srs or .json expected)")
)

// RuleSetRefError — ссылка на файл набора негодна; Path — что назвать человеку.
type RuleSetRefError struct {
	Path string
	Err  error
}

func (e *RuleSetRefError) Error() string { return fmt.Sprintf("%s: %s", e.Err, e.Path) }
func (e *RuleSetRefError) Unwrap() error { return e.Err }

// RuleSetRef приводит набор правила к ссылке (SPEC 187): абсолютный путь
// становится file://-ссылкой, а файл по file://-ссылке проверяется — он должен
// существовать и быть набором своего формата. URL возвращается как есть.
func RuleSetRef(line string) (string, error) {
	ref := line
	if srstag.IsAbsPath(line) {
		r, err := srstag.FileRefFromPath(line)
		if err != nil {
			return "", &RuleSetRefError{line, err}
		}
		ref = r
	}
	if !srstag.IsFileRef(ref) {
		return ref, nil
	}
	p, err := srstag.PathFromFileRef(ref)
	if err != nil {
		return "", &RuleSetRefError{line, err}
	}
	path := filepath.FromSlash(p)
	if info, statErr := os.Stat(path); statErr != nil || info.IsDir() {
		return "", &RuleSetRefError{path, ErrRuleSetFileMissing}
	}
	if err := ValidateRuleSetFile(path, srstag.FormatFromRef(ref)); err != nil {
		return "", &RuleSetRefError{path, ErrRuleSetFileFormat}
	}
	return ref, nil
}

// RuleRefsHaveFile — среди ссылок есть набор-файл: режим у такого правила
// всегда local (SPEC 187).
func RuleRefsHaveFile(refs []string) bool {
	for _, r := range refs {
		r = strings.TrimSpace(r)
		if srstag.IsFileRef(r) || srstag.IsAbsPath(r) {
			return true
		}
	}
	return false
}
