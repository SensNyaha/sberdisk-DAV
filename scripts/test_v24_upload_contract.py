#!/usr/bin/env python3
import importlib.util
import json
import pathlib
import tempfile
import unittest

MOD = pathlib.Path(__file__).with_name("audit_v24_upload_contract.py")
spec = importlib.util.spec_from_file_location("v24_protocol_audit", MOD)
audit = importlib.util.module_from_spec(spec)
spec.loader.exec_module(audit)


class ContractAuditTests(unittest.TestCase):
    def test_real_redacted_evidence(self):
        r = audit.inspect()
        self.assertEqual(len(r["observations"]), 8)
        self.assertEqual(len(r["unverifiedSessionCapabilities"]), 6)
        self.assertFalse(r["mayAutoRetryUncertainUpload"])
        self.assertFalse(r["mayAssume409EndsExistingSession"])
        self.assertFalse(r["mayAutoClearPendingJournal"])
        self.assertFalse(r["liveMutationsPerformed"])
        self.assertEqual(
            {o["host"] for o in r["observations"]},
            {"apigw.sberdisk.ru", "upload.sberdisk.ru", "download.sberdisk.ru"},
        )

    def test_unknown_endpoint_never_becomes_api(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = pathlib.Path(tmp) / "upload-schema-redacted.json"
            data = {
                "format": "sberdisk-redacted-write-schema-v1",
                "records": [{
                    "operation": "session_status",
                    "host": "upload.sberdisk.ru",
                    "method": "GET",
                    "endpoint": "/upload/multisessions/status",
                    "status": 200,
                }],
            }
            path.write_text(json.dumps(data), encoding="utf8")
            with self.assertRaisesRegex(ValueError, "unknown endpoint"):
                audit.inspect([path])

    def test_nonredacted_input_is_refused(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = pathlib.Path(tmp) / "sensitive.har"
            path.write_text("{}", encoding="utf8")
            with self.assertRaisesRegex(ValueError, "only explicitly redacted"):
                audit.inspect([path])

    def test_wrong_host_even_with_known_path(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = pathlib.Path(tmp) / "upload-schema-redacted.json"
            data = {
                "format": "sberdisk-redacted-write-schema-v1",
                "records": [{
                    "operation": "begin_upload",
                    "host": "fintech.sberbank.ru",
                    "method": "POST",
                    "endpoint": "/upload/multisessions",
                    "status": 200,
                }],
            }
            path.write_text(json.dumps(data), encoding="utf8")
            with self.assertRaisesRegex(ValueError, "unknown endpoint"):
                audit.inspect([path])


if __name__ == "__main__":
    unittest.main()
