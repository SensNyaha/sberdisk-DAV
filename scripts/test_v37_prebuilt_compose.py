import copy
import unittest
import check_v37_prebuilt_compose as gate

class PrebuiltComposeTests(unittest.TestCase):
 def test_exact_safe_baseline(self):
  normal=gate.load_service(gate.BASENAME)
  prebuilt=gate.load_service(gate.PREBUILT)
  self.assertEqual(gate.inspect(prebuilt,normal),[])

 def test_unsafe_mutations_fail_closed(self):
  baseline=gate.load_service(gate.BASENAME)
  safe=gate.load_service(gate.PREBUILT)
  changes={
   "registry_pull":lambda x:x.update(pull_policy="always"),
   "silent_pull":lambda x:x.pop("pull_policy",None),
   "go_build":lambda x:x.update(build={"context":"../../"}),
   "image_swap":lambda x:x.update(image="untrusted/remote:latest"),
   "public_port":lambda x:x["ports"][0].update(host_ip="0.0.0.0"),
   "root_user":lambda x:x.update(user="0:0"),
   "writable_root":lambda x:x.update(read_only=False),
   "privileged":lambda x:x.update(privileged=True),
   "secrets_not_ro":lambda x:x["volumes"][1].update(read_only=False),
   "weaker_health":lambda x:x["healthcheck"].update(test=["CMD","true"]),
  }
  for name,change in changes.items():
   with self.subTest(name=name):
    bad=copy.deepcopy(safe)
    change(bad)
    self.assertTrue(gate.inspect(bad,baseline),f"unsafe config accepted: {name}")

if __name__=="__main__":
 unittest.main()
