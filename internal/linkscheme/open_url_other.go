//go:build !darwin

package linkscheme

// HandleOpenURL — только macOS: в других системах ссылку приносит новый
// процесс (Send, Listen).
func HandleOpenURL(func(string)) {}
