from types import SimpleNamespace
from unittest import TestCase
from unittest.mock import Mock

from bauh.api.abstract.controller import SoftwareManager
from bauh.view.core.controller import GenericSoftwareManager
from bauh.view.qt.thread import ShowScreenshots


def _run(manager) -> dict:
    thread = ShowScreenshots(i18n=Mock(), manager=manager, pkg=SimpleNamespace(model=object()))
    results = []
    thread.notify_finished = results.append
    thread.run()
    return results[0]


class ScreenshotsTest(TestCase):

    def test_default_yields_nothing(self):
        """ the gems without get_screenshots (brew, cargo, ostree, scramjet, ujust) """
        self.assertEqual((), tuple(SoftwareManager.get_screenshots(Mock(), Mock())))

    def test_generic_manager_with_none(self):
        manager = Mock(spec=GenericSoftwareManager)
        manager.get_screenshots = Mock(return_value=None)
        generic = GenericSoftwareManager.__new__(GenericSoftwareManager)
        generic._get_manager_for = lambda pkg: manager
        self.assertEqual((), tuple(generic.get_screenshots(Mock())))

    def test_thread_with_none(self):
        manager = Mock()
        manager.get_screenshots.return_value = None
        self.assertEqual((), _run(manager)['screenshots'])

    def test_thread_with_error(self):
        manager = Mock()
        manager.get_screenshots.side_effect = RuntimeError('no network')
        self.assertEqual((), _run(manager)['screenshots'])

    def test_thread_with_urls(self):
        manager = Mock()
        manager.get_screenshots.return_value = iter(('a.png', 'b.png'))
        self.assertEqual(('a.png', 'b.png'), _run(manager)['screenshots'])
