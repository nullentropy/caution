(() => {
  "use strict";

  const root = document.documentElement;

  // safari gives each file:// page its own localStorage, so the theme also rides along in links
  const pages = [...document.querySelectorAll("a[href]")].filter((a) => {
    const u = new URL(a.href);
    return !a.getAttribute("href").startsWith("#") && u.protocol === location.protocol &&
      u.host === location.host && u.pathname.endsWith(".html");
  });
  const tag = () => {
    for (const a of pages) {
      const u = new URL(a.href);
      u.searchParams.set("theme", root.dataset.theme);
      a.href = u.href;
    }
  };
  tag();

  const button = document.querySelector(".mode");
  if (button) {
    const show = () => {
      const light = root.dataset.theme === "light";
      button.setAttribute("aria-pressed", String(light));
      button.setAttribute("aria-label", light ? "Dark theme" : "Light theme");
    };
    show();
    button.addEventListener("click", () => {
      const next = root.dataset.theme === "light" ? "dark" : "light";
      root.dataset.theme = next;
      try { localStorage.setItem("theme", next); } catch (e) {}
      show();
      tag();
    });
    matchMedia("(prefers-color-scheme: light)").addEventListener("change", (e) => {
      let saved = null;
      try { saved = localStorage.getItem("theme"); } catch (err) {}
      if (saved === "light" || saved === "dark") return;
      root.dataset.theme = e.matches ? "light" : "dark";
      show();
      tag();
    });
  }

  const links = new Map();
  for (const a of document.querySelectorAll(".side a[href^='#']")) {
    links.set(a.getAttribute("href").slice(1), a);
  }
  if (links.size) {
    const targets = [...links.keys()].map((id) => document.getElementById(id)).filter(Boolean);
    let current = null;
    const mark = () => {
      let pick = targets[0];
      for (const t of targets) {
        if (t.getBoundingClientRect().top < 120) pick = t;
        else break;
      }
      if (innerHeight + scrollY >= document.documentElement.scrollHeight - 2) pick = targets[targets.length - 1];
      if (pick === current) return;
      if (current) links.get(current.id).removeAttribute("aria-current");
      current = pick;
      links.get(current.id).setAttribute("aria-current", "true");
    };
    addEventListener("scroll", mark, { passive: true });
    mark();
  }
})();
