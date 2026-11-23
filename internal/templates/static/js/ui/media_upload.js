// 媒体上传页：选择 / 拖拽文件 → 逐个调用 /api/media/upload → 显示逐条回执。
// 依赖 media-lib.js（window.MediaLib）提供的 CSRF 头与分类接口。
(function () {
    "use strict";
    var M = window.MediaLib;
    if (!M) return;

    function byId(id) { return document.getElementById(id); }

    function renderCategories(select, tree) {
        if (!select) return;
        select.innerHTML = "";
        var root = document.createElement("option");
        root.value = "0";
        root.textContent = "未分类";
        select.appendChild(root);
        (function fill(nodes, depth) {
            (nodes || []).forEach(function (n) {
                var o = document.createElement("option");
                o.value = String(n.id);
                o.textContent = (depth ? "　".repeat(depth) : "") + (n.category_name || n.name || "");
                select.appendChild(o);
                fill(n.children || [], depth + 1);
            });
        })(tree || [], 0);
    }

    async function uploadFiles(files, categoryID) {
        var list = byId("ml-upload-list");
        for (var file of Array.from(files || [])) {
            var form = new FormData();
            form.append("file", file);
            if (categoryID) form.append("category_id", String(categoryID));
            var row = document.createElement("div");
            row.setAttribute("role", "status");
            row.textContent = file.name + "：上传中…";
            list.appendChild(row);
            try {
                var r = await fetch("/api/media/upload", { method: "POST", headers: M.apiHeaders({}), body: form });
                var receipt = await r.json();
                if (!r.ok || receipt.code !== 200) throw new Error(receipt.message || "上传未成功");
                var data = receipt.data;
                if (!data || !data.id) throw new Error("未收到附件记录");
                row.textContent = file.name + "：上传完成";
            } catch (err) {
                row.textContent = file.name + "：上传失败：" + err.message;
            }
        }
    }

    function init() {
        var drop = byId("ml-drop");
        var input = byId("ml-file-input");
        var category = byId("ml-upload-category");
        if (!drop || !input) return;
        M.api("category/tree").then(function (tree) {
            renderCategories(category, tree);
        }).catch(function () { renderCategories(category, []); });
        drop.addEventListener("click", function () { input.click(); });
        drop.addEventListener("keydown", function (e) {
            if (e.key === "Enter" || e.key === " " || e.key === "Spacebar") {
                e.preventDefault();
                input.click();
            }
        });
        drop.addEventListener("dragover", function (e) { e.preventDefault(); });
        drop.addEventListener("drop", function (e) {
            e.preventDefault();
            uploadFiles(e.dataTransfer.files, Number(category.value || 0));
        });
        input.addEventListener("change", function () {
            uploadFiles(input.files, Number(category.value || 0));
            input.value = "";
        });
    }

    if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", init);
    else init();
})();
