package qrtx

// Windows process creation flags. They sit in a file with no build tag so a
// test on any platform can check the value the Windows detach helper uses.
const (
	// createNoWindow gives the child a console that has no window; its own
	// children (git, go) inherit it and open none.
	createNoWindow = 0x08000000
	// createNewProcessGroup keeps Ctrl-C in the parent's console from
	// reaching the child.
	createNewProcessGroup = 0x00000200
	// detachedProcess leaves the child with no console at all, so each of its
	// console children opens a window of its own. Never use it for a child
	// that runs git.
	detachedProcess = 0x00000008

	// windowsDetachFlags is what detach passes as CreationFlags on Windows.
	windowsDetachFlags uint32 = createNoWindow | createNewProcessGroup
)
