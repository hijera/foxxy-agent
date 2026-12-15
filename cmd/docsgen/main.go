// Command docsgen generates the parts of the documentation that follow the code
// or the navigation map and checks the rest. See docs/contributing/documentation.md.
//
//	go run ./cmd/docsgen -write            # regenerate (make docs)
//	go run ./cmd/docsgen                   # check only, exit 1 on drift (make docs-check)
//	go run ./cmd/docsgen -write -skip-cli  # everything but the CLI reference (make docs-fast)
//	go run ./cmd/docsgen -publish -skip-cli  # render docs/llms.txt and docs/llms-full.txt for the website build
//	go run ./cmd/docsgen -stamp docs/ru/features/mcp.md  # record that a translation is current (make docs-stamp)
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/hijera/foxxycode-agent/internal/docsgen"
)

func main() {
	root := flag.String("root", ".", "repository root")
	write := flag.Bool("write", false, "write the generated files instead of checking them")
	tags := flag.String("tags", "", "build tags of the foxxycode binary the CLI reference is generated from")
	binary := flag.String("foxxycode", "", "path to a built foxxycode binary (built from source when empty)")
	skipCLI := flag.Bool("skip-cli", false, "leave the CLI reference untouched (no binary is built or run)")
	rawBase := flag.String("raw-base", docsgen.DefaultRawBase, "base URL of the raw Markdown for llms.txt")
	publish := flag.Bool("publish", false, "also render the files that are published but not kept in the repository (docs/llms.txt, docs/llms-full.txt and their translations)")
	stamp := flag.Bool("stamp", false, "stamp the translated pages named as arguments: they follow their English pages as they are now")
	unchanged := flag.Bool("unchanged", false, "with -stamp: accept a translation that did not change since HEAD (the English change needs none)")
	staleTranslations := flag.String("stale-translations", "error", "a translation behind its English page is an error or a warning (the pre-commit hook)")
	flag.Parse()

	abs, err := filepath.Abs(*root)
	if err != nil {
		fail(err)
	}
	if *stamp {
		if flag.NArg() == 0 {
			fail(fmt.Errorf("-stamp needs the translated pages to stamp (docs/ru/...)"))
		}
		report, err := docsgen.Stamp(abs, flag.Args(), *unchanged)
		for _, line := range report {
			fmt.Println(line)
		}
		if err != nil {
			fail(err)
		}
		return
	}
	res, err := docsgen.Generate(docsgen.Options{Root: abs, Binary: *binary, Tags: *tags, RawBase: *rawBase, SkipCLI: *skipCLI, StaleTranslationsWarn: *staleTranslations == "warn"})
	if err != nil {
		fail(err)
	}
	for _, w := range res.Warnings {
		fmt.Fprintln(os.Stderr, "warning:", w)
	}
	if *publish {
		written, err := res.WritePublished(abs)
		if err != nil {
			fail(err)
		}
		for _, rel := range written {
			fmt.Println("published", rel)
		}
	}
	if *write {
		if err := res.Write(abs); err != nil {
			fail(err)
		}
		fmt.Println("wrote the generated files")
	} else {
		res.Problems = append(res.Problems, res.Stale(abs)...)
	}
	for _, p := range res.Problems {
		fmt.Fprintln(os.Stderr, p)
	}
	if len(res.Problems) > 0 {
		fmt.Fprintf(os.Stderr, "docsgen: %d problem(s)\n", len(res.Problems))
		os.Exit(1)
	}
	fmt.Println("docsgen: ok")
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "docsgen:", err)
	os.Exit(2)
}
