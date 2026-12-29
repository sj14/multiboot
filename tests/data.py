"""Populate a disposable exFAT image without mounts or elevated privileges."""
from pathlib import Path
import sys

from FATtools import Volume

assert Path('data.img').is_file()
volume = Volume.vopen('data.img', 'r+b')
folder = volume.opendir('isos') or volume.mkdir('isos')
for name in folder.listdir():
    folder.erase(name)
if sys.argv[1:]:
    Volume.copy_in(sys.argv[1:], folder)
volume.flush()
