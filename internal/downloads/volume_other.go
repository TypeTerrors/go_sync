//go:build !darwin && !linux

package downloads

import "os"

const noFollow = 0
const directoryOnly = 0

func identityOfEntry(os.FileInfo) (diskID, error) { return diskID{}, os.ErrInvalid }
func identity(os.FileInfo) (diskID, error)        { return diskID{}, os.ErrInvalid }
func privateFile(os.FileInfo) bool                { return false }
func capacity(*os.File, int64) error              { return os.ErrInvalid }

func changed(os.FileInfo) int64 { return 0 }
