"""未验收的原生边界必须由明确能力声明阻断，不能靠类型名或字段存在放行。"""

import unittest

from batch_plan import analyze_theme
from capabilities import INTEGRATION_TYPES, assess_component, capability_manifest


class IntegrationCapabilityTest(unittest.TestCase):
    def test_declared_gaps_are_blocked_even_if_fields_exist(self):
        for kind in ("unregistered", "source-template-portability"):
            result = assess_component("integration", kind, {"panelKey": "present", "conditions": ["all"]})
            self.assertEqual(result["status"], "blocked")
            self.assertTrue(result["reason"])
            self.assertFalse(result["native"])
        manifest = capability_manifest()
        manifest["integrations"]["native-inline-nav-panel"]["status"] = "mapped"
        self.assertEqual(INTEGRATION_TYPES["native-inline-nav-panel"]["status"], "partial")
        result = assess_component("integration", "native-inline-nav-panel", {})
        self.assertEqual(result["native"], ["core.nav"])
        self.assertIn("_menu_item_block", result["blockingFields"])

    def test_actual_menu_reference_follows_declared_capability(self):
        doc = {
            "key": "cms:1",
            "kind": "cms_block",
            "role": "menu-block",
            "scope": "home",
            "selection": "selected",
            "nodeID": "1",
            "sourceField": "cms[1]",
            "nodes": [],
        }
        theme = {
            "slug": "test",
            "documents": [doc],
            "references": [
                {
                    "target": "cms:1",
                    "field": "menu[5]._menu_item_block",
                    "source": "content.xml",
                    "role": "menu-block",
                }
            ],
        }
        result = analyze_theme(theme, assess_component)
        self.assertFalse(result["structureBlockers"])

        def pending(domain, kind, settings):
            if kind == "native-inline-nav-panel":
                return assess_component(domain, "source-template-portability", settings)
            return assess_component(domain, kind, settings)

        result = analyze_theme(theme, pending)
        self.assertFalse(result["candidate"])
        self.assertEqual(result["structureBlockers"][0]["sourceField"], "menu[5]._menu_item_block")
        doc["selection"] = "inventory"
        theme["documents"].insert(
            0, {"key": "home", "role": "home", "scope": "home", "selection": "selected", "nodes": []}
        )
        self.assertFalse(analyze_theme(theme, pending)["blockers"])
