//go:build http

package main

// httpAvailable reports whether `foxxycode http` is compiled in. Specs gate their
// @http scenarios on it instead of failing where the surface does not exist.
const httpAvailable = true

func runHTTP(args []string) error {
	return runServeCommand("http", args)
}
