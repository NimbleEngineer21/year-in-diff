import assert from "node:assert/strict";
import path from "node:path";

const {chromium} = await import(process.env.PLAYWRIGHT_MODULE || "playwright");
const site = path.resolve(process.argv[2] ?? "output/decks/site.html");
const base = "https://year-end-diff.test/project/";
const github = "https://api.github.com";
const ordinaryLink = `${base}?u=octocat&y=2026`;
const duetLink = `${ordinaryLink}&duet=mona`;
const authored = (owner, number, login) => ({
  repository_url: `${github}/repos/${owner}/project`,
  number, user: {login}, created_at: "2026-10-10T22:00:00Z"
});
const review = (login, {type = "User", state = "APPROVED", date = "2026-10-11T13:00:00Z"} = {}) => ({
  user: {login, type}, submitted_at: date, state
});
const searchResult = items => ({total_count: items.length, incomplete_results: false, items});

const browser = await chromium.launch({headless: true});
const faults = [];
try {
  async function open(url, {pause, resume, resumed, limited = false} = {}) {
    const page = await browser.newPage();
    const evidenceCalls = [];
    page.on("pageerror", error => faults.push(error.message));
    await page.addInitScript(() => {
      Object.defineProperty(navigator, "clipboard", {
        value: {writeText: async value => { window.duetLinkCopied = value; }}
      });
    });
    await page.route(`${base}**`, route => route.fulfill({path: site, contentType: "text/html"}));
    await page.route(`${github}/**`, async route => {
      const request = route.request();
      assert.equal(request.headers().authorization, undefined);
      const apiURL = new URL(request.url());
      const location = apiURL.pathname;
      if (location === "/users/octocat" || location === "/users/lin") {
        return route.fulfill({json: {login: location.split("/").at(-1), type: "User", public_repos: 4}});
      }
      if (location === "/search/issues") {
        const query = apiURL.searchParams.get("q");
        if (query.includes("reviewed-by:")) {
          evidenceCalls.push(query);
          if (pause && query.includes("author:mona")) {
            pause();
            await resume;
            try {
              await route.fulfill({json: searchResult([authored("team", 3, "mona")])});
            } catch {
              // Leaving the old recap may have aborted this request.
            } finally {
              resumed();
            }
            return;
          }
          if (query.includes("author:octocat")) {
            assert.match(query, /reviewed-by:mona/);
            return route.fulfill({json: searchResult([authored("team", 1, "octocat"), authored("team", 2, "octocat")])});
          }
          assert.match(query, /reviewed-by:octocat/);
          if (query.includes("author:peter")) return route.fulfill({json: searchResult([authored("team", 5, "peter")])});
          assert.match(query, /author:mona/);
          return route.fulfill({json: searchResult([authored("team", 3, "mona"), authored("team", 4, "mona")])});
        }
        if (query.includes("author:lin")) return route.fulfill({json: searchResult([])});
        assert.match(query, /author:octocat/);
        const items = [authored("team", 1, "octocat"), authored("team", 2, "octocat")];
        return route.fulfill({json: searchResult(query.includes("is:merged") ? items.slice(0, 1) : items)});
      }
      const pull = /^\/repos\/team\/project\/pulls\/(\d+)\/reviews$/.exec(location);
      assert.ok(pull, `Unexpected request ${apiURL}`);
      assert.equal(apiURL.searchParams.get("per_page"), "30");
      evidenceCalls.push(location);
      if (limited) return route.fulfill({status: 429, json: {}});
      const reviews = {
        1: [review("mona"), review("Mona"), review("peter"), review("octocat"), review("Robot", {type: "Bot"})],
        2: [review("mona"), review("peter", {date: "2025-12-31T23:30:00Z"})],
        3: [review("Octocat"), review("octocat", {state: "COMMENTED"})],
        4: [review("octocat", {state: "PENDING"}), review("octocat", {date: "2027-01-01T00:00:00Z"})],
        5: [review("SomeoneElse")]
      };
      return route.fulfill({json: reviews[pull[1]]});
    });
    await page.goto(url);
    return {page, evidenceCalls};
  }

  const {page: creator, evidenceCalls} = await open(ordinaryLink);
  await creator.getByRole("button", {name: "Find a review duet"}).waitFor();
  assert.equal(evidenceCalls.length, 0, "Normal recap links only load the base recap");
  await creator.getByRole("button", {name: "Find a review duet"}).click();
  const duet = creator.getByRole("img", {name: /Review Duet/});
  await duet.waitFor();
  const label = await duet.getAttribute("aria-label");
  assert.match(label, /You reviewed @mona 1/);
  assert.match(label, /@mona reviewed yours 2/);
  assert.equal(evidenceCalls.filter(call => call.endsWith("/1/reviews")).length, 1, "Repeated PRs are sampled once");
  assert.ok(evidenceCalls.length <= 10);
  await creator.getByRole("button", {name: "Share link"}).click();
  await creator.waitForFunction(link => window.duetLinkCopied === link, duetLink);
  assert.equal(creator.url(), duetLink);
  await creator.close();

  const {page: recipient, evidenceCalls: receivedCalls} = await open(duetLink);
  await recipient.getByRole("img", {name: /Review Duet/}).waitFor();
  assert.ok(receivedCalls.length <= 10);
  await recipient.getByRole("button", {name: "Next card"}).click();
  await recipient.getByRole("button", {name: "Replay recap"}).waitFor();
  await recipient.close();

  const {page: rateLimited} = await open(ordinaryLink, {limited: true});
  await rateLimited.getByRole("button", {name: "Find a review duet"}).click();
  await rateLimited.getByText("GitHub is limiting public requests.", {exact: false}).waitFor();
  assert.equal(rateLimited.url(), ordinaryLink);
  assert.equal(await rateLimited.getByRole("img", {name: /Review Duet/}).count(), 0);
  assert.equal(await rateLimited.getByRole("button", {name: "Find a review duet"}).isEnabled(), true);
  await rateLimited.close();

  const paused = Promise.withResolvers();
  const resume = Promise.withResolvers();
  const resumed = Promise.withResolvers();
  const {page: switched} = await open(duetLink, {
    pause: paused.resolve, resume: resume.promise, resumed: resumed.resolve
  });
  try {
    await Promise.race([paused.promise, new Promise((_, reject) =>
      setTimeout(() => reject(new Error("The shared duet did not start its optional lookup.")), 10000).unref())]);
    await switched.getByRole("img", {name: /2026 in diff/}).waitFor();
    await switched.getByRole("button", {name: "Make yours"}).click();
    await switched.getByRole("textbox", {name: "GitHub username"}).fill("lin");
    await switched.getByRole("button", {name: "Make my recap"}).click();
    await switched.getByRole("img", {name: /@lin/}).waitFor();
  } finally {
    resume.resolve();
  }
  await resumed.promise;
  assert.equal(await switched.getByRole("img", {name: /Review Duet/}).count(), 0);
  assert.equal(switched.url(), `${base}?u=lin&y=2026`);
  await switched.close();
  assert.deepEqual(faults, []);
  console.log("Review Duet verifies both directions, shares the pair, and preserves the base recap.");
} finally {
  await browser.close();
}
