"""Exact Go package boundaries, including for mixed-ownership subdirectories."""

import os
import re
import subprocess

MODULE = "github.com/EvilFreelancer/coddy-agent"
REPOSITORY = "github.com/coddy-project/coddy-agent"
FORK = "github.com/hijera/foxxycode-agent"
PACKAGES = (
    "external/cli/markup",
    "external/cli/tui",
    "external/cli/xutil",
    "external/gateway/replyquote",
)
IMPORTS = tuple(f"{MODULE}/{package}" for package in PACKAGES)
# Only restore complete import paths. markup/xwindow and xutil/xvfbtest stay local.
LOCAL_IMPORT = re.compile(r'(["\x60])' + re.escape(FORK) + r'/(' +
                          "|".join(map(re.escape, PACKAGES)) + r')\1')


def restore_imports(text: str, paths) -> str:
    if not any(path.endswith(".go") for path in paths):
        return text
    return LOCAL_IMPORT.sub(lambda m: m[1] + MODULE + "/" + m[2] + m[1], text)


def dependency_line(path: str, line: str) -> bool:
    text = line.strip()
    if path.endswith(".go"):
        return bool(re.fullmatch(r'(?:import\s+)?(?:[\w.]+\s+)?(["\x60])(?:' +
                                 "|".join(map(re.escape, IMPORTS)) + r')\1(?:\s*//.*)?', text))
    if path == "go.mod":
        text = text.partition("//")[0].rstrip()
        return bool(re.fullmatch(rf"(?:require )?{re.escape(MODULE)} v[\w.+-]+|"
                                 rf"replace {re.escape(MODULE)} => {re.escape(REPOSITORY)} v[\w.+-]+", text))
    return path == "go.sum" and text.startswith(REPOSITORY + " v")


if __name__ == "__main__":
    # The fork's ./... no longer discovers tests in the dependency.
    # A parent go.work can redirect these imports to an unpinned checkout.
    raise SystemExit(subprocess.call(["go", "test", "-tags=cli,gateway", *IMPORTS],
                                     env={**os.environ, "GOWORK": "off"}))
