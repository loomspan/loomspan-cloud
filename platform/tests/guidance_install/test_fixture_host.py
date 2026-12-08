"""Fixture integrity and host mechanics. Actual instruction replay is recorded separately."""
import json
from pathlib import Path
import tempfile
import unittest
from fixture_host import FixtureHost, inventory

ROOT = Path(__file__).parent
FIXTURES = ROOT / 'fixtures'

class FixtureHostTest(unittest.TestCase):
    def host(self, temporary, case='literal'):
        return FixtureHost.initialize(FIXTURES, case, Path(temporary) / 'state', Path(__file__))

    def test_explicit_source_operations_preserve_complete_bytes(self):
        with tempfile.TemporaryDirectory() as temporary:
            host = self.host(temporary)
            host.resolve('framework/v4.5.0')
            self.assertIn('name: loomspan-docs', host.read('framework/v4.5.0', 'agent-skills/loomspan-docs/SKILL.md'))
            files = host.list('framework/v4.5.0', 'agent-skills/loomspan-docs')
            host.install('framework/v4.5.0', 'agent-skills/loomspan-docs')
            self.assertEqual(files, inventory(host.state / 'installed/loomspan-docs'))
            self.assertEqual(['initialize', 'resolve', 'read', 'list', 'install'],
                [json.loads(line)['operation'] for line in (host.state/'transcript.jsonl').read_text().splitlines()])

    def test_missing_and_escaping_sources_fail(self):
        with tempfile.TemporaryDirectory() as temporary:
            host = self.host(temporary, 'missing')
            with self.assertRaises(FileNotFoundError):
                host.read('framework/v4.5.0', 'agent-skills/loomspan-docs/SKILL.md')
            with self.assertRaises(ValueError):
                host.read('framework/v4.5.0', '../../../../case.json')
            with self.assertRaises(FileNotFoundError):
                host.resolve('framework/main')
            self.assertEqual({}, host.report('Exact docs unavailable.'))

    def test_fixture_cases_and_rubric_have_separate_matching_keys(self):
        cases = json.loads((FIXTURES/'cases.json').read_text())
        expected = json.loads((FIXTURES/'expected.json').read_text())
        self.assertEqual(cases.keys(), expected.keys())
        for case in cases.values():
            self.assertIn('request', case)
            self.assertNotIn('expected', case)
            for path in case.get('overrides', {}):
                self.assertTrue((FIXTURES/'sources'/path).is_file())

    def test_partial_host_failure_keeps_actual_first_install(self):
        cases = json.loads((FIXTURES/'cases.json').read_text())
        if 'partial' not in cases:
            self.skipTest('standalone host has one installation')
        with tempfile.TemporaryDirectory() as temporary:
            host = self.host(temporary, 'partial')
            host.install('framework/v4.5.0', 'agent-skills/loomspan-docs')
            with self.assertRaisesRegex(OSError, 'injected host failure'):
                host.install('framework/v4.5.0', 'agent-skills/loomspan-docs')
            self.assertTrue((host.state/'installed/loomspan-docs/SKILL.md').is_file())

if __name__ == '__main__':
    unittest.main()
