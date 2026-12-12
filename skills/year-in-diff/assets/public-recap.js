"use strict";
(() => {
  const shell = document.querySelector(".web-demo");
  const form = $("public-form");
  const input = $("github-username");
  const player = $("deck-player");
  const formStatus = $("public-status");
  const shareInput = $("public-link");
  const defaultTitle = document.title;
  const sessionCards = new Map();
  const apiRoot = "https://api.github.com";
  let pending = null;

  function githubLogin(value) {
    const login = value.trim().replace(/^@/, "");
    return /^(?!.*--)[a-z\d](?:[a-z\d-]{0,37}[a-z\d])?$/i.test(login) ? login : "";
  }

  function cardURL(login, year) {
    const url = new URL(location.href);
    url.search = "";
    url.hash = "";
    if (login) {
      url.searchParams.set("u", login.toLowerCase());
      url.searchParams.set("y", String(year));
    }
    return url;
  }

  async function github(path, signal) {
    const response = await fetch(apiRoot + path, {
      signal, credentials: "omit", referrerPolicy: "no-referrer",
      headers: { Accept: "application/vnd.github+json" }
    });
    if (response.status === 404 && path.startsWith("/users/")) {
      throw new Error("GitHub couldn’t find that profile. Check the username and try again.");
    }
    if (response.status === 403 || response.status === 429) {
      throw new Error("GitHub is limiting public requests. Wait a little and try again.");
    }
    if (!response.ok) throw new Error("GitHub didn’t return public activity. Try again in a moment.");
    return response.json();
  }

  function search(kind, query, perPage, signal) {
    const params = new URLSearchParams({q: query, per_page: String(perPage)});
    return github(`/search/${kind}?${params}`, signal);
  }

  function searchTotal(result) {
    if (!result || !Array.isArray(result.items) || !Number.isSafeInteger(result.total_count) ||
        result.total_count < 0 || result.total_count < result.items.length) return null;
    if (result.incomplete_results) return result.items.length ? `≥${decimal.format(result.items.length)}` : null;
    return result.total_count;
  }

  function outsideRepositories(pulls, login) {
    const repos = new Set();
    if (!Array.isArray(pulls?.items)) return repos;
    for (const item of pulls.items) {
      const match = /^https:\/\/api\.github\.com\/repos\/([a-z0-9-]+)\/([a-z0-9_.-]+)$/i.exec(item?.repository_url);
      if (match && match[1].toLowerCase() !== login.toLowerCase()) repos.add(`${match[1]}/${match[2]}`.toLowerCase());
    }
    return repos;
  }

  async function loadPublicCard(login, year, signal) {
    const profile = await github(`/users/${encodeURIComponent(login)}`, signal);
    const canonical = typeof profile?.login === "string" ? githubLogin(profile.login) : "";
    if (!canonical || profile.type === "Organization") {
      throw new Error("Enter a personal GitHub username to make a card.");
    }
    const period = `${year}-01-01..${year}-12-31`;
    const [prs, merged] = await Promise.allSettled([
      search("issues", `is:pr author:${canonical} created:${period}`, 30, signal),
      search("issues", `is:pr is:merged author:${canonical} merged:${period}`, 1, signal)
    ]);
    const pullCount = searchTotal(prs.value);
    const mergedCount = searchTotal(merged.value);
    if (pullCount === null && mergedCount === null) {
      const rejection = [prs, merged].find(result => result.status === "rejected");
      throw rejection?.reason ?? new Error("GitHub didn’t return enough public activity. Try again in a moment.");
    }
    const outside = outsideRepositories(prs.value, canonical);
    const items = [];
    if (pullCount !== null) items.push(["Public PRs opened", pullCount]);
    if (mergedCount !== null) items.push(["Public PRs merged", mergedCount]);
    if (outside.size) {
      const complete = pullCount === prs.value.items.length;
      items.push(["Other owners’ repos", complete ? outside.size : `≥${decimal.format(outside.size)}`]);
    }
    if (pullCount === 0 && mergedCount !== null && mergedCount !== 0) {
      [items[0], items[1]] = [items[1], items[0]];
    }

    const partial = pullCount === null || mergedCount === null ||
      Boolean(prs.value?.incomplete_results || merged.value?.incomplete_results);
    return {
      login: canonical, year, partial,
      card: {
        id: "public", layout: "share", items,
        title: outside.size ? "Beyond your own repos" :
          partial || items.some(([, value]) => value !== 0) ? `${year} in diff` : "A quiet year for public PRs",
        unit: partial ? "Available public GitHub results" : "Public activity found by GitHub search",
        theme: outside.size ? 2 : 0, motif: outside.size ? 5 : 0
      }
    };
  }

  function setBusy(busy, shared) {
    form.setAttribute("aria-busy", String(busy));
    player.setAttribute("aria-busy", String(busy));
    shell.classList.toggle("loading-shared", busy && shared);
    $("create-card").textContent = busy ? "Looking up…" : "Make my card";
  }

  function showLookup() {
    pending?.abort();
    pending = null;
    setBusy(false, false);
    shell.classList.remove("showing-public");
    $("public-entry").hidden = false;
    $("public-result-intro").hidden = true;
    $("public-actions").hidden = true;
    shareInput.hidden = true;
    document.title = defaultTitle;
    $("source").textContent = "Sample data";
    formStatus.textContent = "";
    if (publicRecap) {
      publicRecap = null;
      answers.clear();
      setStory(highlights, 0);
    }
  }

  function showPublic(rec, focus) {
    publicRecap = rec;
    shell.classList.add("showing-public");
    $("public-entry").hidden = true;
    $("public-result-intro").hidden = false;
    $("public-actions").hidden = false;
    shareInput.hidden = true;
    shareInput.value = cardURL(rec.login, rec.year).href;
    $("source").textContent = "Public GitHub";
    document.title = `@${rec.login} · ${rec.year} · Year-End Diff`;
    $("public-details").textContent = rec.partial
      ? "GitHub returned partial public results. Some activity may be missing."
      : `@${rec.login} · ${rec.year} public GitHub activity. This link refreshes from GitHub when opened.`;
    setStory([rec.card], 0);
    if (focus) player.focus();
  }

  async function openPublic(login, year, shared) {
    pending?.abort();
    const controller = new AbortController();
    pending = controller;
    const key = `${login.toLowerCase()}:${year}`;
    const timeout = setTimeout(() => controller.abort(), 12000);
    input.removeAttribute("aria-invalid");
    formStatus.textContent = `Looking up @${login} on GitHub…`;
    setBusy(true, shared);
    try {
      const cached = sessionCards.get(key);
      const rec = cached && cached.until > Date.now() ? cached.rec : await loadPublicCard(login, year, controller.signal);
      if (pending !== controller) return;
      if (!rec.partial && (!cached || cached.until <= Date.now())) {
        if (sessionCards.size >= 10) sessionCards.delete(sessionCards.keys().next().value);
        sessionCards.set(key, {rec, until: Date.now() + 5 * 60 * 1000});
      }
      const url = cardURL(rec.login, rec.year);
      if (location.protocol !== "file:" && url.href !== location.href) {
        if (shared) history.replaceState(null, "", url);
        else history.pushState(null, "", url);
      }
      showPublic(rec, !shared);
    } catch (error) {
      if (pending !== controller) return;
      formStatus.textContent = controller.signal.aborted ? "GitHub took too long to reply. Try again." :
        error instanceof TypeError || error instanceof SyntaxError
          ? "Couldn’t reach GitHub. Check your connection and try again."
          : error.message;
    } finally {
      clearTimeout(timeout);
      if (pending === controller) {
        pending = null;
        setBusy(false, false);
      }
    }
  }

  form.addEventListener("submit", event => {
    event.preventDefault();
    const login = githubLogin(input.value);
    if (!login) {
      formStatus.textContent = "Enter a GitHub username, such as octocat.";
      input.setAttribute("aria-invalid", "true");
      input.focus();
      return;
    }
    openPublic(login, deck.year, false);
  });

  $("make-yours").addEventListener("click", () => {
    if (location.protocol !== "file:") history.pushState(null, "", cardURL());
    showLookup();
    input.value = "";
    input.focus();
  });

  $("share-public").addEventListener("click", async () => {
    if (location.protocol === "file:") {
      $("status").textContent = "Open the hosted page to share a link, or download the PNG here.";
      return;
    }
    const url = shareInput.value;
    try {
      if (navigator.share && navigator.canShare?.({url})) {
        await navigator.share({url, title: document.title});
      } else {
        await navigator.clipboard.writeText(url);
        $("status").textContent = "Link copied.";
      }
    } catch (error) {
      if (error.name === "AbortError") return;
      shareInput.hidden = false;
      shareInput.focus();
      shareInput.select();
      $("status").textContent = "Copy the selected link to share the card.";
    }
  });

  function openFromURL() {
    showLookup();
    const params = new URLSearchParams(location.search);
    const raw = params.get("u");
    input.value = raw?.slice(0, 40) ?? "";
    if (raw === null) return;
    const login = githubLogin(raw);
    const rawYear = params.get("y") ?? String(deck.year);
    const year = /^\d{4}$/.test(rawYear) ? Number(rawYear) : 0;
    if (!login || year < 2009 || year > Math.max(deck.year, new Date().getUTCFullYear())) {
      formStatus.textContent = "This card link is incomplete. Enter a GitHub username to make a new one.";
      return;
    }
    openPublic(login, year, true);
  }

  form.hidden = false;
  window.addEventListener("popstate", openFromURL);
  openFromURL();
})();
