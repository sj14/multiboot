import os
import unittest
from unittest.mock import patch

from ci_changes import ALL, PLATFORMS, checks_for, selected_checks


class ChangeSelection(unittest.TestCase):
    def test_inputs(self):
        examples = {
            "DEVELOPMENT.md": set(),
            "README.md": {"package"},
            "portable/default.nix": {"package"},
            "tests/installer.nix": {"linux", "package"},
            "installer/internal/disk/open_linux.go": {"linux", "package"},
            "installer/internal/disk/disk_darwin_test.go": {"macos"},
            "installer/internal/disk/storage.ps1": {"windows"},
            "installer/cmd/multiboot/gui_unix.go": {"linux", "macos", "package"},
            "installer/internal/installer/layout.go": PLATFORMS | {"package"},
            "installer/go.sum": PLATFORMS | {"package"},
            "tests/extents.py": {"grub"},
            "tests/check.py": ALL,
            "windows/setup.c": ALL,
            "flake.lock": ALL,
            "new-build-input": ALL,
        }
        for path, expected in examples.items():
            with self.subTest(path=path):
                self.assertEqual(checks_for(path), expected)

    @patch.dict(os.environ, GITHUB_REF_TYPE="tag", GITHUB_EVENT_NAME="push")
    def test_tags_always_run_everything(self):
        self.assertEqual(selected_checks(), ALL)

    @patch.dict(os.environ, GITHUB_REF_TYPE="branch", GITHUB_EVENT_NAME="pull_request",
                PR_BASE="base", PR_HEAD="head")
    @patch("ci_changes.subprocess.run")
    def test_pull_request_includes_both_sides_of_rename(self, run):
        run.return_value.returncode = 0
        run.return_value.stdout = b"installer/a_windows.go\0installer/a_linux.go\0README.md\0"
        self.assertEqual(selected_checks(), {"linux", "windows", "package"})
        self.assertIn("base...head", run.call_args.args[0])
        self.assertIn("--no-renames", run.call_args.args[0])


if __name__ == "__main__":
    unittest.main()
