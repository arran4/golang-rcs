package main

import "github.com/arran4/golang-rcs/internal/cli"

func generatedRunWithRuntime(args []string, rt *cli.Runtime) int {
	if rt == nil {
		rt = &cli.Runtime{}
	}
	root, err := NewRootWithContext("gorcs", version, commit, date, rt)
	outErr := rt.Stderr
	if root != nil {
		root.Stdin = rt.Stdin
		root.Stdout = rt.Stdout
		root.Stderr = rt.Stderr
		if outErr == nil {
			outErr = root.outputStderr()
		}
	}
	if err == nil {
		err = root.Execute(args)
	}
	generatedRenderError(outErr, err)
	return generatedExitCode(err)
}
