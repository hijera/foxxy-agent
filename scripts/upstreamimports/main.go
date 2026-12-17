// Command upstreamimports parses a snapshot supplied by upstream_packages.py.
// It never loads packages or executes code from the revision under review.
package main

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"log"
	"os"
	"strconv"
)

type header struct {
	Package string
	Imports []string
}

func main() {
	var sources map[string]string
	if err := json.NewDecoder(os.Stdin).Decode(&sources); err != nil {
		log.Fatal(err)
	}
	out := make(map[string]header, len(sources))
	for path, source := range sources {
		file, err := parser.ParseFile(token.NewFileSet(), path, source, parser.ImportsOnly)
		if err != nil {
			log.Fatal(err)
		}
		h := header{Package: file.Name.Name, Imports: []string{}}
		for _, spec := range file.Imports {
			name, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				log.Fatalf("%s: %v", path, err)
			}
			h.Imports = append(h.Imports, name)
		}
		out[path] = h
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		log.Fatal(err)
	}
}
