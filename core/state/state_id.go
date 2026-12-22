package state

import (
	"fmt"
	"regexp"
)

// MaxStateIDLength — максимальная длина ID состояния.
const MaxStateIDLength = 50

// stateIDRegex — допустимые символы для ID состояния.
var stateIDRegex = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// ValidateStateID проверяет валидность ID состояния.
func ValidateStateID(id string) error {
	if id == "" {
		return fmt.Errorf("state ID cannot be empty")
	}
	if len(id) > MaxStateIDLength {
		return fmt.Errorf("state ID exceeds maximum length of %d characters", MaxStateIDLength)
	}
	if !stateIDRegex.MatchString(id) {
		return fmt.Errorf("state ID can only contain letters (a-z, A-Z), numbers (0-9), hyphen (-), and underscore (_)")
	}
	return nil
}
