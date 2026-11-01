import copy
import importlib.util
import pathlib
import unittest

spec=importlib.util.spec_from_file_location("v35",pathlib.Path(__file__).with_name("check_v35_ro_deploy.py"))
m=importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)


class StaticGateTests(unittest.TestCase):
    def test_staged_compose(self):
        self.assertEqual(m.audit(), [])

    def test_mutation_matrix(self):
        import json, subprocess
        out=subprocess.run(["docker","compose","-f",str(m.COMPOSE),"config","--format","json"],
                           capture_output=True,text=True,check=True)
        original=json.loads(out.stdout)["services"]["sberdisk-ro-webdav"]
        mutations={
          "public_port":lambda s:s["ports"][0].update(host_ip="0.0.0.0"),
          "writable_root":lambda s:s.update(read_only=False),
          "root_user":lambda s:s.update(user="0:0"),
          "all_caps":lambda s:s.update(cap_drop=[]),
          "privileged":lambda s:s.update(privileged=True),
          "fuse_device":lambda s:s.update(devices=["/dev/fuse"]),
          "rw_secret":lambda s:s["volumes"][1].update(read_only=False),
          "insecure_tmp_mount":lambda s:s["volumes"][1]["bind"].update(create_host_path=True),
          "missing_auth":lambda s:s["healthcheck"].update(test=["CMD","true"]),
          "missing_memory":lambda s:s.update(mem_limit=0),
          "credential_env":lambda s:s["environment"].update(TOKEN="do-not-allow"),
        }
        for name,change in mutations.items():
            with self.subTest(name=name):
                bad=copy.deepcopy(original)
                change(bad)
                self.assertTrue(m.check_service(bad),f"unsafe mutation accepted: {name}")


if __name__=="__main__":
    unittest.main()
