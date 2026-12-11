// A form with data-confirm asks first. (An inline onsubmit would be blocked by the page's CSP.)
document.addEventListener("submit", (e) => {
  const q = e.target.dataset && e.target.dataset.confirm;
  if (q && !confirm(q)) e.preventDefault();
});
