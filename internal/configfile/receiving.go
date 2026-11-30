package configfile

import (
	"fmt"
	"os"
	"path/filepath"
)

// ReceiveFolder resolves the configured inbox without creating it. A normal
// home subdirectory avoids macOS's separately protected Downloads/Desktop paths.
func ReceiveFolder(configured string) (string, error) {
	if configured != "" {
		return filepath.Abs(configured)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve incoming folder: set receive-folder explicitly: %w", err)
	}
	return filepath.Abs(filepath.Join(home, "GoSync Incoming"))
}

func ValidateReceiveMode(mode string) error {
	switch mode {
	case "automatic", "manual", "off":
		return nil
	default:
		return fmt.Errorf("receive-mode must be automatic, manual, or off")
	}
}
