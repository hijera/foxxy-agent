"""Compare complete build-tag-independent source trees, without checking them out."""

from collections import Counter, defaultdict
from difflib import unified_diff
import json
import os
import re
import subprocess
import tempfile
from pathlib import Path
from zipfile import ZIP_DEFLATED, ZipFile, ZipInfo

from upstream_branding import fork_path, normalize
from upstream_imports import MODULE, PACKAGES, REPOSITORY
from upstream_preview import check_mappings, read_blobs, tree


def source_file(path):
    if path.endswith(".go"):
        return not any(p == "testdata" or p == "vendor" or p.startswith((".", "_"))
                       for p in path.split("/"))
    return path.startswith("external/ui/src/") and path.endswith((".ts", ".tsx", ".css", ".html"))


def source_changes(delta):
    """Keep both ends of a rename in scope or leave the whole rename to review."""
    return [row for row in delta if source_file(row["path"])
            and source_file(row.get("old_path", row["path"]))]


def snapshot(repo, ref, upstream):
    entries = tree(repo, ref)
    selected = {p: obj for p, obj in entries.items() if source_file(p) and obj["kind"] == "blob"}
    if upstream:
        check_mappings(selected, fork_path)
    blobs = read_blobs(repo, list(selected.values()))
    sources = {fork_path(p) if upstream else p: blobs[o["oid"]] for p, o in selected.items()}
    manifests = {p: obj for p, obj in entries.items() if p.split("/")[-1] == "package.json"
                 and obj["kind"] == "blob" and "node_modules" not in p.split("/")}
    content = read_blobs(repo, list(manifests.values()))
    dependencies = {}
    for path, obj in manifests.items():
        package = json.loads(content[obj["oid"]])
        dependencies[path] = {name: version for section in ("dependencies", "devDependencies",
                                                             "peerDependencies", "optionalDependencies")
                              for name, version in package.get(section, {}).items()}
    return sources, dependencies


def npm_audit(upstream, fork):
    rows = []
    for path in sorted(upstream.keys() | fork.keys()):
        old, new = upstream.get(path, {}), fork.get(path, {})
        rows.append({"path": path, "owner": "shared" if path in upstream and path in fork else
                     "upstream" if path in upstream else "extension",
                     "common": sorted(name for name in old.keys() & new.keys() if old[name] == new[name]),
                     "changed": {name: [old[name], new[name]] for name in sorted(old.keys() & new.keys())
                                 if old[name] != new[name]},
                     "local": sorted(new.keys() - old.keys()), "upstream": sorted(old.keys() - new.keys())})
    return rows


def groups(files):
    packages = defaultdict(set)
    for path in files:
        if path.endswith(".go"):
            packages[path.rpartition("/")[0]].add(path)
    return packages


def go_headers(sources):
    """Parse production imports once per snapshot, without applying host build tags."""
    files = {path: data.decode("utf-8") for path, data in sources.items()
             if path.endswith(".go") and not path.endswith("_test.go") and "internal" not in path.split("/")}
    if not files:
        return {}
    helper = Path(__file__).resolve().with_name("upstreamimports")
    result = subprocess.run(["go", "run", "main.go"], cwd=helper, input=json.dumps(files).encode(),
                            capture_output=True)
    if result.returncode:
        raise ValueError(result.stderr.decode("utf-8", "replace"))
    return json.loads(result.stdout)


def classify(package, sources, local, headers=None):
    """Include every platform's production sources. Test imports do not bind consumers."""
    if not sources:
        return "extension", "FoxxyCode only"
    prod = [path for path in sources if not path.endswith("_test.go")]
    if not prod:
        return "tests", "Test files only"
    if "internal" in package.split("/"):
        return "internal", "Go internal visibility"
    if headers is None:
        headers = go_headers(sources)
    if any(headers[path]["Package"] == "main" for path in prod):
        return "command", "Executable"
    if package in ("docs", "external/ui"):
        return "embed", "Embeds branded assets"
    refs = sorted({name.removeprefix(MODULE + "/") for path in prod for name in headers[path]["Imports"]
                   if name == MODULE or name.startswith(MODULE + "/")})
    if package == "external/cli/markup/xwindow":
        return "branded", "FoxxyCode window title and WM_CLASS"
    if refs:
        return "coupled", ", ".join(refs)
    if package in PACKAGES:
        return ("duplicate", "Local copy still present") if local else ("import", "Pinned dependency")
    return "review", "Public leaf, review semantics and branding"


def audit(repo, upstream, fork, export=None):
    original, upstream_npm = snapshot(repo, upstream, True)
    ours, local_npm = snapshot(repo, fork, False)
    base = {p: normalize(data, True, (p,)) for p, data in original.items()}
    local = {p: normalize(data, False) for p, data in ours.items()}
    direct = {p for p in base if p.rpartition("/")[0] in PACKAGES}
    shared = base.keys() & local.keys()
    patches = sorted(p for p in shared if base[p] != local[p])
    extensions = sorted(local.keys() - base.keys())
    omitted = sorted(base.keys() - local.keys() - direct)
    headers = go_headers(original)
    by_up, by_fork = groups(base), groups(local)
    rows = []
    for package in sorted(by_up.keys() | by_fork.keys()):
        files = by_up[package]
        mode, detail = classify(package, {p: original[p] for p in files}, by_fork[package], headers)
        rows.append({"path": package, "mode": mode, "reason": detail,
                     "upstream": len(files), "local": len(by_fork[package]),
                     "patched": len(files.intersection(patches)),
                     "extensions": len(by_fork[package] - files)})
    report = {"command": "packages", "upstream": upstream, "fork": fork,
              "counts": dict(sorted(Counter(r["mode"] for r in rows).items())),
              "npm": npm_audit(upstream_npm, local_npm),
              "packages": rows, "extensions": extensions, "patches": patches, "omitted": omitted,
              "imported": sorted(direct), "unchanged": sorted(shared - set(patches))}
    if export:
        export.mkdir(parents=True, exist_ok=False)
        (export / "inventory.json").write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
        with ZipFile(export / "extensions.zip", "x") as archive:
            for path in extensions:
                if any(part in ("", ".", "..") for part in path.split("/")) or re.search(r"[\\:\x00-\x1f]", path):
                    raise ValueError(f"Unsafe archive path {path!r}")
                archive.writestr(ZipInfo(path), ours[path], compress_type=ZIP_DEFLATED)
        # Never use an upstream-controlled filename as a write destination.
        with (export / "shared.diff").open("x", encoding="utf-8", newline="\n") as out:
            for path in patches:
                for line in unified_diff(base[path].decode().splitlines(True), local[path].decode().splitlines(True),
                                         "a/" + path, "b/" + path):
                    out.write(line if line.endswith("\n") else line + "\n\\ No newline at end of file\n")
    return report


def packages_markdown(report):
    q = chr(96)
    lines = ["# Package audit", "", f"Upstream {q}{report['upstream']}{q}. "
             "Paths use the FoxxyCode spelling. File counts include tests and all build tags.",
             "Dependencies list direct imports within the upstream module, excluding tests. "
             "A dependency on upstream internal types requires a local integration boundary.",
             "", "## Go packages", "",
             "| Package | Mode | Upstream | Local | Patched | Fork only | Reason or dependencies |",
             "| --- | --- | ---: | ---: | ---: | ---: | --- |"]
    for row in report["packages"]:
        lines.append(f"| {q}{row['path']}{q} | {row['mode']} | {row['upstream']} | {row['local']} | "
                     f"{row['patched']} | {row['extensions']} | {row['reason']} |")
    lines += ["", "## npm manifests", "",
              "Counts cover direct dependencies and development, peer and optional dependencies by name. "
              "Version ranges are compared as declared. The UI builds from source with its own manifest.",
              "", "| Manifest | Ownership | Same | Version changes | Fork only | Upstream only |",
              "| --- | --- | ---: | ---: | ---: | ---: |"]
    for row in report["npm"]:
        lines.append(f"| {q}{row['path']}{q} | {row['owner']} | {len(row['common'])} | "
                     f"{len(row['changed'])} | {len(row['local'])} | {len(row['upstream'])} |")
    lines += ["", "## File ownership", "",
              "Go and UI sources after path and brand normalization. This includes tests. "
              "A patch is a textual difference and may include formatting changes.", ""]
    for key in ("imported", "unchanged", "patches", "extensions", "omitted"):
        lines.append(f"- {key.capitalize()} — {len(report[key])}")
    lines += ["", "Run " + q + "python scripts/upstream.py packages --upstream " + report["upstream"] +
              " --export build/overlay" + q + " for the per-file inventory, dependency names, fork sources and shared source diff.",
              "See [UPSTREAM_SYNC.md](UPSTREAM_SYNC.md) for the update procedure."]
    return "\n".join(lines) + "\n"


def pin_imports(repo, target, git, write=False):
    """Resolve the exact upstream revision without running code from its tree."""
    entries = tree(repo, target)
    # Go excludes nested modules from the parent module's download.
    for package in PACKAGES:
        directory = package
        while directory:
            if directory + "/go.mod" in entries:
                raise ValueError(f"{package} belongs to a nested module at {directory}/go.mod. Review imports first.")
            directory = directory.rpartition("/")[0]
    selected = {p: obj for p, obj in entries.items()
                if (p == "go.mod" or (source_file(p) and p.rpartition("/")[0] in PACKAGES))
                and obj["kind"] == "blob"}
    blobs = read_blobs(repo, list(selected.values()))
    files = {path: blobs[obj["oid"]] for path, obj in selected.items()}
    if not re.search(rb"(?m)^module\s+" + re.escape(MODULE.encode()) + rb"\s*$", files.get("go.mod", b"")):
        raise ValueError("Upstream module identity changed. Review imports first.")
    headers = go_headers(files)
    for package in PACKAGES:
        sources = {p: data for p, data in files.items() if p.rpartition("/")[0] == package}
        if classify(package, sources, set(), headers)[0] != "import":
            raise ValueError(f"{package} is missing or no longer independent. Review imports first.")
    paths = [repo / name for name in ("go.mod", "go.sum")]
    if any(p.is_symlink() or not p.is_file() for p in paths):
        raise ValueError("Expected regular go.mod and go.sum files.")
    before = [p.read_bytes() for p in paths]
    with tempfile.TemporaryDirectory() as work:
        (Path(work) / "go.mod").write_bytes(before[0])
        (Path(work) / "go.sum").write_bytes(before[1])
        result = subprocess.run(["go", "mod", "download", "-json", REPOSITORY + "@" + target],
                                env={**os.environ, "GOWORK": "off"}, cwd=work, capture_output=True)
        if result.returncode:
            raise ValueError((result.stderr + result.stdout).decode("utf-8", "replace"))
        metadata = json.loads(result.stdout)
    after = updated_pin(*before, target, metadata)
    changed = before != after
    if write and changed:
        write_pin(paths, before, after, git)
    return {"command": "pin-imports", "target": target, "version": metadata["Version"],
            "changed": changed, "written": write and changed}


def write_pin(paths, before, after, git):
    """Stage both files on the same filesystem and reserve a rollback copy before replacing either."""
    mod, sums = paths
    with tempfile.TemporaryDirectory(dir=mod.parent, prefix=".pin-imports-") as directory:
        stage = Path(directory)
        for path, data in zip(paths, after):
            pending = stage / path.name
            pending.write_bytes(data)
            pending.chmod(path.stat().st_mode)
        backup = stage / "go.mod.old"
        backup.write_bytes(before[0])
        backup.chmod(mod.stat().st_mode)
        if (git(mod.parent, "status", "--porcelain", "--", "go.mod", "go.sum")
                or any(p.is_symlink() or p.read_bytes() != old for p, old in zip(paths, before))):
            raise ValueError("Commit or move edits to go.mod and go.sum before updating imports.")
        os.replace(stage / mod.name, mod)
        try:
            os.replace(stage / sums.name, sums)
        except OSError:
            if not mod.is_symlink() and mod.read_bytes() == after[0]:
                os.replace(backup, mod)
            raise


def updated_pin(mod, sums, target, metadata):

    version = metadata.get("Version", "")
    commit = metadata.get("Origin", {}).get("Hash")
    if (metadata.get("Path") != REPOSITORY or not re.fullmatch(r"v[\w.+-]+", version)
            or (commit != target if commit else not version.endswith("-" + target[:12]))):
        raise ValueError("Go resolved a different module or revision.")
    version_field = r" (v[\w.+-]+)(?=[ \t]*(?://[^\r\n]*)?\r?$)"
    require = re.compile(r"(?m)^([ \t]*(?:require )?" + re.escape(MODULE) + ")" + version_field)
    replace = re.compile(r"(?m)^(replace " + re.escape(MODULE + " => " + REPOSITORY) + ")" + version_field)
    text = mod.decode()
    matches = require.findall(text)
    replacements = replace.findall(text)
    if len(matches) != 1 or len(replacements) != 1 or matches[0][1] != replacements[0][1]:
        raise ValueError("Expected one matching Coddy require and replace pair.")
    old = matches[0][1]
    for pattern in (require, replace):
        text = pattern.sub(lambda m: m[1] + " " + version, text)
    lines = sums.decode().splitlines()
    for suffix, key in (("", "Sum"), ("/go.mod", "GoModSum")):
        checksum = metadata.get(key, "")
        if not re.fullmatch(r"h1:[A-Za-z0-9+/]+=*", checksum):
            raise ValueError(f"Missing Go checksum {key}")
        previous = f"{REPOSITORY} {old}{suffix} "
        current = f"{REPOSITORY} {version}{suffix} "
        if any(line.startswith(current) and line != current + checksum for line in lines):
            raise ValueError(f"Conflicting Go checksum {key}")
        indices = [i for i, line in enumerate(lines) if line.startswith((previous, current))]
        if not indices:
            raise ValueError(f"Missing tracked checksum {key}")
        lines[indices[0]] = current + checksum
        for index in reversed(indices[1:]):
            del lines[index]
    newline = "\r\n" if b"\r\n" in sums else "\n"
    return [text.encode(), (newline.join(lines) + newline).encode()]
