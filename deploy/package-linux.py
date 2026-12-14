"""Build Linux install bundles from an existing release directory on any host."""

import argparse
import gzip
import hashlib
from pathlib import Path
import tarfile
import tempfile


ARCHES = ('amd64', 'arm64', 'armv7', '386')


def write_bundle(release: Path, output: Path, arch: str, edition: str, hashes: dict[str, str]) -> None:
    suffix = '-lite' if edition == 'lite' else ''
    name = f'mili{suffix}-linux-{arch}'
    files = ['install.sh', 'mili.sh', 'openmili.sh', f'openmili-panel{suffix}-linux-{arch}']
    # Only include named release assets. Do not inherit host ownership or mode bits.
    with tempfile.TemporaryDirectory(dir=output) as temp:
        root = Path(temp) / name
        root.mkdir()
        manifest = []
        for filename in files:
            data = (release / filename).read_bytes()
            digest = hashlib.sha256(data).hexdigest()
            if digest != hashes.get(filename):
                raise ValueError(f'Missing or mismatched release checksum for {filename}')
            (root / filename).write_bytes(data)
            manifest.append(f'{digest}  {filename}\n')
        (root / 'edition.txt').write_bytes((edition + '\n').encode('ascii'))
        (root / 'checksums.txt').write_bytes(''.join(manifest).encode('ascii'))
        bundle = Path(temp) / f'{name}.tar.gz'
        with bundle.open('xb') as raw, gzip.GzipFile(filename='', fileobj=raw, mode='wb', mtime=0, compresslevel=6) as gz:
            with tarfile.open(fileobj=gz, mode='w', format=tarfile.USTAR_FORMAT) as archive:
                for filename in ['', *files, 'edition.txt', 'checksums.txt']:
                    source = root / filename
                    info = archive.gettarinfo(str(source), arcname=f'{name}/{filename}')
                    info.uid = info.gid = info.mtime = 0
                    info.uname = info.gname = 'root'
                    info.mode = 0o644 if filename.endswith('.txt') else 0o755
                    if filename:
                        with source.open('rb') as stream:
                            archive.addfile(info, stream)
                    else:
                        archive.addfile(info)
        bundle.replace(output / bundle.name)
        print(f'Packaged {bundle.name}')


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('release', type=Path, help='Directory containing binaries, CLI scripts and checksums.txt')
    parser.add_argument('output', type=Path, help='Output directory for portable .tar.gz archives')
    parser.add_argument('--edition', choices=['full', 'lite', 'both'], default='full')
    args = parser.parse_args()
    hashes = {}
    for row in (args.release / 'checksums.txt').read_text('ascii').splitlines():
        digest, filename = row.split(maxsplit=1)
        # GNU sha256sum writes a '*' marker for binary files on Windows.
        filename = filename.removeprefix('*')
        if filename in hashes:
            raise ValueError(f'Duplicate manifest entry for {filename}')
        hashes[filename] = digest.lower()
    args.output.mkdir(parents=True, exist_ok=True)
    for arch in ARCHES:
        for edition in (('full', 'lite') if args.edition == 'both' else (args.edition,)):
            write_bundle(args.release, args.output, arch, edition, hashes)


if __name__ == '__main__':
    main()
