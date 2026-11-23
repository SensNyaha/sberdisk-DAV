"""Fail-closed offline unit tests for scoped 106-source GC batch planning."""
import copy
import unittest

import prepare_multifile_gc_dryrun as planner


def fixture():
    return [
        dict(
            key=f"chunkfs/{'a'*32}/block-{n:012d}-gen-{n+1000:020d}",
            id=1500000000+n, size=2097152,
            sha256=f"{n:064x}", sdk_receipt_digest=f"{n+8000:064x}",
        )
        for n in range(106)
    ]


class PlanTest(unittest.TestCase):
    def test_106_exact_sources_partition_into_bounded_passes(self):
        groups=planner.group_sources(fixture())
        self.assertEqual([r["source_count"] for r in groups], [24,24,24,24,10])
        self.assertEqual([r["pass"] for r in groups], list(range(1,6)))
        self.assertEqual(sum(r["bytes"] for r in groups), 222298112)
        self.assertEqual(len({obj["id"] for row in groups for obj in row["sources"]}),106)

    def test_input_order_does_not_change_verified_plan(self):
        original=fixture()
        self.assertEqual(planner.group_sources(original),planner.group_sources(list(reversed(original))))

    def test_reject_duplicate_ids_or_keys(self):
        for problem in ("id","key"):
            with self.subTest(problem=problem):
                rows=fixture()
                rows[27][problem]=rows[0][problem]
                with self.assertRaises(ValueError):
                    planner.group_sources(rows)

    def test_refuse_foreign_path_or_non_source_item(self):
        for key in ("files/large-bundle/alpha.bin",
                    "chunkfs/other/block-000000000000-gen-00000000000000000001",
                    "chunkfs/"+"a"*32+"/trailing-data",
                    "../chunkfs/"+"a"*32+"/block-000000000000-gen-00000000000000000001"):
            with self.subTest(key=key):
                rows=fixture()
                rows[0]["key"]=key
                with self.assertRaises(ValueError):
                    planner.group_sources(rows)

    def test_refuse_wrong_source_size_or_digest(self):
        for field,value in (("size", 3<<20),("sha256","not-a-digest"),
                            ("sdk_receipt_digest","e"*63)):
            with self.subTest(field=field):
                rows=fixture()
                rows[30][field]=value
                with self.assertRaises(ValueError):
                    planner.group_sources(rows)

    def test_refuse_missing_or_oversized_source_set(self):
        rows=fixture()
        for variant in (rows[:-1], rows+[copy.deepcopy(rows[0])]):
            with self.assertRaises(ValueError):
                planner.group_sources(variant)

    def test_refuse_mutation_of_pass_size(self):
        for max_size in (23,25,0,100):
            with self.subTest(max_size=max_size):
                with self.assertRaises(ValueError):
                    planner.group_sources(fixture(),max_size)


if __name__=="__main__":
    unittest.main()
