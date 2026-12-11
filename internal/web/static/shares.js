"use strict";

// Fills a recipient datalist from the server as the user types (3+ letters; users or groups depending on the form's type).
document.querySelectorAll("input[data-recipients]").forEach(input => {
  const type = input.form.querySelector("[name=type]");
  let timer = 0;
  input.addEventListener("input", () => {
    clearTimeout(timer);
    timer = setTimeout(async () => {
      if (input.value.trim().length < 3 || type.value === "link") return;
      try {
        const response = await fetch(`${input.dataset.recipients}?type=${encodeURIComponent(type.value)}&q=${encodeURIComponent(input.value.trim())}`, { credentials: "same-origin" });
        if (!response.ok) return;
        input.list.replaceChildren(...(await response.json()).map(name => Object.assign(document.createElement("option"), { value: name })));
      } catch { /* offline: typing still works */ }
    }, 200);
  });
});
