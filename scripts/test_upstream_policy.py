"""Path policy glob semantics shared by costing, previews and application."""

from unittest import TestCase

from upstream_policy import disposition, glob_match


class GlobMatchTests(TestCase):
    def match(self, pattern, *paths, missing=()):
        for path in paths:
            self.assertTrue(glob_match(pattern, path), f"{pattern} vs {path}")
        for path in missing:
            self.assertFalse(glob_match(pattern, path), f"{pattern} vs {path}")

    def test_exact_and_single_star_do_not_cross_directories(self):
        self.match("README", "README", missing=("README.md", "a/README"))
        self.match("a/*.go", "a/one.go", missing=("a/b/one.go", "one.go"))

    def test_question_mark_matches_one_character_but_not_a_separator(self):
        self.match("a?c", "abc", missing=("a/c", "ac", "abbc"))

    def test_trailing_double_star_matches_everything_under_the_directory(self):
        self.match("external/ui/chunks/**", "external/ui/chunks/app.js",
                   "external/ui/chunks/a/b.js", missing=("external/ui/chunks", "other/app.js"))

    def test_double_star_between_slashes_also_matches_zero_directories(self):
        self.match("a/**/b", "a/b", "a/x/b", "a/x/y/b", missing=("axb", "b"))

    def test_leading_double_star_matches_the_root_too(self):
        self.match("**/c", "c", "a/c", "a/b/c", missing=("a/c/d",))

    def test_last_matching_rule_wins(self):
        policy = {"rules": [
            {"action": "manual", "paths": ["docs/**"], "reason": "first", "cost": False},
            {"action": "skip", "paths": ["docs/ru/**"], "reason": "second"},
        ]}
        self.assertEqual(disposition(policy, "docs/ru/page.md")["action"], "skip")
        self.assertEqual(disposition(policy, "docs/page.md")["action"], "manual")
        self.assertEqual(disposition(policy, "internal/agent/x.go")["action"], "clean")
