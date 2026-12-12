package main

import (
	"io"
	"time"
)

// stdinWait is how long print mode waits for the first byte of a piped,
// non-terminal stdin before going on without it, as Claude Code does (3 s).
// A caller that holds stdin open without writing (a harness, `sleep | …`)
// would otherwise block the prompt forever.
var stdinWait = 3 * time.Second

// readPipedStdin reads r to EOF once its first byte arrives within wait.
// waited reports that nothing arrived in time; the pending read is abandoned.
func readPipedStdin(r io.Reader, wait time.Duration) (data []byte, waited bool, err error) {
	type chunk struct {
		b   []byte
		err error
	}
	first := make(chan chunk, 1)
	go func() {
		buf := make([]byte, 32*1024)
		n, err := r.Read(buf)
		first <- chunk{buf[:n], err}
	}()
	timer := time.NewTimer(wait)
	defer timer.Stop()
	var c chunk
	select {
	case c = <-first:
	case <-timer.C:
		return nil, true, nil
	}
	if c.err == io.EOF {
		return c.b, false, nil
	}
	if c.err != nil {
		return nil, false, c.err
	}
	rest, err := io.ReadAll(r)
	if err != nil {
		return nil, false, err
	}
	return append(c.b, rest...), false, nil
}
