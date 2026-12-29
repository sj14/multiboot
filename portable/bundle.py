"""Collect the installer commands and their resolved ELF dependencies."""
from pathlib import Path
import shutil
import subprocess

commands = """
bash chmod dd ls mkdir mktemp rmdir stat sync cmp udevadm
blkid blockdev lsblk mount mountpoint sfdisk umount
mkfs.vfat mkfs.ext4 mkfs.exfat mcopy mdir mmd mren mtype
""".split()

for directory in ("bin", "lib", "libexec"):
    Path(directory).mkdir()

for name in commands:
    program = Path(shutil.which(name)).resolve()
    target = Path("libexec", program.name)
    if not target.exists():
        shutil.copy(program, target)
        dependencies = subprocess.check_output(["ldd", program], text=True)
        for line in dependencies.splitlines():
            path = line.split("=>")[-1].strip().split()[0]
            if path.startswith("/"):
                library = Path("lib", Path(path).name)
                if not library.exists():
                    shutil.copy(path, library)
    if name != program.name:
        Path("libexec", name).symlink_to(program.name)
    Path("bin", name).symlink_to("../multiboot")
