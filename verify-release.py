"""Verify anonymous downloads before updating the single-page site."""
import hashlib
import re
import sys
import tempfile
from pathlib import Path
from subprocess import run

tag = sys.argv[1]
if not re.fullmatch(r'v\d+\.\d+\.\d+', tag):
    raise SystemExit('Expected vX.Y.Z')
page = Path('docs/index.html')
html = page.read_text()
old = re.search(r'v\d+\.\d+\.\d+', html).group()
updated = html.replace(old, tag).replace('abchrome_'+old[1:]+'_', 'abchrome_'+tag[1:]+'_')
base = f'https://github.com/maoshultz-droid/ab-chrome-site/releases/download/{tag}/'
names = re.findall(re.escape(base) + r'([a-zA-Z0-9._-]+)"', updated)
if len(set(names)) != 7 or len(names) != 7 or 'SHA256SUMS' not in names:
    raise SystemExit('Expected seven distinct release assets')
with tempfile.TemporaryDirectory() as work:
    for name in names:
        run(['curl', '-fsSL', '--retry', '2', '--max-time', '120', '--proto', '=https',
             base + name, '-o', name], cwd=work, check=True)
    sums = {}
    for line in (Path(work) / 'SHA256SUMS').read_text().splitlines():
        digest, filename = line.split()
        sums[filename] = digest
    if set(sums) != set(names) - {'SHA256SUMS'}:
        raise SystemExit('Unexpected checksum manifest')
    for name, digest in sums.items():
        if hashlib.sha256((Path(work) / name).read_bytes()).hexdigest() != digest:
            raise SystemExit('Invalid checksum for ' + name)
        print(name, 'OK')
page.write_text(updated)
