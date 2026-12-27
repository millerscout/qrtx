//go:build !windows

package qrtx

// tryLockGuard locks path without waiting. ok is false when another holder has
// it. The OS drops the lock when its process dies, so it is never stale.
func tryLockGuard(path string) (unlock func(), ok bool, err error) {
	return tryLockFile(path)
}
