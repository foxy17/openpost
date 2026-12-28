// Command openpost-python-runner runs workflow Python scripts away from
// OpenPost. The same image also serves as the scripts' way to the internet.
package main

import (
	"errors"
	"log"
	"os"

	"github.com/openpost/backend/internal/pythonrunner"
	"github.com/openpost/backend/internal/pythonrunner/sandbox"
)

const python = "/usr/local/bin/python3"

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) error {
	switch {
	case len(args) == 1 && args[0] == "serve":
		runner, err := sandbox.New(python)
		if err != nil {
			return err
		}
		return runner.Serve(pythonrunner.SocketPath)
	case len(args) == 1 && args[0] == "proxy":
		return sandbox.ServeProxy()
	case len(args) == 2 && args[0] == sandbox.SweepCommand:
		return sandbox.Sweep(args[1])
	}
	return errors.New("usage: openpost-python-runner serve|proxy")
}
