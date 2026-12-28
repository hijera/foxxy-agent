"""Run the full Go suite or select packages in a draft PR's actual build."""

from collections import defaultdict
from fnmatch import fnmatchcase
import json
import os
from pathlib import Path
import subprocess


# Test harnesses can read fixtures across packages, and native includes need
# not belong to the importing Go package. go list cannot trace those edges.
NATIVE_SUFFIXES = {".c", ".cc", ".cpp", ".cxx", ".m", ".mm", ".h", ".hh", ".hpp", ".hxx",
                   ".inc", ".s", ".sx", ".asm", ".f", ".for", ".f90", ".swig", ".swigcxx", ".syso"}

# These tests read repository files outside their package without go:embed.
# Patterns match the full repository-relative path, including directory separators.
TEST_INPUTS = {
    "internal/brand": ("docs/assets/*", "external/ui/public/*"),
    "internal/config": ("docs/config.schema.json", "external/ui/src/ui/i18n/__fixtures__/ui-schema.json"),
    "internal/docsgen": ("docs/ru/README.md", "docs/nav.yaml", "docs/ru/nav.yaml"),
    "internal/forkguard": ("UPSTREAM_SYNC.md", ".cursor/rules/upstream-divergences.mdc",
                           ".claude/rules/upstream-divergences.md", "*.go"),
    "internal/llm": ("cmd/foxxycode/codex.go", "cmd/foxxycode/devin.go", "cmd/foxxycode/providers.go",
                     "external/httpserver/*_auth_http.go", "external/httpserver/providers_models_http.go"),
    "internal/platform": ("cmd/*.go", "internal/*.go", "external/*.go"),
    "internal/rules": (".cursor/rules/*.mdc", ".claude/rules/*.md", "CLAUDE.md", ".codex/rules.md"),
    "internal/update": (".dockerignore", "docker-compose.yml", "docs/assets/*",
                        "external/ui/src/*.ts", "external/ui/src/*.tsx", "external/ui/src/*.js",
                        "external/ui/src/*.jsx", "external/ui/src/*.mjs", "external/ui/src/*.css"),
    "external/scheduler/tools": ("external/ui/src/ui/i18n/messages/en.ts", "external/ui/src/ui/i18n/messages/ru.ts"),
}


def requires_full_suite(path: Path) -> bool:
    return (path.name in {"go.mod", "go.sum", "go.work", "go.work.sum"}
            or "testdata" in path.parts or path.suffix == ".feature"
            or path.suffix.lower() in NATIVE_SUFFIXES
            # Go tests also read build and distribution files directly.
            or path.as_posix() in {"Dockerfile", "Makefile"}
            or path.is_relative_to(".github/workflows")
            or path.is_relative_to("packaging")
            or (path.is_relative_to("scripts") and path.suffix in {".sh", ".ps1"})
            or (path.is_relative_to("editors") and path.suffix != ".go"))


def build_packages(root: Path, tags: str):
    # go list emits consecutive objects, including only buildable packages for
    # this matrix job. Run it after the UI build so embedded files exist.
    fields = ("Dir,Module,ImportPath,Imports,TestImports,XTestImports,"
              "EmbedFiles,TestEmbedPatterns,XTestEmbedPatterns")
    data = subprocess.check_output(
        ["go", "list", f"-tags={tags}", f"-json={fields}", "./..."], cwd=root, encoding="utf-8")
    decoder = json.JSONDecoder()
    offset = 0
    while offset < len(data):
        if data[offset].isspace():
            offset += 1
            continue
        package, offset = decoder.raw_decode(data, offset)
        yield package


def selected_packages(root: Path, tags: str, base: str | None) -> list[str]:
    if not base:
        return ["./..."]
    # HEAD is GitHub's test merge. Its first parent is available at depth 2.
    diff = subprocess.check_output(
        ["git", "diff", "--name-only", "--no-renames", "-z", base, "HEAD", "--"], cwd=root)
    paths = {Path(os.fsdecode(path)) for path in diff.split(b"\0") if path}
    if any(requires_full_suite(path) for path in paths):
        return ["./..."]

    touched = {path.parent for path in paths if path.suffix == ".go"}
    changed_parents = {parent for path in paths for parent in path.parents}
    # go list only sees surviving inputs. For deleted files, also check
    # packages embedding files beneath any ancestor of the old path.
    deleted_parents = {parent for path in paths if not (root / path).exists() for parent in path.parents}
    if "ui" in tags.split(",") and any(path.is_relative_to("external/ui") for path in paths):
        touched.add(Path("external/ui"))
    directories = {}
    module_path = None
    importers = defaultdict(set)
    selected = set()
    test_readers = set()
    for package in build_packages(root, tags):
        directory = Path(package["Dir"]).relative_to(root)
        name = package["ImportPath"]
        directories[name] = directory
        module = package.get("Module")
        if module and Path(module["Dir"]) == root:
            module_path = module["Path"]
        for field in ("Imports", "TestImports", "XTestImports"):
            for dependency in package.get(field, []):
                importers[dependency].add(name)
        # Plain go list exposes test patterns but only resolves production
        # embeds. Check the owning tests for any change below their directory,
        # including a deletion that leaves a pattern with no matches.
        if directory in changed_parents and (package.get("TestEmbedPatterns") or package.get("XTestEmbedPatterns")):
            test_readers.add(name)
        embedded = package.get("EmbedFiles", [])
        if (directory in touched or (embedded and directory in deleted_parents)
                or any(directory / path in paths for path in embedded)):
            selected.add(name)

    pending = list(selected)
    # A deleted or build-tagged package can disappear from go list while
    # TestImports still names it. Run its importers, never the missing path.
    if module_path:
        for directory in touched - set(directories.values()):
            pending.append((Path(module_path) / directory).as_posix())
    while pending:
        for importer in importers[pending.pop()] - selected:
            selected.add(importer)
            pending.append(importer)
    # Only the reader's tests depend on these inputs. Do not pull in all
    # importers of a widely used package such as internal/config.
    selected.update(test_readers)
    changed = {path.as_posix() for path in paths}
    for name, directory in directories.items():
        patterns = TEST_INPUTS.get(directory.as_posix(), ())
        if any(fnmatchcase(path, pattern) for pattern in patterns for path in changed):
            selected.add(name)
    return sorted("." if directories[name] == Path(".") else "./" + directories[name].as_posix()
                  for name in selected)


def main():
    tags = os.environ["GO_TAGS"]
    base = os.environ.get("BASE_SHA") if os.environ.get("IS_DRAFT") == "true" else None
    packages = selected_packages(Path.cwd(), tags, base)
    if packages:
        subprocess.run(["go", "test", f"-tags={tags}", *packages], check=True)
    else:
        print("No affected Go packages in this build.")


if __name__ == "__main__":
    main()
