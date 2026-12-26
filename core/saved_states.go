package core

import (
	"errors"
	"fmt"
	"os"

	"singbox-launcher/core/events"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/platform"
)

// Именованные состояния этого компьютера: `bin/wizard_states/<id>.json` рядом
// с текущим `state.json`. Копируются байтами, без разбора.

// publishStateWritten извещает открытый Конфигуратор той же цели, что файл
// состояния записан мимо него.
func (ac *AppController) publishStateWritten(source string, changed []string, target, machineID string) {
	if ac == nil || ac.EventBus == nil {
		return
	}
	ac.EventBus.Publish(events.Event{
		Kind: events.StateChanged,
		Payload: events.StateChangedPayload{
			Changed: changed, Source: source, Target: target, MachineID: machineID,
		},
	})
}

// publishStateReplaced — через Debug API заменили все настройки цели.
func (ac *AppController) publishStateReplaced(target, machineID string) {
	if ac.EventBus == nil {
		return
	}
	ac.EventBus.Publish(events.Event{
		Kind: events.StateChanged,
		Payload: events.StateChangedPayload{
			Changed: []string{"external"}, Source: events.StateSourceDebugAPI, Target: target, MachineID: machineID, Replaced: true,
		},
	})
}

// CopyMachineProfile заменяет настройки машины dstID копией с srcID и извещает
// её открытый Конфигуратор.
func (ac *AppController) CopyMachineProfile(srcID, dstID string) error {
	if ac == nil || ac.FileService == nil {
		return errors.New("file service not initialized")
	}
	if err := services.NewRemoteRegistry(ac.FileService.Layout.Data).CopyProfileFrom(srcID, dstID); err != nil {
		return err
	}
	ac.publishStateWritten(events.StateSourceProfileCopy, []string{"external"}, constants.ConfigTargetRemote, dstID)
	return nil
}

// SetMachinePlatform меняет систему и архитектуру машины в списке машин и в её
// профиле и извещает открытый Конфигуратор: без второго сборка брала бы прежние.
func (ac *AppController) SetMachinePlatform(id, goos, goarch string) error {
	if ac == nil || ac.FileService == nil {
		return errors.New("file service not initialized")
	}
	path := platform.GetWizardStatePathFor(ac.FileService.Layout.Data, constants.ConfigTargetRemote, id)
	if err := state.CheckSchemaCompatible(path); err != nil && !errors.Is(err, state.ErrSchemaFileMissing) {
		return err
	}
	if err := services.NewRemoteRegistry(ac.FileService.Layout.Data).SetPlatform(id, goos, goarch); err != nil {
		return err
	}
	written := false
	err := state.Update(path, func(st *state.State) error {
		err := services.SetProfilePlatform(st, &goos, &goarch)
		written = err == nil
		return err
	})
	if errors.Is(err, state.ErrNotFound) {
		return nil // машину ещё не настраивали
	}
	if err == nil && written {
		ac.publishStateWritten(events.StateSourceAppSetting, []string{"external"}, constants.ConfigTargetRemote, id)
	}
	return err
}

// savedStatePath — файл именованного состояния. Имя берётся из списка файлов
// каталога и может не проходить ValidateStateID (файл положили руками), но
// увести за пределы каталога не должно.
func (ac *AppController) savedStatePath(id string) (string, error) {
	if ac == nil || ac.FileService == nil {
		return "", errors.New("file service not initialized")
	}
	return state.SavedPath(platform.GetWizardStatesDir(ac.FileService.Layout.Data), id)
}

// SavedStateExists — есть ли состояние с таким именем.
func (ac *AppController) SavedStateExists(id string) bool {
	path, err := ac.savedStatePath(id)
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}

// SaveCurrentStateAs копирует текущее состояние под именем id. Существующее
// состояние с этим именем заменяется.
func (ac *AppController) SaveCurrentStateAs(id string) error {
	if err := state.ValidateStateID(id); err != nil {
		return err
	}
	dst, err := ac.savedStatePath(id)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(platform.GetWizardStatePath(ac.FileService.Layout.Data))
	if err != nil {
		return fmt.Errorf("read the current state: %w", err)
	}
	if err := state.WriteFile(dst, data); err != nil {
		return err
	}
	debuglog.InfoLog("saved states: current state saved as %q", id)
	return nil
}

// SwitchToSavedState делает именованное состояние текущим: файл, отметки
// «устарело» и событие для открытого Конфигуратора. Конфиг не пересобирается.
func (ac *AppController) SwitchToSavedState(id string) error {
	src, err := ac.savedStatePath(id)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("read saved state %q: %w", id, err)
	}
	if err := ac.replaceState(data, events.StateSourceSavedState); err != nil {
		return err
	}
	debuglog.InfoLog("saved states: switched to %q", id)
	return nil
}

// replaceState заменяет текущее состояние готовыми байтами data (nil —
// состояния не было, файл убирается): отметки «устарело» и событие для
// открытого Конфигуратора. Конфиг не пересобирается.
func (ac *AppController) replaceState(data []byte, source string) error {
	path := platform.GetWizardStatePath(ac.FileService.Layout.Data)
	if data == nil {
		if err := state.RemoveFile(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	} else if err := state.WriteFile(path, data); err != nil {
		return err
	}
	if ac.StateService != nil {
		ac.StateService.MarkCacheStale()
		ac.StateService.MarkConfigStale()
	}
	ac.publishStateWritten(source, []string{"external"}, constants.ConfigTargetLocal, "")
	return nil
}
