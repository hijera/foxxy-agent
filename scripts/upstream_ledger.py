"""Strict, read-only loading of the upstream port ledger."""

from pathlib import Path
import re


STATUSES = {"ported", "adapted", "partial", "deferred", "skipped"}
OPEN_STATUSES = {"partial", "deferred"}
LEDGER_FIELDS = {"version", "upstream", "notes", "ports"}
SHA = re.compile(r"(?:[0-9a-f]{40}|[0-9a-f]{64})\Z")


class PortError(Exception):
    """An actionable input or repository error."""


def load_yaml(text: str, source: str, *, fields: set[str] | None = None, kind: str = "document"):
    try:
        import yaml
    except ImportError as exc:
        raise ValueError("Reading upstream YAML requires: python -m pip install -r scripts/requirements-upstream.txt") from exc

    def location(mark):
        return f"{source}:{mark.line + 1}:{mark.column + 1}" if mark is not None else source

    class UniqueLoader(yaml.SafeLoader):
        def construct_document(self, node):
            self.root = node
            return super().construct_document(node)

        def construct_object(self, node, deep=False):
            try:
                return super().construct_object(node, deep=deep)
            except (ValueError, KeyError, IndexError, OverflowError, AttributeError):
                # Explicit scalar tags can raise conversion errors containing the input.
                if not isinstance(node, yaml.ScalarNode):
                    raise
                raise ValueError(f"Invalid YAML scalar at {location(node.start_mark)}") from None

    def unique_mapping(loader, node):
        result = {}
        for key_node, value_node in node.value:
            key = loader.construct_object(key_node, deep=True)
            if not isinstance(key, str):
                raise ValueError("YAML mapping keys must be strings")
            # A misplaced remote URL can itself be a valid YAML key.
            if node is loader.root and fields is not None and key not in fields:
                raise ValueError(f"Unknown {kind} fields at {location(key_node.start_mark)}")
            if key in result:
                raise ValueError(f"Duplicate YAML key at {location(key_node.start_mark)}")
            result[key] = loader.construct_object(value_node, deep=True)
        return result

    UniqueLoader.add_constructor(yaml.resolver.BaseResolver.DEFAULT_MAPPING_TAG, unique_mapping)
    try:
        return yaml.load(text, Loader=UniqueLoader)
    except yaml.YAMLError as exc:
        # PyYAML's formatted error includes source lines, possibly a remote URL with credentials.
        mark = getattr(exc, "problem_mark", None) or getattr(exc, "context_mark", None)
        raise ValueError(f"Invalid YAML in {location(mark)}") from None


def ledger_from_text(text: str, source: str) -> dict:
    document = load_yaml(text, source, fields=LEDGER_FIELDS, kind="ledger")
    validate_ledger(document)
    return {"path": source, "present": True, **document}


def load_ledger(path: Path, required: bool = False) -> dict:
    if not path.exists() and not required:
        return {"path": str(path), "present": False, "ports": []}
    return ledger_from_text(path.read_text(encoding="utf-8"), str(path))


def validate_ledger(document: dict) -> None:
    """Validate the same schema for loaded and newly recorded decisions."""
    if not isinstance(document, dict):
        raise ValueError("Ledger must be a mapping")
    if set(document) - LEDGER_FIELDS:
        raise ValueError("Unknown ledger fields")
    if type(document.get("version")) is not int or document["version"] != 1:
        raise ValueError("Ledger version must be 1")
    if not isinstance(document.get("upstream"), str) or not document["upstream"].strip():
        raise ValueError("Ledger upstream must be a nonempty repository URL")
    if "notes" in document and not isinstance(document["notes"], str):
        raise ValueError("Ledger notes must be text")
    ports = document.get("ports")
    if not isinstance(ports, list):
        raise ValueError("Ledger ports must be a list")
    seen = set()
    fields = {"upstream_sha", "status", "fork_commits", "reason", "remaining"}
    for number, entry in enumerate(ports, 1):
        label = f"Ledger entry {number}"
        if not isinstance(entry, dict) or set(entry) != fields:
            raise ValueError(f"{label} requires exactly: {', '.join(sorted(fields))}")
        sha = entry["upstream_sha"]
        if not isinstance(sha, str) or not SHA.fullmatch(sha):
            raise ValueError(f"{label}: upstream_sha must be a full lowercase Git SHA")
        if sha in seen:
            raise ValueError(f"Duplicate upstream_sha: {sha}")
        seen.add(sha)
        status = entry["status"]
        if not isinstance(status, str) or status not in STATUSES:
            raise ValueError(f"{label}: invalid status {status!r}")
        for field in ("fork_commits", "remaining"):
            value = entry[field]
            if not isinstance(value, list) or any(not isinstance(item, str) or not item.strip() for item in value):
                raise ValueError(f"{label}: {field} must be a list of nonempty strings")
        if any(not SHA.fullmatch(commit) for commit in entry["fork_commits"]):
            raise ValueError(f"{label}: fork_commits must contain full lowercase Git SHAs")
        if status in {"ported", "adapted", "partial"} and not entry["fork_commits"]:
            raise ValueError(f"{label}: {status} requires fork_commits as evidence")
        if not isinstance(entry["reason"], str) or not entry["reason"].strip():
            raise ValueError(f"{label}: reason is required")
        if status in OPEN_STATUSES and not entry["remaining"]:
            raise ValueError(f"{label}: {status} requires remaining work")
        if status not in OPEN_STATUSES and entry["remaining"]:
            raise ValueError(f"{label}: completed/skipped entries cannot have remaining work")
