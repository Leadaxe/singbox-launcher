package state

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Единственный вход записи файла состояния.
//
// Каждая запись `state.json` (этого компьютера, машины, именованного снимка)
// идёт под блокировкой пути: Update и UpdateOrCreate держат её на весь цикл
// «прочитать → изменить → записать», Save и WriteFile — на саму запись.
//
// Порядок захвата. Блокировка файла — последняя в цепочке: под ней разрешено
// брать только блокировку настроек (locale). Функция-мутатор не ходит в сеть,
// не ждёт человека и не зовёт Load, Save, Update того же файла, сборку
// config.json и методы движка. Снаружи: пропуск на сборку (rebuildGate) →
// очередь загрузок подписок (subscriptionFetchMu) → файл; под CmdMutex
// состояние не пишется.

var (
	fileLocksMu sync.Mutex
	fileLocks   = map[string]*sync.Mutex{}
)

// lockFile берёт блокировку пути и возвращает её снятие.
func lockFile(path string) (unlock func()) {
	key := filepath.Clean(path)
	fileLocksMu.Lock()
	mu, ok := fileLocks[key]
	if !ok {
		mu = &sync.Mutex{}
		fileLocks[key] = mu
	}
	fileLocksMu.Unlock()
	mu.Lock()
	return mu.Unlock
}

// ErrUnchanged — ответ мутатора «править нечего»: файл не перезаписывается,
// Update возвращает nil.
var ErrUnchanged = errors.New("state: nothing to change")

// Update читает файл состояния, даёт mutate его изменить и записывает — всё
// под блокировкой пути. Файла нет — ErrNotFound. Ошибка mutate отменяет
// запись и возвращается как есть. Что нельзя звать из mutate — в начале файла.
func Update(path string, mutate func(*State) error) error {
	return update(path, false, mutate)
}

// UpdateOrCreate — Update, который при отсутствии файла начинает с New.
func UpdateOrCreate(path string, mutate func(*State) error) error {
	return update(path, true, mutate)
}

func update(path string, create bool, mutate func(*State) error) error {
	defer lockFile(path)()
	s, _, err := load(path, true)
	if create && errors.Is(err, ErrNotFound) {
		s, err = New(), nil
	}
	if err != nil {
		return fmt.Errorf("load state: %w", err)
	}
	if err := mutate(s); err != nil {
		if errors.Is(err, ErrUnchanged) {
			return nil
		}
		return err
	}
	if err := s.save(path); err != nil {
		return fmt.Errorf("save state: %w", err)
	}
	return nil
}

// RemoveFile удаляет файл состояния под блокировкой его пути.
func RemoveFile(path string) error {
	defer lockFile(path)()
	return os.Remove(path)
}

// WriteFile записывает готовые байты файла состояния: копия снимка обязана
// остаться той же до байта, поэтому через разбор она не идёт.
func WriteFile(path string, data []byte) error {
	defer lockFile(path)()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("state: mkdir %s: %w", filepath.Dir(path), err)
	}
	return writeAtomic(path, data)
}
