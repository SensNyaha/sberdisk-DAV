import hashlib
import json
import pathlib
import shutil
import tarfile
import tempfile
import unittest

import verify_v38_image_export as verifier

ROOT=pathlib.Path(__file__).resolve().parents[1]
REAL=ROOT/"dist"/verifier.EXPECTED_FILE

def copy_release(dir):
    target=dir/verifier.EXPECTED_FILE
    shutil.copyfile(REAL,target)
    for suffix in (".manifest.json",".sha256"):
        shutil.copyfile(pathlib.Path(str(REAL)+suffix),pathlib.Path(str(target)+suffix))
    return target

def reset_outer_hash(target):
    with target.open("rb") as f:
        digest=verifier.sha256_stream(f)
    meta=pathlib.Path(str(target)+".manifest.json")
    obj=json.loads(meta.read_text(encoding="utf-8-sig"))
    obj["sha256"]=digest
    meta.write_text(json.dumps(obj),encoding="utf8")
    pathlib.Path(str(target)+".sha256").write_text(
        digest.upper()+"  "+target.name+"\n",encoding="ascii"
    )

class OfflineExportVerifierTests(unittest.TestCase):
    @unittest.skipUnless(REAL.is_file(),"exported image not present in this clone")
    def test_actual_prebuilt_image(self):
        result=verifier.verify(REAL)
        self.assertEqual(result["platform"],"linux/amd64")
        self.assertEqual(result["runtimeUser"],"65532:65532")
        self.assertGreaterEqual(result["verifiedOCIBlobs"],5)

    @unittest.skipUnless(REAL.is_file(),"exported image not present in this clone")
    def test_tampered_checksum_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            target=copy_release(pathlib.Path(tmp))
            pathlib.Path(str(target)+".sha256").write_text(
                "f"*64+"  "+target.name+"\n",encoding="ascii"
            )
            with self.assertRaisesRegex(ValueError,"checksum sidecar"):
                verifier.verify(target)

    @unittest.skipUnless(REAL.is_file(),"exported image not present in this clone")
    def test_tampered_oci_blob_rejected_even_with_new_outer_sha(self):
        with tempfile.TemporaryDirectory() as tmp:
            target=copy_release(pathlib.Path(tmp))
            with tarfile.open(target,"r:") as tf:
                blob=next(m for m in tf.getmembers() if m.isfile() and
                    m.name.startswith("blobs/sha256/") and m.size>1)
                offset=blob.offset_data
            with target.open("r+b") as f:
                f.seek(offset)
                first=f.read(1)
                f.seek(offset)
                f.write(bytes([first[0]^1]))
            reset_outer_hash(target)
            with self.assertRaisesRegex(ValueError,"OCI blob SHA-256"):
                verifier.verify(target)

if __name__=="__main__":
    unittest.main()
