// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var CONTINUE_KEY = "aiFabContinue";
  function fabOf(root) {
    return root;
  }
  function panelOf(root) {
    return root.querySelector("[data-ai-fab-panel]");
  }
  function buttonOf(root) {
    return root.querySelector("[data-ai-fab-toggle]");
  }
  function inputOf(root) {
    return root.querySelector("[data-ai-fab-input]");
  }
  function autoGrow(input) {
    if (!input || input.tagName !== "TEXTAREA") {
      return;
    }
    input.style.height = "auto";
    var max = Math.round(global.innerHeight * 0.4);
    input.style.height = Math.min(input.scrollHeight, max) + "px";
  }
  function sendOf(root) {
    return root.querySelector("[data-ai-fab-send]");
  }
  function stopOf(root) {
    return root.querySelector("[data-ai-fab-stop]");
  }
  function stateOf(root) {
    return root.querySelector("[data-ai-fab-state]");
  }
  function attachOf(root) {
    return root.querySelector("[data-ai-fab-attach]");
  }
  function pickOf(root) {
    return root.querySelector("[data-ai-fab-pick]");
  }
  function fileOf(root) {
    return root.querySelector("[data-ai-fab-file]");
  }
  var fabImageFallbackLabel = "图片";
  function imagesOf(root) {
    return root.__fabImages || [];
  }
  function clearImages(root) {
    root.__fabImages = [];
    renderAttach(root);
  }
  function addImageFiles(root, files) {
    if (!files || !files.length) {
      return;
    }
    var list = imagesOf(root).slice();
    var pending = files.length;
    Array.prototype.forEach.call(files, function(file) {
      if (!file || file.type.indexOf("image/") !== 0) {
        pending -= 1;
        return;
      }
      var reader = new FileReader();
      reader.onload = function() {
        list.push({ label: file.name || fabImageFallbackLabel, uri: String(reader.result || "") });
        pending -= 1;
        if (pending <= 0) {
          root.__fabImages = list;
          renderAttach(root);
        }
      };
      reader.onerror = function() {
        pending -= 1;
        if (pending <= 0) {
          root.__fabImages = list;
          renderAttach(root);
        }
      };
      reader.readAsDataURL(file);
    });
  }
  function renderAttach(root) {
    var found = attachOf(root);
    if (!found) {
      return;
    }
    var box = found;
    var list = imagesOf(root);
    box.textContent = "";
    if (!list.length) {
      box.hidden = true;
      return;
    }
    list.forEach(function(item, idx) {
      var chip = document.createElement("span");
      chip.className = "ai-fab-chip";
      var thumb = document.createElement("img");
      thumb.className = "ai-fab-chip-thumb";
      thumb.src = item.uri;
      thumb.alt = item.label;
      chip.appendChild(thumb);
      var name = document.createElement("span");
      name.className = "ai-fab-chip-name";
      name.textContent = item.label;
      chip.appendChild(name);
      var del = document.createElement("button");
      del.type = "button";
      del.className = "ai-fab-chip-del";
      del.setAttribute("aria-label", root.getAttribute("data-image-remove-label") || "");
      del.title = del.getAttribute("aria-label") || "";
      del.textContent = "✕";
      del.addEventListener("click", function() {
        var next = imagesOf(root).slice();
        next.splice(idx, 1);
        root.__fabImages = next;
        renderAttach(root);
      });
      chip.appendChild(del);
      box.appendChild(chip);
    });
    box.hidden = false;
  }
  function csrfToken() {
    var meta = document.querySelector('meta[name="csrf-token"]');
    if (meta && meta.content) {
      return meta.content;
    }
    return "";
  }
  function open(root) {
    var panel = panelOf(root);
    var btn = buttonOf(root);
    if (!panel) {
      return;
    }
    panel.hidden = false;
    if (btn) {
      btn.setAttribute("aria-expanded", "true");
    }
    var input = inputOf(root);
    if (input) {
      input.focus();
    }
  }
  function close(root) {
    var panel = panelOf(root);
    var btn = buttonOf(root);
    if (!panel) {
      return;
    }
    panel.hidden = true;
    if (btn) {
      btn.setAttribute("aria-expanded", "false");
      btn.focus();
    }
  }
  function turnsOf(root) {
    return root.querySelector("[data-ai-fab-turns]");
  }
  function beginTurn(root, userText, imageLabels) {
    var turns = turnsOf(root);
    if (!turns) {
      return null;
    }
    var turn = document.createElement("div");
    turn.className = "ai-turn";
    var q = document.createElement("div");
    q.className = "ai-turn-user";
    q.textContent = userText;
    turn.appendChild(q);
    if (imageLabels && imageLabels.length) {
      turn.appendChild(imageRow(imageLabels));
    }
    var think = document.createElement("details");
    think.className = "ai-fab-think";
    think.hidden = true;
    var summary = document.createElement("summary");
    summary.textContent = root.getAttribute("data-think-label") || "";
    think.appendChild(summary);
    var thinkBody = document.createElement("div");
    thinkBody.className = "ai-fab-think-body";
    think.appendChild(thinkBody);
    turn.appendChild(think);
    var answer = document.createElement("div");
    answer.className = "ai-turn-answer";
    turn.appendChild(answer);
    turns.appendChild(turn);
    setState(root, "");
    return { answer, think, thinkBody };
  }
  function appendTurn(root, userText, answerText, reasoning, imageLabels) {
    var cur = beginTurn(root, userText, imageLabels);
    if (!cur) {
      return null;
    }
    if (reasoning) {
      if (cur.think) {
        cur.think.hidden = false;
      }
      appendText(cur.thinkBody, reasoning);
    }
    if (answerText) {
      appendText(cur.answer, answerText);
    }
    return cur;
  }
  function loadHistory(root) {
    var turns = turnsOf(root);
    if (!turns || root.getAttribute("data-ai-fab-history") === "off") {
      return;
    }
    var url = root.getAttribute("data-ai-fab-history-url") || "/admin/ai/fab/history";
    global.fetch(url, { headers: { "Accept": "application/json" } }).then(function(resp) {
      return resp.ok ? resp.json() : null;
    }).then(function(body) {
      var raw = Array.isArray(body?.data?.items) ? body.data.items : null;
      var items = raw ? raw.map(historyItemOf).filter(notNull) : null;
      if (!items || !items.length) {
        return;
      }
      if (root.hasAttribute("data-ai-fab-dock")) {
        root.setAttribute("data-ai-fab-has-history", "1");
      }
      var pending = null;
      items.forEach(function(it) {
        if (it.role === "user") {
          pending = it.text;
          return;
        }
        if (pending === null) {
          pending = "";
        }
        appendTurn(root, pending, it.text, it.reasoning || "", it.imageLabels || null);
        pending = null;
      });
      if (pending !== null) {
        beginTurn(root, pending, null);
      }
      var scroller = root.querySelector("[data-ai-fab-body]");
      if (scroller) {
        scroller.scrollTop = scroller.scrollHeight;
      }
    }).catch(function() {
    });
  }
  function chipImageIcon() {
    var icon = document.createElement("span");
    icon.className = "ai-fab-chip-icon";
    icon.setAttribute("aria-hidden", "true");
    function paint() {
      if (global.WPIcons && global.WPIcons.names.indexOf("image") >= 0) {
        icon.innerHTML = global.WPIcons.svg("image");
      } else {
        icon.textContent = "图";
      }
    }
    if (global.WPIcons) {
      paint();
    } else if (global.WBUI && global.WBUI.ensureIcons) {
      global.WBUI.ensureIcons().then(paint, paint);
    } else {
      paint();
    }
    return icon;
  }
  function imageRow(labels) {
    var row = document.createElement("div");
    row.className = "ai-turn-images";
    labels.forEach(function(label) {
      var chip = document.createElement("span");
      chip.className = "ai-fab-chip ai-fab-chip-plain";
      chip.appendChild(chipImageIcon());
      var name = document.createElement("span");
      name.className = "ai-fab-chip-name";
      name.textContent = label;
      chip.appendChild(name);
      row.appendChild(chip);
    });
    return row;
  }
  function setState(root, text) {
    var state = stateOf(root);
    if (!state) {
      return;
    }
    state.textContent = text || "";
    state.hidden = !text;
  }
  function setBusy(root, busy) {
    var send = sendOf(root);
    var stop = stopOf(root);
    var input = inputOf(root);
    if (send) {
      send.disabled = busy;
    }
    if (stop) {
      stop.hidden = !busy;
    }
    if (input) {
      input.disabled = busy;
    }
  }
  function appendText(el, text) {
    if (!el || !text) {
      return;
    }
    el.appendChild(document.createTextNode(text));
    var scroller = el.closest("[data-ai-fab-body], .ai-fab-panel");
    if (scroller) {
      scroller.scrollTop = scroller.scrollHeight;
    }
  }
  function strOf(value) {
    return typeof value === "string" ? value : "";
  }
  function chunkOf(value) {
    if (!value || typeof value !== "object") {
      return null;
    }
    var record = value;
    return {
      kind: strOf(record["kind"]),
      text: strOf(record["text"]),
      answer: strOf(record["answer"]),
      note: strOf(record["note"])
    };
  }
  function notNull(value) {
    return value !== null;
  }
  function historyItemOf(value) {
    if (!value || typeof value !== "object") {
      return null;
    }
    var record = value;
    var labels = record["imageLabels"];
    return {
      role: strOf(record["role"]),
      text: strOf(record["text"]),
      reasoning: strOf(record["reasoning"]),
      imageLabels: Array.isArray(labels) ? labels.map(strOf) : void 0
    };
  }
  function handleChunk(root, chunk, cur) {
    var answer = cur.answer;
    switch (chunk.kind) {
      case "reasoning":
        if (cur.think) {
          cur.think.hidden = false;
        }
        appendText(cur.thinkBody, chunk.text);
        break;
      case "text":
        setState(root, "");
        appendText(answer, chunk.text);
        break;
      case "tool":
        setState(root, chunk.text);
        break;
      case "error":
        setState(root, "");
        if (answer) {
          var p = document.createElement("p");
          p.className = "ai-fab-error";
          p.setAttribute("role", "alert");
          p.textContent = chunk.text;
          answer.appendChild(p);
        }
        break;
      case "done":
        setState(root, "");
        if (answer && typeof chunk.answer === "string" && chunk.answer !== "") {
          answer.textContent = chunk.answer;
        }
        if (chunk.note && answer) {
          var note = document.createElement("p");
          note.className = "ai-fab-note";
          note.textContent = chunk.note;
          answer.appendChild(note);
        }
        break;
    }
  }
  function readStream(root, reader, done, cur) {
    var buffer = "";
    var decoder = new TextDecoder("utf-8");
    function pump() {
      return reader.read().then(function(result) {
        if (result.done) {
          done();
          return;
        }
        buffer += decoder.decode(result.value, { stream: true });
        var idx;
        while ((idx = buffer.indexOf("\n\n")) >= 0) {
          var block = buffer.slice(0, idx);
          buffer = buffer.slice(idx + 2);
          var payload = "";
          block.split("\n").forEach(function(line) {
            line = line.replace(/\r$/, "");
            if (line.indexOf("data:") === 0) {
              payload += line.slice(5).replace(/^ /, "");
            }
          });
          if (!payload) {
            continue;
          }
          try {
            var chunk = chunkOf(JSON.parse(payload));
            if (chunk) {
              handleChunk(root, chunk, cur);
            }
          } catch (e) {
          }
        }
        return pump();
      });
    }
    return pump();
  }
  function ask(root) {
    var found = inputOf(root);
    if (!found) {
      return;
    }
    var input = found;
    var text = input.value.trim();
    if (!text) {
      return;
    }
    var draft = text;
    var pendingImages = imagesOf(root);
    var imageLabels = pendingImages.map(function(it) {
      return it.label;
    });
    var cur = beginTurn(root, draft, imageLabels);
    if (!cur) {
      return;
    }
    var turn = cur;
    if (root.hasAttribute("data-ai-fab-dock")) {
      root.classList.add("is-asking");
      try {
        global.sessionStorage.setItem(CONTINUE_KEY, "1");
      } catch (e) {
      }
    }
    setState(root, root.getAttribute("data-thinking-label") || "");
    setBusy(root, true);
    input.value = "";
    autoGrow(input);
    var controller = new AbortController();
    root.__fabAbort = controller;
    var params = new URLSearchParams();
    params.set("input", draft);
    params.set("ctxPath", location.pathname);
    params.set("ctxQuery", location.search);
    params.set("ctxTitle", document.title);
    if (pendingImages.length) {
      params.set("images", JSON.stringify(pendingImages.map(function(it) {
        return it.uri;
      })));
      params.set("imageLabels", JSON.stringify(imageLabels));
    }
    function finish() {
      root.__fabAbort = null;
      setBusy(root, false);
      setState(root, "");
      clearImages(root);
      input.focus();
    }
    function fail(msg) {
      var answer = turn.answer;
      if (answer) {
        var p = document.createElement("p");
        p.className = "ai-fab-error";
        p.setAttribute("role", "alert");
        p.textContent = msg;
        answer.appendChild(p);
      }
      if (!input.value) {
        input.value = draft;
        autoGrow(input);
      }
    }
    global.fetch("/admin/ai/ask/stream", {
      method: "POST",
      headers: {
        "Content-Type": "application/x-www-form-urlencoded",
        "X-CSRF-Token": csrfToken()
      },
      body: params.toString(),
      signal: controller.signal
    }).then(function(resp) {
      if (!resp.ok || !resp.body) {
        throw new Error("bad status");
      }
      return readStream(root, resp.body.getReader(), finish, turn);
    }).catch(function(err) {
      if (err instanceof Error && err.name === "AbortError") {
        finish();
        return;
      }
      fail(root.getAttribute("data-error-label") || "请求失败");
      finish();
    });
  }
  var WBUI = global.WBUI || (global.WBUI = {});
  WBUI.register(function(scope) {
    var roots = (scope || global.document).querySelectorAll("[data-ai-fab]");
    Array.prototype.forEach.call(roots, function(root) {
      if (root.getAttribute("data-ai-fab-ready") === "1") {
        return;
      }
      root.setAttribute("data-ai-fab-ready", "1");
      if ((scope || global.document).querySelector("[data-ai-fab-dock]") && !root.hasAttribute("data-ai-fab-dock")) {
        root.hidden = true;
        return;
      }
      var continued = false;
      try {
        continued = global.sessionStorage.getItem(CONTINUE_KEY) === "1";
        if (continued) {
          global.sessionStorage.removeItem(CONTINUE_KEY);
        }
      } catch (e) {
      }
      loadHistory(root);
      if (continued && !root.hasAttribute("data-ai-fab-dock")) {
        open(root);
      }
      var btn = buttonOf(root);
      if (btn) {
        btn.addEventListener("click", function() {
          var panel = panelOf(root);
          if (panel && panel.hidden) {
            open(root);
          } else {
            close(root);
          }
        });
      }
      var resume = root.querySelector("[data-ai-fab-resume]");
      if (resume) {
        resume.addEventListener("click", function() {
          root.classList.add("is-asking");
          var scroller = root.querySelector("[data-ai-fab-body]");
          if (scroller) {
            scroller.scrollTop = scroller.scrollHeight;
          }
        });
      }
      var dismiss = root.querySelector("[data-ai-fab-dismiss]");
      if (dismiss) {
        dismiss.addEventListener("click", function() {
          var turns = turnsOf(root);
          if (turns) {
            turns.innerHTML = "";
          }
          root.classList.remove("is-asking");
          var input2 = inputOf(root);
          if (input2) {
            input2.focus();
          }
        });
      }
      var closer = root.querySelector("[data-ai-fab-close]");
      if (closer) {
        closer.addEventListener("click", function() {
          close(root);
        });
      }
      var send = sendOf(root);
      if (send) {
        send.addEventListener("click", function(e) {
          e.preventDefault();
          ask(root);
        });
      }
      var stop = stopOf(root);
      if (stop) {
        stop.addEventListener("click", function(e) {
          e.preventDefault();
          if (root.__fabAbort) {
            root.__fabAbort.abort();
          }
        });
      }
      var pick = pickOf(root);
      var file = fileOf(root);
      if (pick && file) {
        var fileInput = file;
        pick.addEventListener("click", function(e) {
          e.preventDefault();
          fileInput.click();
        });
        fileInput.addEventListener("change", function() {
          addImageFiles(root, fileInput.files);
          fileInput.value = "";
        });
      }
      var input = inputOf(root);
      if (input) {
        input.addEventListener("paste", function(e) {
          var dt = e.clipboardData;
          if (!dt || !dt.files || !dt.files.length) {
            return;
          }
          var picked = [];
          Array.prototype.forEach.call(dt.files, function(f) {
            if (f && f.type && f.type.indexOf("image/") === 0) {
              picked.push(f);
            }
          });
          if (picked.length) {
            addImageFiles(root, picked);
          }
        });
        input.addEventListener("keydown", function(e) {
          if (e.key !== "Enter" || e.shiftKey || e.isComposing || e.keyCode === 229) {
            return;
          }
          e.preventDefault();
          ask(root);
        });
        input.addEventListener("input", function() {
          autoGrow(input);
        });
        autoGrow(input);
      }
      Array.prototype.forEach.call(root.querySelectorAll("[data-ai-fab-chip]"), function(chip) {
        chip.addEventListener("click", function() {
          var input2 = inputOf(root);
          if (!input2) {
            return;
          }
          input2.value = (chip.textContent || "").trim();
          autoGrow(input2);
          input2.focus();
        });
      });
      root.addEventListener("keydown", function(e) {
        if (e.key === "Escape") {
          close(root);
        }
      });
    });
  });
})(window);
