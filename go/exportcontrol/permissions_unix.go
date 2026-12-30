//go:build unix

package exportcontrol

import (
	"os"
	"syscall"
)

// keepPermissionsOf gives the staged file the mode/owner/group of the file it
// replaces (best effort: filesystems without POSIX modes must not fail export).
func keepPermissionsOf(target, staged string) {
	oldInfo, err := os.Stat(target)
	if err != nil || !oldInfo.Mode().IsRegular() {
		return
	}
	if st, ok := oldInfo.Sys().(*syscall.Stat_t); ok {
		if err := os.Chown(staged, int(st.Uid), int(st.Gid)); err != nil {
			_ = os.Chown(staged, -1, int(st.Gid))
		}
	}
	_ = os.Chmod(staged, oldInfo.Mode().Perm())
}
