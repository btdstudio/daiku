package watch

// op is a set of event kinds.
type op uint8

const (
	opCreate op = 1 << iota
	opRemove
	opRename
	opWrite
)

// fsEvent is one change under a watched folder.
type fsEvent struct {
	name string
	op   op
}

// backend is the OS watcher under the loop.
type backend interface {
	add(dir string, recursive bool) error // recursive is ignored when !subtree()
	remove(dir string) error              // returns once the watch is gone
	subtree() bool                        // add(dir, true) covers every folder under dir
	events() <-chan fsEvent
	errors() <-chan error
	close() error
}
