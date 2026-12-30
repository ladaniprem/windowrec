//go:build !unix

package exportcontrol

// keepPermissionsOf is a no-op on non-POSIX filesystems; the new file inherits
// the folder's ACLs (same as the Rust non-unix build).
func keepPermissionsOf(target, staged string) {}
