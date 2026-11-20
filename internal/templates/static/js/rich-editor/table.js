// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function() {
  "use strict";
  var SRE = window.SkyRichEditor = window.SkyRichEditor || {};
  if (SRE.table) {
    return;
  }
  var TRIM_SPACE_RE = /^\s+|\s+$/g;
  function maxColumns(rows) {
    var n = 1;
    for (var i = 0; i < rows.length; i++) {
      if (rows[i].length > n) {
        n = rows[i].length;
      }
    }
    return n;
  }
  function normalize(data) {
    var rows = data && data.rows || [];
    var cols = Math.max(1, Math.min(12, parseInt(String(data && data.cols), 10) || maxColumns(rows)));
    var out = [];
    for (var i = 0; i < rows.length; i++) {
      var row = [];
      for (var j = 0; j < cols; j++) {
        row.push(typeof rows[i][j] === "string" ? rows[i][j] : "");
      }
      out.push(row);
    }
    return {
      type: "table",
      header: !(data && data.header === false),
      rows: out
    };
  }
  function emptyPayload(rows, cols) {
    var data = [];
    for (var i = 0; i < rows; i++) {
      var row = [];
      for (var j = 0; j < cols; j++) {
        row.push("");
      }
      data.push(row);
    }
    return { type: "table", header: true, rows: data };
  }
  function attachmentFor(payload) {
    var Trix = window.Trix;
    if (!Trix) {
      return null;
    }
    return new Trix.Attachment({
      contentType: SRE.MIME.TABLE,
      content: SRE.util.encodePayload(normalize(payload)),
      filename: "表格 " + normalize(payload).rows.length + " × " + maxColumns(normalize(payload).rows)
    });
  }
  function insert(editorController) {
    SRE.dialog.open({
      title: "插入表格",
      fields: [
        { name: "rows", label: "行数（含表头行）", type: "number", value: 3, min: 1, max: 12 },
        { name: "cols", label: "列数", type: "number", value: 3, min: 1, max: 12 }
      ],
      onSubmit: function(values) {
        var att = attachmentFor(emptyPayload(Number(values.rows || 3), Number(values.cols || 3)));
        if (att && editorController) {
          editorController.insertAttachment(att);
        }
      }
    });
  }
  function edit(editorController, range, payload) {
    var data = normalize(payload);
    var lines = [];
    for (var i = 0; i < data.rows.length; i++) {
      lines.push(data.rows[i].join(" | "));
    }
    var headerLine = data.header && data.rows.length ? data.rows[0].join(" | ") : "";
    function apply(rows, header, headerOn) {
      var att = attachmentFor({ type: "table", header: headerOn, rows });
      if (!att || !editorController) {
        return;
      }
      if (range) {
        editorController.setSelectedRange(range);
      }
      editorController.insertAttachment(att);
    }
    SRE.dialog.open({
      title: "编辑表格",
      fields: [
        { name: "header", label: "表头行（单元格用竖线分隔）", type: "text", value: headerLine },
        { name: "body", label: "正文行（每行一条，单元格用竖线分隔）", type: "textarea", rows: 8, value: lines.slice(data.header ? 1 : 0).join("\n") }
      ],
      extra: [
        {
          label: "＋ 列",
          onClick: function() {
            var rows = data.rows.map(function(row) {
              return row.concat([""]);
            });
            apply(rows, true, data.header);
          }
        },
        {
          label: "－ 列",
          onClick: function() {
            var rows = data.rows.map(function(row) {
              return row.length > 1 ? row.slice(0, row.length - 1) : row;
            });
            apply(rows, true, data.header);
          }
        },
        {
          label: "＋ 行",
          onClick: function() {
            var rows = data.rows.concat([data.rows[0].map(function() {
              return "";
            })]);
            apply(rows, true, data.header);
          }
        },
        {
          label: "－ 行",
          onClick: function() {
            var rows = data.rows.length > 1 ? data.rows.slice(0, data.rows.length - 1) : data.rows;
            apply(rows, true, data.header);
          }
        }
      ],
      onSubmit: function(values) {
        var headerOn = String(values.header || "").replace(TRIM_SPACE_RE, "") !== "";
        var headerCells = splitCells(values.header);
        var rows = [];
        if (headerOn) {
          rows.push(headerCells);
        }
        var bodyLines = String(values.body || "").split("\n");
        for (var i2 = 0; i2 < bodyLines.length; i2++) {
          if (!bodyLines[i2].replace(TRIM_SPACE_RE, "")) {
            continue;
          }
          rows.push(splitCells(bodyLines[i2]));
        }
        if (!rows.length) {
          rows.push([""]);
        }
        apply(rows, headerOn, headerOn);
      }
    });
  }
  function splitCells(line) {
    return String(line == null ? "" : line).split("|").map(function(cell) {
      return cell.replace(TRIM_SPACE_RE, "");
    });
  }
  function hydrate(tableEl) {
    var rows = [];
    var header = false;
    var trs = tableEl.querySelectorAll("tr");
    for (var i = 0; i < trs.length; i++) {
      var cells = trs[i].querySelectorAll("th,td");
      if (!cells.length) {
        continue;
      }
      var row = [];
      for (var j = 0; j < cells.length; j++) {
        row.push(String(cells[j].textContent || "").replace(TRIM_SPACE_RE, ""));
      }
      if (!rows.length && trs[i].querySelector("th")) {
        header = true;
      }
      rows.push(row);
    }
    if (!rows.length) {
      return null;
    }
    var figure = document.createElement("figure");
    figure.setAttribute("data-trix-attachment", JSON.stringify({
      contentType: SRE.MIME.TABLE,
      content: SRE.util.encodePayload({ type: "table", header, rows }),
      filename: "表格 " + rows.length + " × " + maxColumns(rows)
    }));
    figure.setAttribute("data-trix-content-type", SRE.MIME.TABLE);
    figure.className = "attachment attachment--preview sre-attachment";
    figure.innerHTML = '<span class="sre-attachment__badge">表格 ' + rows.length + " × " + maxColumns(rows) + "</span>";
    return figure;
  }
  function toDocumentHTML(payload) {
    if (!payload || payload.type !== "table") {
      return null;
    }
    var data = normalize(payload);
    if (!data.rows.length) {
      return null;
    }
    var cols = maxColumns(data.rows);
    var out = ["<table>"];
    var start = 0;
    if (data.header) {
      out.push("<thead><tr>");
      for (var c = 0; c < cols; c++) {
        out.push("<th>" + SRE.util.escapeHTML(data.rows[0][c] || "") + "</th>");
      }
      out.push("</tr></thead>");
      start = 1;
    }
    out.push("<tbody>");
    for (var i = start; i < data.rows.length; i++) {
      out.push("<tr>");
      for (var j = 0; j < cols; j++) {
        out.push("<td>" + SRE.util.escapeHTML(data.rows[i][j] || "") + "</td>");
      }
      out.push("</tr>");
    }
    out.push("</tbody></table>");
    return out.join("");
  }
  SRE.table = {
    mime: SRE.MIME.TABLE,
    insert,
    edit,
    hydrate,
    toDocumentHTML
  };
})();
