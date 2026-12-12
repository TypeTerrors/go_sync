//go:build !darwin && !linux

package downloads

import "os"

const noFollow = 0
const directoryOnly = 0

func identity(os.FileInfo) (directoryID, error) { return directoryID{}, os.ErrInvalid }
func privateFile(os.FileInfo) bool              { return false }
func capacity(*os.File, int64) error            { return os.ErrInvalid }
