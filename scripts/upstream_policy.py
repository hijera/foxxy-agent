"""Path policy shared by wave costing, previews and guarded application."""

import re
from pathlib import Path

from upstream_ledger import load_yaml
from upstream_imports import PACKAGES

DEFAULT_POLICY = "upstream-policy.yaml"
ACTIONS = {"clean", "manual", "generated", "skip"}


def glob_match(pattern: str, path: str) -> bool:
    parts = []
    index = 0
    while index < len(pattern):
        char = pattern[index]
        if char == "*":
            double = index + 1 < len(pattern) and pattern[index + 1] == "*"
            if double and (index == 0 or parts[-1] == "/") and pattern[index + 2:index + 3] == "/":
                # Standard glob: a `**/` segment also matches zero directories.
                parts.append("(?:.*/)?")
                index += 3
                continue
            if double:
                parts.append(".*")
                index += 2
                continue
            parts.append("[^/]*")
        elif char == "?":
            parts.append("[^/]")
        else:
            parts.append(re.escape(char))
        index += 1
    return re.fullmatch("".join(parts), path) is not None


def validate_policy(document: dict) -> None:
    if not isinstance(document, dict) or set(document) != {"version", "rules"}:
        raise ValueError("Policy requires exactly: version, rules")
    if type(document.get("version")) is not int or document["version"] != 1:
        raise ValueError("Policy version must be 1")
    if not isinstance(document.get("rules"), list):
        raise ValueError("Policy rules must be a list")
    for number, rule in enumerate(document["rules"], 1):
        if not isinstance(rule, dict) or not set(rule) <= {"action", "paths", "reason", "cost"}:
            raise ValueError(f"Policy rule {number} has unknown fields")
        if set(rule) != {"action", "paths", "reason"} and set(rule) != {"action", "paths", "reason", "cost"}:
            raise ValueError(f"Policy rule {number} requires action, paths, reason and optional cost")
        if rule["action"] not in ACTIONS:
            raise ValueError(f"Policy rule {number} has an invalid action")
        if not isinstance(rule["paths"], list) or not rule["paths"] or any(
                not isinstance(path, str) or not path or path.startswith("/") or ".." in Path(path).parts
                for path in rule["paths"]):
            raise ValueError(f"Policy rule {number}.paths must contain relative glob patterns")
        if not isinstance(rule["reason"], str) or not rule["reason"].strip():
            raise ValueError(f"Policy rule {number}.reason is required")
        if "cost" in rule and type(rule["cost"]) is not bool:
            raise ValueError(f"Policy rule {number}.cost must be boolean")


def policy_from_text(text: str, source: str) -> dict:
    document = load_yaml(text, source)
    validate_policy(document)
    return {"path": source, "present": True, **document}


def load_policy(path: Path, required: bool = False) -> dict:
    if not path.exists() and not required:
        return {"path": str(path), "present": False, "version": 1, "rules": []}
    return policy_from_text(path.read_text(encoding="utf-8"), str(path))


def match_rule(policy: dict, path: str) -> dict | None:
    matched = None
    for rule in policy.get("rules", []):
        if any(glob_match(pattern, path) for pattern in rule["paths"]):
            matched = rule
    return matched


def disposition(policy: dict, path: str) -> dict:
    if path.rpartition("/")[0] in PACKAGES:
        return {"action": "skip", "reason": "Direct Go import. Update the pinned module.", "cost": False}
    rule = match_rule(policy, path)
    if rule is None:
        return {"action": "clean", "reason": "No path policy override.", "cost": True}
    return {"action": rule["action"], "reason": rule["reason"], "cost": rule.get("cost", True)}


# Gates that must hold for every path a row touches: anything but clean is
# refused, and when several paths match, the strongest gate wins.
RESTRICTIVENESS = {"clean": 0, "manual": 1, "generated": 2, "skip": 3}


def strictest_disposition(policy: dict, paths) -> dict:
    return max((disposition(policy, path) for path in sorted(paths)),
               key=lambda item: RESTRICTIVENESS[item["action"]])


def public_policy(policy: dict) -> dict:
    return {key: value for key, value in policy.items() if key not in {"path", "present"}}
