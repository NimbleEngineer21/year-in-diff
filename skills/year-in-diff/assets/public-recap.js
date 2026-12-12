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
  const storySampleSize = 50;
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

  function searchPulls(query, perPage, signal) {
    const params = new URLSearchParams({q: query, per_page: String(perPage), sort: "created", order: "desc"});
    return github(`/search/issues?${params}`, signal);
  }

  function searchTotal(result) {
    if (!result || !Array.isArray(result.items) || !Number.isSafeInteger(result.total_count) ||
        result.total_count < 0 || result.total_count < result.items.length) return null;
    if (result.incomplete_results) return result.items.length ? `≥${decimal.format(result.items.length)}` : null;
    return result.total_count;
  }

  function pullHighlights(items, login, year) {
    const repositories = new Map();
    const datesByRepo = new Map();
    const months = Array(12).fill(0);
    let outside = 0;
    let comeback = null;
    for (const item of items) {
      const match = /^https:\/\/api\.github\.com\/repos\/([a-z0-9-]+)\/([a-z0-9_.-]+)$/i.exec(item?.repository_url);
      const opened = new Date(item?.created_at);
      const validDate = opened.getUTCFullYear() === year;
      if (validDate) months[opened.getUTCMonth()]++;
      if (match) {
        const key = `${match[1]}/${match[2]}`.toLowerCase();
        if (!repositories.has(key) && match[1].toLowerCase() !== login.toLowerCase()) outside++;
        const [, count] = repositories.get(key) ?? ["", 0];
        repositories.set(key, [`${match[1]}/${match[2]}`, count + 1]);
        if (validDate) {
          const day = Math.floor(opened.getTime() / 86400000);
          const next = datesByRepo.get(key);
          const gap = next - day;
          if (gap >= 90 && (!comeback || gap > comeback.days)) {
            comeback = {repo: repositories.get(key)[0], days: gap};
          }
          // The search returns newest openings first.
          datesByRepo.set(key, day);
        }
      }
    }
    const ranked = [...repositories.values()].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]));
    return {ranked, outside, months, comeback};
  }

  function makeStory({profile, year, opened, pullCount, mergedCount, partial}) {
    const sample = pullCount === null ? [] : opened?.items ?? [];
    const allOpenings = pullCount === sample.length;
    const {ranked, outside, months, comeback} = pullHighlights(sample, profile.login, year);
    const sampleLabel = allOpenings ? "Public pull requests opened" : `Sample of ${sample.length} recent public PRs`;
    const cards = [];
    const items = [];
    if (pullCount !== null) {
      items.push(["Public PRs opened", pullCount]);
      if (pullCount !== 0) {
        cards.push({id: "opened", layout: "metric", title: "Changes you put forward", value: pullCount,
          unit: "Public PRs you opened this year", theme: 0, motif: 0});
      }
    }
    if (mergedCount !== null) {
      items.push(["Public PRs merged", mergedCount]);
      if (mergedCount !== 0) {
        cards.push({id: "merged", layout: "metric", title: "Across the finish line", value: mergedCount,
          unit: "Your public PRs that merged this year", theme: 5, motif: 7});
      }
    }
    if (ranked.length) {
      cards.push({id: "repos", layout: "bars", title: "Where your work landed", items: ranked.slice(0, 4),
        unit: sampleLabel, theme: 2, motif: 4});
    }
    const validDates = months.reduce((total, count) => total + count, 0);
    if (months.filter(count => count > 0).length > 1) {
      cards.push({id: "months", layout: "hist", title: "The rhythm of your year", bins: months,
        unit: allOpenings && validDates === sample.length ? "Public PR openings by month (UTC)" :
          `Month opened for ${validDates} sampled public PRs (UTC)`, theme: 4, motif: 2});
    }
    if (comeback && !opened.incomplete_results) {
      cards.push({id: "comeback", layout: "metric", title: "Back in the rotation", value: comeback.days,
        unit: `Days between observed public PRs in ${comeback.repo}`, theme: 1, motif: 6});
    }
    if (outside) {
      const allReposKnown = allOpenings && ranked.reduce((total, [, count]) => total + count, 0) === sample.length;
      items.push(["Other owners’ repos", allReposKnown ? outside : `≥${decimal.format(outside)}`]);
    }
    if (!cards.length && Number.isSafeInteger(profile.public_repos) && profile.public_repos >= 0) {
      cards.push({id: "public-repos", layout: "metric", title: "What’s out in the open", value: profile.public_repos,
        unit: "Public repos currently on your GitHub profile", theme: 2, motif: 4});
    }
    cards.push({
      id: "public", layout: "share", items, title: `${year} in diff`, theme: 3, motif: 5,
      unit: partial ? "Available public GitHub results" : "Public activity found by GitHub search"
    });
    return cards;
  }

  async function loadPublicRecap(login, year, signal) {
    const profile = await github(`/users/${encodeURIComponent(login)}`, signal);
    const canonical = typeof profile?.login === "string" ? githubLogin(profile.login) : "";
    if (!canonical || profile.type === "Organization") {
      throw new Error("Enter a personal GitHub username to make a card.");
    }
    const period = `${year}-01-01..${year}-12-31`;
    const [opened, merged] = await Promise.allSettled([
      searchPulls(`is:pr author:${canonical} created:${period}`, storySampleSize, signal),
      searchPulls(`is:pr is:merged author:${canonical} merged:${period}`, 1, signal)
    ]);
    const pullCount = searchTotal(opened.value);
    const mergedCount = searchTotal(merged.value);
    if (pullCount === null && mergedCount === null) {
      const rejection = [opened, merged].find(result => result.status === "rejected");
      throw rejection?.reason ?? new Error("GitHub didn’t return enough public activity. Try again in a moment.");
    }
    const partial = pullCount === null || mergedCount === null ||
      Boolean(opened.value?.incomplete_results || merged.value?.incomplete_results);
    return {
      login: canonical, year, partial,
      cards: makeStory({profile, year, opened: opened.value, pullCount, mergedCount, partial})
    };
  }

  function setBusy(busy, shared) {
    form.setAttribute("aria-busy", String(busy));
    player.setAttribute("aria-busy", String(busy));
    shell.classList.toggle("loading-shared", busy && shared);
    $("create-card").textContent = busy ? "Looking up…" : "Make my recap";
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

  function showPublic(rec, shared) {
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
    setStory(rec.cards, shared ? rec.cards.length - 1 : 0);
    if (!shared) player.focus();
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
      const rec = cached && cached.until > Date.now() ? cached.rec : await loadPublicRecap(login, year, controller.signal);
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
      showPublic(rec, shared);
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
