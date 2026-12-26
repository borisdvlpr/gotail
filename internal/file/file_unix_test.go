//go:build linux || darwin

package file

import (
	"errors"
	"os"
	"syscall"
	"testing"

	"github.com/spf13/afero"
)

// MockSymlinkFs wraps an afero.Fs so that every file behaves like a symlink:
// opening it fails with ELOOP if, and only if, O_NOFOLLOW is set.
type MockSymlinkFs struct {
	afero.Fs
}

func (m MockSymlinkFs) OpenFile(name string, flag int, perm os.FileMode) (afero.File, error) {
	if flag&syscall.O_NOFOLLOW != 0 {
		return nil, &os.PathError{Op: "open", Path: name, Err: syscall.ELOOP}
	}
	return m.Fs.OpenFile(name, flag, perm)
}

func TestOpenUserData_Symlink(t *testing.T) {
	memFs := afero.NewMemMapFs()
	path := "/mnt/sdcard/user-data"
	if err := afero.WriteFile(memFs, path, []byte("# cloud-config\n"), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	if _, err := OpenUserData(MockSymlinkFs{memFs}, path); !errors.Is(err, syscall.ELOOP) {
		t.Errorf("OpenUserData() returned %v, expected %v", err, syscall.ELOOP)
	}
}
