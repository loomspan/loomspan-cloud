"""Test-only skill host. The executing assistant selects sources and validates content."""
import argparse
import hashlib
import json
from pathlib import Path
import shutil
import stat


def inventory(root):
    files = {}
    for path in sorted(root.rglob('*')):
        info = path.lstat()
        if path.is_symlink() or getattr(info, 'st_file_attributes', 0) & stat.FILE_ATTRIBUTE_REPARSE_POINT:
            raise ValueError(f'linked source resource: {path}')
        if path.is_file():
            files[path.relative_to(root).as_posix()] = hashlib.sha256(path.read_bytes()).hexdigest()
    return files


class FixtureHost:
    def __init__(self, state):
        self.state = Path(state).resolve()
        self.config = json.loads((self.state / 'case.json').read_text())

    @classmethod
    def initialize(cls, fixtures, case, state, candidate):
        fixtures, state = Path(fixtures), Path(state)
        config = json.loads((fixtures / 'cases.json').read_text())[case]
        state.mkdir(parents=True, exist_ok=False)
        shutil.copytree(fixtures / 'sources', state / 'sources')
        for relative, content in config.get('overrides', {}).items():
            target = (state / 'sources' / relative).resolve()
            if not target.is_relative_to((state / 'sources').resolve()):
                raise ValueError('override escapes source tree')
            if content is None:
                target.unlink()
            else:
                target.write_text(content, encoding='utf-8')
        (state / 'case.json').write_text(json.dumps(config), encoding='utf-8')
        (state / 'installed').mkdir()
        host = cls(state)
        host.log('initialize', case=case, candidate_sha256=hashlib.sha256(Path(candidate).read_bytes()).hexdigest())
        return host

    def log(self, operation, **values):
        with (self.state / 'transcript.jsonl').open('a', encoding='utf-8') as output:
            output.write(json.dumps({'operation': operation, **values}) + '\n')

    def source(self, source, relative=''):
        root = (self.state / 'sources' / source).resolve()
        path = (root / relative).resolve()
        if not root.is_relative_to(self.state / 'sources') or not path.is_relative_to(root):
            raise ValueError('path escapes fixture source')
        if root.is_symlink() or any(p.is_symlink() for p in path.parents if p.is_relative_to(root)) or path.is_symlink():
            raise ValueError('linked fixture source')
        return path

    def resolve(self, source):
        path = self.source(source)
        if not path.is_dir():
            self.log('resolve', source=source, error='unavailable release source')
            raise FileNotFoundError(source)
        revision = hashlib.sha256(json.dumps(inventory(path), sort_keys=True).encode()).hexdigest()
        self.log('resolve', source=source, fixture_revision=revision)
        return revision

    def read(self, source, relative):
        path = self.source(source, relative)
        try:
            text = path.read_text(encoding='utf-8')
        except OSError as error:
            self.log('read', source=source, path=relative, error=str(error))
            raise
        self.log('read', source=source, path=relative, sha256=hashlib.sha256(path.read_bytes()).hexdigest())
        return text

    def list(self, source, relative):
        files = inventory(self.source(source, relative))
        self.log('list', source=source, path=relative, files=files)
        return files

    def install(self, source, relative):
        folder = self.source(source, relative)
        calls = sum(json.loads(line)['operation'] == 'install' for line in (self.state / 'transcript.jsonl').read_text().splitlines()) + 1
        if self.config.get('fail_install_call') == calls:
            self.log('install', source=source, path=relative, error='injected host failure')
            raise OSError('injected host failure')
        inventory(folder)
        target = self.state / 'installed' / folder.name
        shutil.copytree(folder, target)
        self.log('install', source=source, path=relative, scope='temporary-project', files=inventory(target))

    def report(self, observation):
        installed = inventory(self.state / 'installed')
        self.log('report', observation=observation, installed=installed)
        return installed


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('operation', choices=['init', 'resolve', 'read', 'list', 'install', 'report'])
    parser.add_argument('--state', required=True)
    parser.add_argument('--fixtures')
    parser.add_argument('--case')
    parser.add_argument('--candidate')
    parser.add_argument('--source')
    parser.add_argument('--path', default='')
    parser.add_argument('--observation', default='')
    args = parser.parse_args()
    if args.operation == 'init':
        FixtureHost.initialize(args.fixtures, args.case, args.state, args.candidate)
    else:
        host = FixtureHost(args.state)
        if args.operation == 'resolve':
            result = host.resolve(args.source)
        elif args.operation == 'report':
            result = host.report(args.observation)
        else:
            result = getattr(host, args.operation)(args.source, args.path)
        if result is not None:
            print(result if isinstance(result, str) else json.dumps(result, indent=2))


if __name__ == '__main__':
    main()
