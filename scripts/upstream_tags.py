"""Upstream tags live in their own namespace so fork tags never collide with them."""

from upstream_ledger import PortError

UPSTREAM_TAG_PREFIX = "refs/upstream/tags/"


def tag_commit(repo, tag: str, git) -> str | None:
    for ref in (f"{UPSTREAM_TAG_PREFIX}{tag}", f"refs/tags/{tag}"):
        try:
            return git(repo, "rev-parse", "--verify", "--end-of-options", ref + "^{commit}").strip()
        except PortError:
            continue
    return None


def tag_targets(repo, git) -> dict[str, str]:
    """Enumerate mirrored names first, then unshadowed local names, each in ref order."""
    output = git(repo, "for-each-ref", "--sort=refname", "refs/tags/", UPSTREAM_TAG_PREFIX,
                 "--format=%(refname)\t%(objectname)\t%(*objectname)")
    local, upstream = {}, {}
    for line in output.splitlines():
        name, oid, peeled = line.split("\t")
        commit = peeled or oid
        if name.startswith(UPSTREAM_TAG_PREFIX):
            upstream[name[len(UPSTREAM_TAG_PREFIX):]] = commit
        else:
            local[name.removeprefix("refs/tags/")] = commit
    for name, commit in local.items():
        upstream.setdefault(name, commit)
    return upstream


def tags_in(repo, git, shas: set[str]) -> dict[str, list[str]]:
    found = {}
    for name, commit in tag_targets(repo, git).items():
        if commit in shas:
            found.setdefault(commit, []).append(name)
    return found


def exact_tag(repo, sha: str, git) -> str | None:
    return next((name for name, commit in tag_targets(repo, git).items() if commit == sha), None)
