//go:build darwin

package file

import (
	"context"
	"syscall"

	"github.com/spf13/afero"
)

// openFlags are added when opening user-data: O_NOFOLLOW refuses a symlink, and
// O_NONBLOCK keeps a special file, such as a serial device, from blocking the open.
const openFlags = syscall.O_NOFOLLOW | syscall.O_NONBLOCK

// DarwinSearcher implements DriveSearcher for macOS by walking /Volumes,
// where the OS automatically mounts removable media such as SD cards.
type DarwinSearcher struct{}

// NewSystemSearcher returns a SystemSearcher for macOS, wired with a
// DarwinSearcher that walks /Volumes to locate the target file.
func NewSystemSearcher(fsys afero.Fs) *SystemSearcher {
	return &SystemSearcher{
		Fsys:     fsys,
		Searcher: &DarwinSearcher{},
	}
}

// Search locates fileName by walking /Volumes, where macOS mounts removable
// drives. It returns the path of the first match, or an empty string if not
// found. No concurrency is needed as the search is a single synchronous walk.
func (ds *DarwinSearcher) Search(ctx context.Context, fsys afero.Fs, fileName string) (string, error) {
	return searchVolumes(fsys, "/Volumes", fileName)
}
