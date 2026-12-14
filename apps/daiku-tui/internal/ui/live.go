package ui

// watchBatch asks for a re-read; all forces the open files to be read again.
type watchBatch struct{ all bool }

// watchEnded says the watcher stopped.
type watchEnded struct{}

// watchPanic carries a panic from the watcher to Update.
type watchPanic struct{ v any }
