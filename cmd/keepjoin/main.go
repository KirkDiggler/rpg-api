// Command keepjoin joins two copies of one site into one file: the people file
// (the newest people and configuration) and the props file (the newest
// furniture and layout).
//
//	go run ./cmd/keepjoin -people <file> -props <file> -identity people|props -out <file>
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

const (
	exitFailure = 1
	exitUsage   = 2
	outputMode  = 0o644
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	fs := flag.NewFlagSet("keepjoin", flag.ContinueOnError)
	peoplePath := fs.String("people", "", "file carrying the newest people and configuration")
	propsPath := fs.String("props", "", "file carrying the newest furniture and layout")
	identity := fs.String("identity", "", "whose identity the site carries: people or props")
	outPath := fs.String("out", "", "file to write")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if *peoplePath == "" || *propsPath == "" || *identity == "" || *outPath == "" {
		fmt.Fprintln(os.Stderr, "keepjoin: -people, -props, -identity and -out are all required")
		fs.Usage()
		return exitUsage
	}
	if sameFile(*outPath, *peoplePath) || sameFile(*outPath, *propsPath) {
		fmt.Fprintln(os.Stderr, "keepjoin: -out must not be the same path as -people or -props")
		return exitUsage
	}

	people, err := os.ReadFile(*peoplePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "keepjoin:", err)
		return exitFailure
	}
	props, err := os.ReadFile(*propsPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "keepjoin:", err)
		return exitFailure
	}
	out, warnings, err := Join(people, props, *identity)
	if err != nil {
		fmt.Fprintln(os.Stderr, "keepjoin:", err)
		return exitFailure
	}
	// The operator names the output path on the command line; that is the tool.
	if err := os.WriteFile(*outPath, out, outputMode); err != nil { //nolint:gosec // path is the operator's own -out flag
		fmt.Fprintln(os.Stderr, "keepjoin:", err)
		return exitFailure
	}
	for _, w := range warnings {
		fmt.Fprintln(os.Stderr, w)
	}
	return 0
}

// sameFile reports whether two paths name the same file, following symlinks
// for each path that exists.
func sameFile(a, b string) bool {
	resolvedA, errA := resolve(a)
	resolvedB, errB := resolve(b)
	return errA == nil && errB == nil && resolvedA == resolvedB
}

func resolve(path string) (string, error) {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	return filepath.Abs(path)
}
