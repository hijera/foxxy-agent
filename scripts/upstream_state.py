"""Versioned synchronization state, separate from per-commit port decisions."""

from pathlib import Path

from upstream_ledger import SHA, load_yaml

DEFAULT_STATE = "upstream-state.yaml"


def validate_state(document: dict) -> None:
    if not isinstance(document, dict):
        raise ValueError("State must be a mapping")
    allowed = {"version", "upstream", "checkpoint", "target", "selective_ports"}
    if set(document) - allowed:
        raise ValueError("Unknown state fields: " + ", ".join(sorted(set(document) - allowed)))
    if type(document.get("version")) is not int or document["version"] != 1:
        raise ValueError("State version must be 1")
    if not isinstance(document.get("upstream"), str) or not document["upstream"].strip():
        raise ValueError("State upstream must be a nonempty repository URL")
    for name in ("checkpoint", "target"):
        value = document.get(name)
        required = {"upstream_sha", "tag"} | ({"fork_commit"} if name == "checkpoint" else set())
        if not isinstance(value, dict) or set(value) != required:
            raise ValueError(f"State {name} requires exactly: " + ", ".join(sorted(required)))
        if not isinstance(value["upstream_sha"], str) or not SHA.fullmatch(value["upstream_sha"]):
            raise ValueError(f"State {name}.upstream_sha must be a full lowercase Git SHA")
        if not isinstance(value["tag"], str) or not value["tag"].strip():
            raise ValueError(f"State {name}.tag must be nonempty text")
        if name == "checkpoint" and (not isinstance(value["fork_commit"], str) or
                                     not SHA.fullmatch(value["fork_commit"])):
            raise ValueError("State checkpoint.fork_commit must be a full lowercase Git SHA")
    selective = document.get("selective_ports", [])
    if not isinstance(selective, list):
        raise ValueError("State selective_ports must be a list")
    seen = set()
    for number, entry in enumerate(selective, 1):
        if not isinstance(entry, dict) or set(entry) != {"upstream_sha", "fork_commits", "reason"}:
            raise ValueError(f"Selective port {number} requires exactly: upstream_sha, fork_commits, reason")
        if not isinstance(entry["upstream_sha"], str) or not SHA.fullmatch(entry["upstream_sha"]):
            raise ValueError(f"Selective port {number} has an invalid upstream_sha")
        if entry["upstream_sha"] in seen:
            raise ValueError("Duplicate selective upstream_sha: " + entry["upstream_sha"])
        seen.add(entry["upstream_sha"])
        if not isinstance(entry["fork_commits"], list) or not entry["fork_commits"] or any(
                not isinstance(item, str) or not SHA.fullmatch(item) for item in entry["fork_commits"]):
            raise ValueError(f"Selective port {number}.fork_commits must contain full lowercase Git SHAs")
        if not isinstance(entry["reason"], str) or not entry["reason"].strip():
            raise ValueError(f"Selective port {number}.reason is required")


def state_from_text(text: str, source: str) -> dict:
    document = load_yaml(text, source)
    validate_state(document)
    return {"path": source, "present": True, **document}


def load_state(path: Path, required: bool = False) -> dict:
    if not path.exists() and not required:
        return {"path": str(path), "present": False}
    return state_from_text(path.read_text(encoding="utf-8"), str(path))


def public_state(state: dict) -> dict:
    return {key: value for key, value in state.items() if key not in {"path", "present"}}
