"""Keep only stable Linux archives and official hashes in the installer fallback."""
import json
from pathlib import Path
import re
import sys


def manifest(metadata):
    tag = metadata['tag_name']
    if (metadata['draft'] is not False or metadata['prerelease'] is not False or
            not re.fullmatch(r'v(?:0|[1-9][0-9]*)(?:\.(?:0|[1-9][0-9]*)){2}', tag)):
        raise ValueError('A stable upstream release is required')
    assets = []
    for arch in ('amd64', 'arm64', '386', 'armv7'):
        for suffix in ('', '-musl'):
            name = f'sing-box-{tag[1:]}-linux-{arch}{suffix}.tar.gz'
            matches = [a.get('digest') for a in metadata['assets'] if a['name'] == name]
            if len(matches) != 1 or not re.fullmatch(r'sha256:[0-9a-f]{64}', matches[0] or ''):
                raise ValueError(f'Missing or ambiguous SHA-256 for {name}')
            assets.append({'name': name, 'digest': matches[0]})
    return {'tag_name': tag, 'assets': assets}


if __name__ == '__main__':
    release = manifest(json.loads(Path(sys.argv[1]).read_bytes()))
    Path(sys.argv[2]).write_bytes(json.dumps(release, separators=(',', ':')).encode('ascii'))
