package qrtx

// pidRunning cannot probe a process without extra calls, so every file
// counts as running and the newest updatedAt decides.
func pidRunning(pid int) bool { return true }
