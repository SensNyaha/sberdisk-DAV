"""Pure regression tests for the FUSE unmount acceptance probe."""

import unittest

from mountpoint_observation import confirmed_unmounted


class MountpointObservationTests(unittest.TestCase):
    def test_existing_directory_not_mounted(self):
        self.assertTrue(confirmed_unmounted(32, 1))

    def test_missing_directory_not_mounted(self):
        self.assertTrue(confirmed_unmounted(1, 0))

    def test_mounted_directory_must_not_pass(self):
        self.assertFalse(confirmed_unmounted(0, 1))
        self.assertFalse(confirmed_unmounted(0, 0))

    def test_mountpoint_error_with_existing_directory_must_not_pass(self):
        self.assertFalse(confirmed_unmounted(1, 1))

    def test_failed_container_probe_must_not_pass(self):
        self.assertFalse(confirmed_unmounted(1, None))
        self.assertFalse(confirmed_unmounted(1, 125))

    def test_unexpected_exit_must_not_pass(self):
        for exit_code in (-1, 2, 125, 126, 127, 137):
            self.assertFalse(confirmed_unmounted(exit_code, 0))


if __name__ == "__main__":
    unittest.main()
