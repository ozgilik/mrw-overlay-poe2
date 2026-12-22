//go:build !windows

package appupdate

// validUpdateTarget reports whether target is an application executable the
// staged helper may replace on this platform. Unix binaries have no required
// extension; the running executable's own path is what gets replaced.
func validUpdateTarget(target, staged string) bool {
	return target != "" && target != staged
}
