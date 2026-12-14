package worker

import (
	"bytes"

	"github.com/sohamk4/music-server/internal/song/dto"
)

// nopCloserReaderAtSeeker adapts *bytes.Reader into dto.File by adding a no-op Close.
// bytes.Reader already provides Read, ReadAt, and Seek.
type nopCloserReaderAtSeeker struct {
	*bytes.Reader
}

// Close is a no-op; in-memory data needs no teardown.
func (n *nopCloserReaderAtSeeker) Close() error { return nil }

var _ dto.File = (*nopCloserReaderAtSeeker)(nil)

func newMemFile(b []byte) dto.File {
	return &nopCloserReaderAtSeeker{Reader: bytes.NewReader(b)}
}
