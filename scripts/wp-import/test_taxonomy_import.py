"""仅使用临时映射文件和本地 HTTP 夹具。"""
import json
import os
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, HTTPServer
from unittest.mock import patch
from urllib.parse import parse_qsl, urlsplit
from uuid import uuid4

import taxonomy_import as importer
from taxonomy_import import C


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def reply(self, body, code=200):
        self.send_response(code)
        self.end_headers()
        self.wfile.write(body if isinstance(body, bytes) else json.dumps(body).encode())

    def do_GET(self):
        url = urlsplit(self.path)
        if url.path == "/admin/dev-login":
            return self.reply(b"")
        if url.path == "/admin/pages":
            return self.reply(b'<meta name="csrf-token" content="' + b'a' * 64 + b'">')
        self.server.reads.append(url.path)
        if self.server.redirect:
            self.send_response(302)
            self.send_header("Location", "/redirected")
            self.end_headers()
            return
        if (self.headers.get("Authorization") != "Bearer test"
                or dict(parse_qsl(url.query)) != {"projectId": "p"}):
            return self.reply({}, 403)
        kind = {"/api/v1/product-" + v: k for k, v in importer.LISTS.items()}[url.path]
        self.reply({"code": 200, "data": self.server.records[kind]})

    def do_POST(self):
        _, _, _, kind, op = self.path.split("/")
        raw = self.rfile.read(int(self.headers["Content-Length"]))
        form = kind == "brand"
        expected = "application/x-www-form-urlencoded" if form else "application/json"
        if (self.headers.get("Content-Type") != expected or self.headers.get("Authorization")
                or self.headers.get("X-CSRF-Token") != "a" * 64):
            return self.reply({}, 400)
        data = dict(parse_qsl(raw.decode())) if form else json.loads(raw)
        rows = self.server.records[kind]
        if op == "update":
            row = next(r for r in rows if r["id"] == data["id"])
            row.update(data)
        else:
            self.server.creates.append(kind)
            data["id"] = str(uuid4())
            if kind == "category" and data.setdefault("parentId", ""):
                rows = next(r for r in rows if r["id"] == data["parentId"]).setdefault("children", [])
            rows.append(data)
        if self.server.lost:
            self.server.lost = False
            return self.reply(b"")
        self.reply({"code": 200, "message": "ok"})


class TaxonomyTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.server = server = HTTPServer(("127.0.0.1", 0), Handler)
        server.records = {kind: [] for kind in importer.LISTS}
        server.creates, server.reads = [], []
        server.lost = server.redirect = False
        threading.Thread(target=server.serve_forever, args=(0.01,), daemon=True).start()
        self.addCleanup(server.server_close)
        self.addCleanup(server.shutdown)
        self.enterContext(patch.dict(os.environ, GOWP_OPENAPI_TOKEN="test"))
        self.enterContext(patch.object(importer, "P", "p"))
        self.enterContext(patch.multiple(C, BASE=f"http://127.0.0.1:{server.server_port}",
                                        MAPDIR=tmp.name, COOKIE=tmp.name + "/cookie", _token=None))
        self.terms = [{"ttid": str(i + 10), "termId": str(i), "taxonomy": tax, "name": name,
                       "slug": name.lower(), "parent": "2" if i == 1 else "0", "description": ""}
                      for i, (tax, name) in enumerate([("product_cat", "Child"), ("product_cat", "Root"),
                                                       ("product_brand", "Brand"), ("product_tag", "Tag")], 1)]
        self.enterContext(patch.object(importer, "build", return_value=self.terms))

    def test_resume_and_update(self):
        self.server.lost = True
        with self.assertRaises(RuntimeError):
            importer.main()
        self.assertEqual(list(C.load_map("terms-pending.json")), ["12"])
        importer.main()
        importer.main()
        self.assertEqual(self.server.creates, ["category", "category", "brand", "tag"])
        mapping = C.load_map("terms.json")
        self.assertEqual(C.load_map("terms-pending.json"), {})
        root = self.server.records["category"][0]
        self.assertEqual(root["children"][0]["parentId"], mapping["12"]["id"])
        self.assertEqual(root["children"][0]["id"], mapping["11"]["id"])
        C.ok("/api/product/category/update", {"projectId": "p", "id": mapping["12"]["id"], "slug": "edited"})
        self.assertEqual(root["slug"], "edited")

    def test_unconfirmed_write_never_reissued(self):
        self.server.lost = True
        with self.assertRaises(RuntimeError):
            importer.main()
        self.server.records["category"].clear()
        with self.assertRaisesRegex(RuntimeError, "人工核实"):
            importer.main()
        self.assertEqual(self.server.creates, ["category"])

    def test_invalid_parent_and_existing_slug_conflict(self):
        self.terms[0]["parent"] = "12"  # 分类法 ID 不能当成 term_id。
        with self.assertRaisesRegex(ValueError, "父级"):
            importer.main()
        self.terms[0]["parent"] = "2"
        self.server.records["category"].append({"projectId": "p", "id": "x", "slug": "root",
                                                "name": "Different", "parentId": ""})
        with self.assertRaisesRegex(RuntimeError, "无法核实"):
            importer.main()
        self.assertEqual(self.server.creates, [])

    def test_reject_wrong_project_and_redirect(self):
        self.server.records["category"].append({"projectId": "other", "id": "x", "slug": "root"})
        with self.assertRaisesRegex(RuntimeError, "工程"):
            importer.main()
        self.server.redirect = True
        with self.assertRaisesRegex(RuntimeError, "302"):
            importer.main()
        self.assertNotIn("/redirected", self.server.reads)
        self.assertEqual(self.server.creates, [])


if __name__ == "__main__":
    unittest.main()
