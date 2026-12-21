//go:build !windows

package sqpack

import "os"

type mmapRegion struct {
	data []byte
}

func mapFileReadOnly(_ *os.File) *mmapRegion {
	return nil
}

func (m *mmapRegion) close() {}
