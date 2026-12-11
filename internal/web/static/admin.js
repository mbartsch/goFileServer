// Folder picker for the mount forms: <button data-browse="inputId" data-base="/prefix"> fills that input.
(function () {
  function el(tag, text, cls) {
    var e = document.createElement(tag);
    if (text) e.textContent = text; // folder names come from the disk: never innerHTML
    if (cls) e.className = cls;
    return e;
  }
  function btn(text, cls, fn) {
    var b = el("button", text, cls);
    b.type = "button";
    b.addEventListener("click", fn);
    return b;
  }
  document.querySelectorAll("[data-browse]").forEach(function (open) {
    var input = document.getElementById(open.dataset.browse);
    var box = el("div", "", "picker");
    box.setAttribute("role", "group");
    box.setAttribute("aria-label", "Choose a server folder");
    box.hidden = true;
    open.closest(".form-grid").after(box); // full width under the fields, not inside one narrow column

    function show(path) {
      fetch(open.dataset.base + "/admin/browse?path=" + encodeURIComponent(path), { credentials: "same-origin" })
        .then(function (r) { if (!r.ok) throw new Error(); return r.json(); })
        .then(function (d) {
          box.replaceChildren();
          box.hidden = false;
          var head = el("div", "", "picker-head");
          head.append(el("strong", d.path || "Drives"));
          if (d.path) head.append(btn("Use this folder", "small", function () { input.value = d.path; box.hidden = true; input.focus(); }));
          head.append(btn("Close", "small quiet", function () { box.hidden = true; open.focus(); }));
          box.append(head);
          var list = el("ul", "", "picker-list");
          if (d.path) {
            var up = el("li");
            up.append(btn(".. (up)", "quiet", function () { show(d.parent); }));
            list.append(up);
          }
          d.dirs.forEach(function (f) {
            var li = el("li");
            li.append(btn(f.name, "quiet", function () { show(f.path); }));
            list.append(li);
          });
          if (!d.dirs.length) list.append(el("li", "No sub-folders.", "muted"));
          if (d.truncated) list.append(el("li", "Only the first 1000 folders are shown: type the path instead.", "muted"));
          box.append(list);
          var first = list.querySelector("button");
          if (first) first.focus();
        })
        .catch(function () { box.replaceChildren(el("p", "Could not read that folder.", "muted")); box.hidden = false; });
    }
    open.addEventListener("click", function () { show(input.value.trim()); });
  });
})();
