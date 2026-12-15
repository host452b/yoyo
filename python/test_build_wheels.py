"""Verify the platform tags and script paths without a Go toolchain."""

import tempfile
import unittest
from pathlib import Path
from zipfile import ZipFile

from build_wheels import PLATFORMS, build_wheel


class WheelTest(unittest.TestCase):
    def test_script_names(self):
        self.assertEqual(
            {(arch, tag) for system, arch, tag in PLATFORMS if system == "windows"},
            {("amd64", "win_amd64"), ("arm64", "win_arm64")},
        )
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            binary = root / "binary"
            binary.write_bytes(b"test binary")
            readme = root / "README.md"
            readme.write_text("test", encoding="utf-8")
            for system, arch, tag in PLATFORMS:
                with self.subTest(system=system, arch=arch):
                    path = build_wheel("1.0.0", tag, binary, readme, root)
                    script = "yoyo.exe" if system == "windows" else "yoyo"
                    member = "yoyo_cli-1.0.0.data/scripts/" + script
                    info = "yoyo_cli-1.0.0.dist-info/"
                    with ZipFile(path) as wheel:
                        self.assertEqual(wheel.read(member), binary.read_bytes())
                        self.assertIn(member.encode(), wheel.read(info + "RECORD"))
                        self.assertIn(f"Tag: py3-none-{tag}".encode(), wheel.read(info + "WHEEL"))
