package main

import (
	"context"
	"fmt"
	"io"
)

// runLocal is implemented in cli_run_local_impl.go once the runtime packages
// are available; this indirection keeps the CLI buildable in isolation.
var runLocal = func(ctx context.Context, model, input string, stdout, stderr io.Writer) int {
	fmt.Fprintln(stderr, "onlybash run --local: in-process runtime is not linked in this build")
	return 1
}
