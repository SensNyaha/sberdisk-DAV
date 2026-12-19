import http.client
import pathlib
import tempfile
import threading
import unittest

import rw_multifile_range_webseed as webseed


class RangeWebSeedTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.root = pathlib.Path(self.temp.name)
        (self.root / "nested").mkdir()
        (self.root / "nested" / "payload.bin").write_bytes(b"0123456789")
        self.outside = self.root.parent / (self.root.name + "-outside")
        self.outside.write_bytes(b"secret")
        self.server = webseed.BoundedHTTPServer(
            ("127.0.0.1", 0), webseed.Handler, self.root, max_bytes=6
        )
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()
        self.port = self.server.server_address[1]

    def tearDown(self):
        self.server.shutdown()
        self.thread.join()
        self.server.server_close()
        self.outside.unlink(missing_ok=True)
        self.temp.cleanup()

    def request(self, target, headers=None):
        connection = http.client.HTTPConnection("127.0.0.1", self.port, timeout=3)
        connection.request("GET", target, headers=headers or {})
        response = connection.getresponse()
        result = response.status, response.getheaders(), response.read()
        connection.close()
        return result

    def test_range_and_wire_budget(self):
        status, headers, body = self.request(
            "/nested/payload.bin", {"Range": "bytes=2-4"}
        )
        self.assertEqual(status, 206)
        self.assertEqual(body, b"234")
        self.assertIn(("Content-Range", "bytes 2-4/10"), headers)
        self.assertEqual(self.server.reserved_bytes, 3)

        status, _, body = self.request(
            "/nested/payload.bin", {"Range": "bytes=0-3"}
        )
        self.assertEqual(status, 429)
        self.assertEqual(body, b"")
        self.assertEqual(self.server.reserved_bytes, 3)

    def test_path_traversal_is_not_served_or_charged(self):
        status, _, _ = self.request("/%2e%2e/" + self.outside.name)
        self.assertEqual(status, 404)
        self.assertEqual(self.server.request_count, 0)
        self.assertEqual(self.server.reserved_bytes, 0)


if __name__ == "__main__":
    unittest.main()
