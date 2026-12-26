//go:build linux

package file

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"

	"github.com/spf13/afero"
)

var (
	validMountPrefixes = []string{"/run/media", "/media", "/mnt"}
	pathRegexp         = regexp.MustCompile(`^/[^\x00-\x1f\x7f]*$`)
)

// openFlags are added when opening user-data: O_NOFOLLOW refuses a symlink, and
// O_NONBLOCK keeps a special file, such as a serial device, from blocking the open.
const openFlags = syscall.O_NOFOLLOW | syscall.O_NONBLOCK

// BlockDevices is the representation of the block devices on a Linux
// system as returned by the `lsblk` command, containing information about each block device.
// If the block device has children (e.g., partitions), they are also included with similar information.
type BlockDevices struct {
	Blockdevices []struct {
		Name        string   `json:"name"`
		MajMin      string   `json:"maj:min"`
		Rm          bool     `json:"rm"`
		Size        string   `json:"size"`
		Ro          bool     `json:"ro"`
		Type        string   `json:"type"`
		Mountpoints []string `json:"mountpoints"`
		Children    []struct {
			Name        string   `json:"name"`
			MajMin      string   `json:"maj:min"`
			Rm          bool     `json:"rm"`
			Size        string   `json:"size"`
			Ro          bool     `json:"ro"`
			Type        string   `json:"type"`
			Mountpoints []string `json:"mountpoints"`
		} `json:"children,omitempty"`
	} `json:"blockdevices"`
}

// BlockDeviceLister defines the interface for listing the block devices
// on a Linux system.
type BlockDeviceLister interface {
	List() (*BlockDevices, error)
}

// DefaultBlockDeviceLister represents the primary implementation of the
// BlockDeviceLister interface
type DefaultBlockDeviceLister struct{}

// List returns a list of block devices on a Linux system by executing the
// `lsblk` command with the `--json` flag, parsing it's output into a BlockDevices struct.
// If the command execution or JSON parsing fails, an error is returned.
func (r *DefaultBlockDeviceLister) List() (*BlockDevices, error) {
	lsblkCmd := exec.Command("lsblk", "--json")
	lsblkOut, err := lsblkCmd.Output()
	if err != nil {
		return &BlockDevices{}, fmt.Errorf("%w", err)
	}

	var lsblk BlockDevices
	if err = json.Unmarshal(lsblkOut, &lsblk); err != nil {
		return &BlockDevices{}, fmt.Errorf("lsblk parsing: %w", err)
	}

	return &lsblk, nil
}

// LinuxSearcher implements DriveSearcher for Linux by fanning out goroutines
// across all block device mountpoints reported by lsblk.
type LinuxSearcher struct {
	DeviceLister BlockDeviceLister
}

// NewSystemSearcher returns a SystemSearcher wired with a LinuxSearcher
// backed by the real lsblk-based block device lister.
func NewSystemSearcher(fsys afero.Fs) *SystemSearcher {
	return &SystemSearcher{
		Fsys: fsys,
		Searcher: &LinuxSearcher{
			DeviceLister: &DefaultBlockDeviceLister{},
		},
	}
}

// Search lists block devices and spawns a goroutine per mountpoint group
// (device-level and child-level). Loop devices are skipped. The first
// successful hit is sent on searchChan; ctx cancellation stops remaining workers.
// Search closes searchChan when all goroutines have finished.
func (ls *LinuxSearcher) Search(ctx context.Context, fsys afero.Fs, fileName string) (string, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var wg sync.WaitGroup
	searchChan := make(chan SearchResult, 1)

	devices, err := ls.DeviceLister.List()
	if err != nil {
		return "", fmt.Errorf("%w", err)
	}

	for _, device := range devices.Blockdevices {
		if device.Type == "loop" {
			continue
		}

		if device.Mountpoints != nil {
			wg.Add(1)
			go func(mounts []string) {
				defer wg.Done()
				searchMountpoints(ctx, fsys, mounts, fileName, searchChan)
			}(device.Mountpoints)
		}

		for _, child := range device.Children {
			if child.Mountpoints != nil {
				wg.Add(1)
				go func(mounts []string) {
					defer wg.Done()
					searchMountpoints(ctx, fsys, mounts, fileName, searchChan)
				}(child.Mountpoints)
			}
		}
	}

	go func() {
		wg.Wait()
		close(searchChan)
	}()

	return drainSearchChan(cancel, searchChan)
}

// searchMountpoints searches for a file with the specified name across the
// provided mountpoints, skipping ones rejected by isMountpointSearchable.
// Walk errors on individual mountpoints (e.g. transient I/O issues, races
// with unmount) are treated as "no match" so other mountpoints still get
// scanned. If the file is found, the path is sent on c; context cancellation
// is honored on send.
func searchMountpoints(ctx context.Context, fs afero.Fs, mountpoints []string, fileName string, c chan SearchResult) {
	for _, mountpoint := range mountpoints {
		if !isMountpointSearchable(mountpoint) {
			continue
		}

		filePath, err := GetFilePath(fs, mountpoint, fileName)
		if err != nil || filePath == "" {
			continue
		}

		select {
		case c <- SearchResult{Path: filePath, Err: nil}:
		case <-ctx.Done():
		}

		return
	}
}

// isMountpointSearchable determines whether a mountpoint is a valid candidate
// for a file search. It rejects empty paths, the root path, paths with invalid
// characters, and paths that don't fall under a known valid mount prefix.
func isMountpointSearchable(mountpoint string) bool {
	if mountpoint == "" || mountpoint == "/" {
		return false
	}

	if !pathRegexp.MatchString(mountpoint) {
		return false
	}

	return slices.ContainsFunc(validMountPrefixes, func(s string) bool {
		return mountpoint == s || strings.HasPrefix(mountpoint, s+"/")
	})
}
