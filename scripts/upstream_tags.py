"""Upstream tags live in their own namespace so fork tags never collide with them."""

from upstream_ledger import PortError

UPSTREAM_TAG_PREFIX = "refs/upstream/tags/"


def exact_ref(repo, ref: str, git) -> str | None:
    try:
        return git(repo, "show-ref", "--hash", "--verify", "--", ref).strip()
    except PortError:
        return None


def tag_commit(repo, tag: str, git) -> str | None:
    for ref in (f"{UPSTREAM_TAG_PREFIX}{tag}", f"refs/tags/{tag}"):
        oid = exact_ref(repo, ref, git)
        if oid is None:
            continue
        try:
            return git(repo, "rev-parse", "--verify", "--end-of-options", oid + "^{commit}").strip()
        except PortError as exc:
            raise PortError(f"Tag {ref} does not resolve to a commit.") from exc
    return None


def tag_targets(repo, git) -> dict[str, str]:
    """Enumerate mirrored names first, then unshadowed local names, each in ref order."""
    output = git(repo, "for-each-ref", "--sort=refname", "refs/tags/", UPSTREAM_TAG_PREFIX,
                 "--format=%(refname)\t%(objectname)\t%(*objectname)")
    local, upstream = {}, {}
    # Only LF ends a Git record. Unicode line separators are legal in ref names.
    for line in output.split("\n"):
        if not line:
            continue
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
