"""结构证据按来源身份和实际映射定位，不按主题名写入人工通过状态。"""

import unittest

from structure_proof import source_evidence


class SourceProofTest(unittest.TestCase):
    def test_root_order_header_and_unmapped_settings_are_independent_facts(self):
        analysis = {
            "documents": [
                {
                    "key": "home",
                    "role": "home",
                    "scope": "home",
                    "selection": "selected",
                    "nodeID": "page1",
                    "nodes": [
                        {
                            "nodeID": "source-a",
                            "sourceField": "home.nodes[0]",
                            "settings": {"title": "正文", "notConsumed": 2},
                        },
                        {"nodeID": "source-b", "settings": {}},
                    ],
                },
                {
                    "key": "header",
                    "role": "header",
                    "kind": "header",
                    "scope": "home",
                    "selection": "selected",
                    "nodeID": "head1",
                    "nodes": [{"nodeID": "row1", "settings": {}}],
                },
                {
                    "key": "library",
                    "role": "inventory",
                    "scope": "inventory",
                    "selection": "inventory",
                    "nodes": [{"nodeID": "unrelated", "settings": {"unused": 1}}],
                },
            ]
        }
        mapping = {
            "sections": [
                {"source": "source-a", "target": "native-a"},
                {"source": "source-b", "target": "native-b"},
            ],
            "header": "head1",
            "fieldMappings": [{"sourceField": "home.nodes[0]", "fields": ["title"], "ignoredFields": []}],
        }
        evidence = source_evidence(analysis, mapping)
        self.assertTrue(evidence["sourceOrderMatched"])
        self.assertTrue(evidence["headerSelection"]["matched"])
        self.assertEqual([x["setting"] for x in evidence["fieldCoverage"]["unmapped"]], ["notConsumed"])
        self.assertEqual(evidence["fieldCoverage"]["state"], "pending-audit")
        self.assertNotIn("structurePassed", evidence)
        self.assertNotIn("bindingsPassed", evidence)
        mapping["sections"].reverse()
        self.assertFalse(source_evidence(analysis, mapping)["sourceOrderMatched"])


if __name__ == "__main__":
    unittest.main()
