"use strict";

// Shows the unread-notification count next to the Notifications link.
const link = document.querySelector("#notif-link");
if (link) {
  fetch(link.dataset.countUrl, { credentials: "same-origin" })
    .then(response => (response.ok ? response.json() : null))
    .then(data => {
      if (data && data.n > 0) {
        const badge = document.querySelector("#notif-badge");
        badge.textContent = ` (${data.n})`;
        badge.hidden = false;
      }
    })
    .catch(() => {});
}
