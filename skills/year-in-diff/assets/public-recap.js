"use strict";
(() => {
  const shell = document.querySelector(".web-demo");
  const form = $("public-form");
  const input = $("github-username");
  const player = $("deck-player");
  const formStatus = $("public-status");
  const shareInput = $("public-link");
  const duetButton = $("public-duet");
  const duetStatus = $("public-duet-status");
  const defaultTitle = document.title;
  const sessionCards = new Map();
  const apiRoot = "https://api.github.com";
  const repoURL = /^https:\/\/api\.github\.com\/repos\/([a-z0-9-]+)\/([a-z0-9_.-]+)$/i;
  const storySampleSize = 50;
  const duetSampleSize = 4;
  const reviewStates = new Set(["APPROVED", "CHANGES_REQUESTED", "COMMENTED", "DISMISSED"]);
  const posthog = deck.posthog;
  const collectAnalytics = posthog && location.protocol === "https:" &&
    navigator.globalPrivacyControl !== true && navigator.doNotTrack !== "1";
  // A random ID lives in memory for this page only, including when a recipient makes a recap.
  const visitID = collectAnalytics ? crypto.randomUUID?.() : null;
  const publicCardIDs = new Set(["opened", "merged", "repos", "months", "comeback", "public-repos", "review-duet", "public"]);
  const seenCards = new Set();
  let landingSeen = false;
  let entry = "";
  let lastEventAt = 0;
  let pending = null;
  let pendingDuet = null;
  let activeDuet = null;
  let requestedDuet = "";

  function capture(event, properties = {}) {
    if (!visitID) return;
    lastEventAt = Math.max(Date.now(), lastEventAt + 1);
    // Send only explicitly supplied product fields. The capture API needs no browser SDK.
    void fetch(`https://${posthog.region}.i.posthog.com/i/v0/e/`, {
      method: "POST", credentials: "omit", referrerPolicy: "no-referrer", redirect: "error", keepalive: true,
      headers: {"Content-Type": "application/json"},
      body: JSON.stringify({
        api_key: posthog.token, event, distinct_id: visitID, timestamp: new Date(lastEventAt).toISOString(),
        properties: {$process_person_profile: false, $geoip_disable: true, ...properties}
      })
    }).catch(() => {});
  }

  function trackLanding() {
    if (landingSeen) return;
    landingSeen = true;
    capture("recap landing viewed");
  }

  if (visitID) {
    onPublicCard = (card, position, totalCards) => {
      if (!publicCardIDs.has(card) || seenCards.has(card)) return;
      seenCards.add(card);
      capture("recap card viewed", {entry, card, position, total_cards: totalCards});
    };
  }

  function githubLogin(value) {
    const login = value.trim().replace(/^@/, "");
    return /^(?!.*--)[a-z\d](?:[a-z\d-]{0,37}[a-z\d])?$/i.test(login) ? login : "";
  }

  function cardURL(login, year, partner) {
    const url = new URL(location.href);
    url.search = "";
    url.hash = "";
    if (login) {
      url.searchParams.set("u", login.toLowerCase());
      url.searchParams.set("y", String(year));
      if (partner) url.searchParams.set("duet", partner.toLowerCase());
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
      const match = repoURL.exec(item?.repository_url);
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

  function reviewPaths(items, author, limit) {
    const paths = new Set();
    for (const item of items) {
      const repo = repoURL.exec(item?.repository_url);
      if (!repo || repo[2] === "." || repo[2] === ".." || typeof item?.user?.login !== "string" ||
          item.user.login.toLowerCase() !== author.toLowerCase() ||
          !Number.isSafeInteger(item.number) || item.number < 1) continue;
      paths.add(`/repos/${repo[1]}/${repo[2]}/pulls/${item.number}/reviews?per_page=30`);
      if (paths.size >= limit) break;
    }
    return [...paths];
  }

  async function reviewCounts(paths, year, signal) {
    const results = await Promise.allSettled(paths.map(path => github(path, signal)));
    signal.throwIfAborted();
    const counts = new Map();
    const errors = [];
    for (const result of results) {
      if (result.status === "rejected") {
        errors.push(result.reason);
        continue;
      }
      if (!Array.isArray(result.value)) {
        errors.push(new Error("GitHub didn’t return public review records."));
        continue;
      }
      const reviewers = new Map();
      for (const review of result.value) {
        if (review?.user?.type !== "User" || typeof review.user.login !== "string" ||
            !reviewStates.has(review.state) || new Date(review.submitted_at).getUTCFullYear() !== year) continue;
        const login = githubLogin(review.user.login);
        if (login) reviewers.set(login.toLowerCase(), login);
      }
      // Count PRs reviewed by each account, once per PR even after re-review.
      for (const [key, login] of reviewers) {
        counts.set(key, {login, count: (counts.get(key)?.count ?? 0) + 1});
      }
    }
    return {counts, errors};
  }

  async function sampledReviews(author, reviewer, year, limit, signal) {
    const query = `is:pr author:${author} reviewed-by:${reviewer} created:<=${year}-12-31 updated:>=${year}-01-01`;
    const result = await searchPulls(query, limit, signal);
    if (!Array.isArray(result?.items)) throw new Error("GitHub didn’t return public pull requests.");
    const {counts, errors} = await reviewCounts(reviewPaths(result.items, author, limit), year, signal);
    return {count: counts.get(reviewer.toLowerCase())?.count ?? 0, errors};
  }

  async function findReviewDuet(rec, partner, signal) {
    if (partner) {
      const [incoming, outgoing] = await Promise.all([
        sampledReviews(rec.login, partner, rec.year, duetSampleSize, signal),
        sampledReviews(partner, rec.login, rec.year, duetSampleSize, signal)
      ]);
      if (incoming.count && outgoing.count) return {partner, given: outgoing.count, received: incoming.count};
      const error = [...incoming.errors, ...outgoing.errors][0];
      if (error) throw error;
      return null;
    }
    const inbound = await reviewCounts(rec.duetPulls, rec.year, signal);
    inbound.counts.delete(rec.login.toLowerCase());
    const candidates = [...inbound.counts.values()]
      .sort((a, b) => b.count - a.count || a.login.localeCompare(b.login)).slice(0, 2);
    const reciprocal = await Promise.allSettled(candidates.map(async peer => {
      const outbound = await sampledReviews(peer.login, rec.login, rec.year, 2, signal);
      if (!outbound.count && outbound.errors.length) throw outbound.errors[0];
      return outbound.count ? {partner: peer.login, given: outbound.count, received: peer.count} : null;
    }));
    signal.throwIfAborted();
    const matches = reciprocal.flatMap(result => result.status === "fulfilled" && result.value ? [result.value] : []);
    matches.sort((a, b) => Math.min(b.given, b.received) - Math.min(a.given, a.received) ||
      (b.given + b.received) - (a.given + a.received) || a.partner.localeCompare(b.partner));
    if (matches.length) return matches[0];
    const error = reciprocal.find(result => result.status === "rejected")?.reason ?? inbound.errors[0];
    if (error) throw error;
    return null;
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
    const duetItems = [opened.value, merged.value].flatMap(value => Array.isArray(value?.items) ? value.items : []);
    return {
      login: canonical, year, partial,
      cards: makeStory({profile, year, opened: opened.value, pullCount, mergedCount, partial}),
      duetPulls: reviewPaths(duetItems, canonical, duetSampleSize)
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
    pendingDuet?.abort();
    pendingDuet = null;
    activeDuet = null;
    requestedDuet = "";
    duetButton.hidden = true;
    duetButton.disabled = false;
    duetButton.removeAttribute("aria-busy");
    duetButton.textContent = "Find a review duet";
    showDuetStatus("");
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

  function showPublic(rec, shared, partner) {
    publicRecap = rec;
    entry = shared ? "shared" : "created";
    seenCards.clear();
    requestedDuet = partner ?? "";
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
    capture("recap ready", {entry});
    setStory(rec.cards, shared ? rec.cards.length - 1 : 0);
    duetButton.hidden = !rec.duetPulls.length && !partner;
    if (partner) openDuet(partner);
    if (!shared) player.focus();
  }

  function showDuetStatus(message) {
    duetStatus.textContent = message;
  }

  async function openDuet(partner) {
    if (activeDuet) {
      show(cards.indexOf(activeDuet));
      player.focus();
      return;
    }
    if (!publicRecap || pendingDuet) return;
    const rec = publicRecap;
    const current = cards[index];
    const controller = new AbortController();
    const timeout = setTimeout(() => controller.abort(), 10000);
    pendingDuet = controller;
    duetButton.disabled = true;
    duetButton.setAttribute("aria-busy", "true");
    showDuetStatus("Looking for two-way reviews on sampled public PRs…");
    try {
      const result = await findReviewDuet(rec, partner, controller.signal);
      if (pendingDuet !== controller || publicRecap !== rec) return;
      if (!result) {
        showDuetStatus(partner ? `No two-way reviews with @${partner} showed up in the sampled public PRs.` :
          "No two-way reviews showed up in the sampled public PRs.");
        return;
      }
      const teammate = `@${result.partner}`;
      const theme = rec.cards.at(-2)?.theme === 1 ? 2 : 1;
      activeDuet = {
        id: "review-duet", layout: "bars", title: "Review Duet",
        items: [[`You reviewed ${teammate}`, result.given], [`${teammate} reviewed yours`, result.received]],
        unit: "Sampled public PRs with a verified review", theme, motif: 3
      };
      const story = [...rec.cards.slice(0, -1), activeDuet, rec.cards.at(-1)];
      const jump = cards[index] === current;
      setStory(story, jump ? story.length - 2 : story.indexOf(cards[index]));
      if (jump && !partner) player.focus();
      duetButton.textContent = "Show review duet";
      const url = cardURL(rec.login, rec.year, result.partner);
      shareInput.value = url.href;
      if (location.protocol !== "file:") history.replaceState(null, "", url);
      showDuetStatus(jump ? "" : `Review Duet with ${teammate} is ready.`);
    } catch (error) {
      if (pendingDuet !== controller || publicRecap !== rec) return;
      showDuetStatus(controller.signal.aborted ? "GitHub took too long to verify the duet. Try again." :
        error instanceof TypeError || error instanceof SyntaxError
          ? "Couldn’t verify the public reviews. Try again in a moment."
          : error.message);
    } finally {
      clearTimeout(timeout);
      if (pendingDuet === controller) {
        pendingDuet = null;
        duetButton.disabled = false;
        duetButton.removeAttribute("aria-busy");
      }
    }
  }

  async function openPublic(login, year, shared, partner) {
    pending?.abort();
    capture("recap requested", {entry: shared ? "shared" : "created"});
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
      showPublic(rec, shared, partner);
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
    capture("make yours clicked", {entry});
    if (location.protocol !== "file:") history.pushState(null, "", cardURL());
    showLookup();
    trackLanding();
    input.value = "";
    input.focus();
  });

  duetButton.addEventListener("click", () => openDuet(requestedDuet));

  $("share-public").addEventListener("click", async () => {
    if (location.protocol === "file:") {
      $("status").textContent = "Open the hosted page to share a link, or download the PNG here.";
      return;
    }
    capture("share link clicked", {entry});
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
    if (raw === null) return trackLanding();
    const login = githubLogin(raw);
    const partner = githubLogin(params.get("duet") ?? "");
    const rawYear = params.get("y") ?? String(deck.year);
    const year = /^\d{4}$/.test(rawYear) ? Number(rawYear) : 0;
    if (!login || year < 2009 || year > Math.max(deck.year, new Date().getUTCFullYear())) {
      formStatus.textContent = "This card link is incomplete. Enter a GitHub username to make a new one.";
      trackLanding();
      return;
    }
    openPublic(login, year, true, partner.toLowerCase() === login.toLowerCase() ? "" : partner);
  }

  form.hidden = false;
  window.addEventListener("popstate", openFromURL);
  openFromURL();
})();
