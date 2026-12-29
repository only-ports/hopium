// Before the first paint, so that the dark theme does not flash.
{
  let own = null;
  try {
    own = localStorage.getItem("theme");
  } catch {}
  document.documentElement.dataset.theme = own ?? (matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light");
}
