import assert from "node:assert/strict";
import { mkdir, readFile } from "node:fs/promises";
import path from "node:path";
import { pathToFileURL } from "node:url";

const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || "playwright");
const folder = path.resolve(process.argv[2]);
const imageFolder = process.argv[3] ? path.resolve(process.argv[3]) : null;
if (imageFolder) await mkdir(imageFolder, { recursive: true });
const browser = await chromium.launch({ headless: true });
try {
  const faults = [];
  const freshPage = async () => {
    const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
    page.on("pageerror", error => faults.push(error.message));
    return page;
  };
  for (const name of ["demo", "catalog", "edge", "long", "xss"]) {
    const unexpectedRequests = [];
    const openFixture = async (startAt = 0) => {
      const page = await freshPage();
      page.on("request", request => {
        if (/^https?:/.test(request.url())) unexpectedRequests.push(request.url());
      });
      await page.goto(pathToFileURL(path.join(folder, name + ".html")).href);
      for (let i = 0; i < startAt; i += 1) await page.keyboard.press("ArrowRight");
      return page;
    };
    let page = await openFixture();
    assert.equal(await page.locator('#stage svg').count(), 1);
    const total = Number(await page.locator("#counter").getAttribute("data-total"));
    assert.ok(total > 0);
    if (name === "demo") assert.ok(total >= 12 && total <= 18);
    const motifs = new Set();
    let lastTheme = null;
    for (let index = 0; index < total; index += 1) {
      // Keep long fixtures from reaching the browser's repeated-download limit.
      if (index > 0 && index % 8 === 0) {
        assert.equal(await page.evaluate(() => window.fixtureExecuted), undefined);
        await page.close();
        page = await openFixture(index);
      }
      const details = await page.locator("#stage svg").evaluate(svg => ({
        motif: svg.dataset.motif,
        theme: svg.dataset.theme,
        invalid: [...svg.querySelectorAll("*")].flatMap(node => [...node.attributes])
          .some(attr => /(?:NaN|undefined|Infinity)/.test(attr.value)),
        overflows: [...svg.querySelectorAll("text[data-max-width]")].filter(node => {
          const { x, y, width, height } = node.getBBox();
          const left = Number(node.dataset.minX);
          const right = left + Number(node.dataset.maxWidth);
          return x < left - 2 || x + width > right + 2 || y < 0 || y + height > 1350;
        }).map(node => node.textContent)
      }));
      assert.ok(!details.invalid, `Invalid SVG in ${name}/${index}`);
      assert.deepEqual(details.overflows, [], `Text overflow in ${name}/${index}`);
      assert.ok(!motifs.has(details.motif), `Repeated motif in ${name}`);
      motifs.add(details.motif);
      assert.notEqual(details.theme, lastTheme);
      lastTheme = details.theme;
      const waiting = page.waitForEvent("download");
      await page.getByRole("button", { name: "Download PNG" }).click();
      const download = await waiting.catch(async error => {
        const status = await page.locator("#status").textContent();
        throw new Error(`Download did not complete for ${name}/${index}. ${status}`, { cause: error });
      });
      assert.equal(await download.failure(), null);
      const png = await readFile(await download.path());
      assert.ok(png.length >= 5000, `PNG too small in ${name}/${index}`);
      assert.equal(png.subarray(1, 4).toString(), "PNG");
      assert.equal(png.readUInt32BE(16), 1080);
      assert.equal(png.readUInt32BE(20), 1350);
      if (name === "demo" && imageFolder) {
        await download.saveAs(path.join(imageFolder, String(index).padStart(2, "0") + ".png"));
      }
      if (index + 1 !== total) await page.keyboard.press("ArrowRight");
    }
    assert.equal(await page.evaluate(() => window.fixtureExecuted), undefined);
    assert.deepEqual(unexpectedRequests, []);
    await page.close();
  }
  const page = await freshPage();
  await page.goto(pathToFileURL(path.join(folder, "demo.html")).href);
  const stage = page.locator("#stage");
  const cover = await stage.boundingBox();
  assert.ok(await page.getByText("Use ← and → to move.", { exact: true }).isVisible());
  assert.equal(await page.getByRole("button", { name: "Previous card" }).getAttribute("aria-keyshortcuts"), "ArrowLeft");
  assert.equal(await page.getByRole("button", { name: "Next card" }).getAttribute("aria-keyshortcuts"), "ArrowRight");
  await stage.click({ position: { x: cover.width * .30, y: cover.height * .5 } });
  assert.match(await page.locator("#counter").textContent(), /^2 \/ /);
  assert.equal(await page.locator("#progress .seen").count(), 1);
  await stage.click({ position: { x: cover.width * .2, y: cover.height * .5 } });
  assert.match(await page.locator("#counter").textContent(), /^1 \/ /);

  const quiz = page.getByRole("group", { name: "Quiz answers" });
  while (!(await quiz.isVisible()) && !(await page.getByRole("button", { name: "Next card" }).isDisabled())) {
    await page.getByRole("button", { name: "Next card" }).click();
  }
  assert.ok(await quiz.isVisible());
  await page.setViewportSize({ width: 390, height: 844 });
  const cardBox = await stage.boundingBox();
  const quizBox = await quiz.boundingBox();
  assert.ok(quizBox.x >= cardBox.x && quizBox.y >= cardBox.y);
  assert.ok(quizBox.x + quizBox.width <= cardBox.x + cardBox.width &&
    quizBox.y + quizBox.height <= cardBox.y + cardBox.height, "Quiz choices should fit inside the mobile card");
  await page.clock.install();
  await page.getByRole("button", { name: "Autoplay" }).click();
  await page.clock.fastForward(18000);
  assert.ok(await quiz.isVisible(), "Autoplay should wait on an unanswered quiz");
  const quizCard = await page.locator("#deck-data").evaluate(node =>
    JSON.parse(node.textContent).cards.find(card => card.layout === "quiz"));
  await quiz.getByRole("button").nth((quizCard.answer + 1) % quizCard.options.length).focus();
  await page.keyboard.press("Enter");
  assert.equal(await page.locator("#status").textContent(), `The answer is ${quizCard.options[quizCard.answer]}.`);
  assert.equal(await quiz.locator("button:focus").count(), 1, "Answering should keep focus on the choice");
  assert.equal(await quiz.getByRole("button", { name: /correct answer/ }).count(), 1);
  const art = stage.locator("[data-quiz-art]");
  assert.equal(await art.locator('path[data-mark="correct"]').count(), 1);
  assert.equal(await art.locator('path[data-mark="incorrect"]').count(), 1);
  await page.clock.runFor(8500);
  assert.ok(!(await quiz.isVisible()), "Autoplay should continue after a quiz answer");
  assert.ok(await page.getByRole("button", { name: "Download PNG" }).isVisible());
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), 390);

  await page.addInitScript(() => {
    Object.defineProperty(navigator, "canShare", {
      value: ({ files }) => files.length === 1 && files[0].type === "image/png"
    });
    Object.defineProperty(navigator, "share", {
      value: async ({ files }) => {
        const [image] = files;
        window.shareTestResult = { name: image.name, type: image.type, size: image.size };
      }
    });
  });
  await page.goto(pathToFileURL(path.join(folder, "demo.html")).href);
  const sharing = page.getByRole("group", { name: "Share this card" });
  assert.ok(!(await sharing.isVisible()), "Sharing destinations belong on the share card");
  await page.getByRole("button", { name: "Share card", exact: true }).click();
  await sharing.waitFor({ state: "visible" });
  for (const [label, href] of Object.entries({
    LinkedIn: "https://www.linkedin.com/feed/",
    Facebook: "https://www.facebook.com/",
    Instagram: "https://www.instagram.com/"
  })) {
    const link = sharing.getByRole("link", { name: label, exact: true });
    assert.equal(await link.getAttribute("href"), href);
    assert.equal(await link.getAttribute("rel"), "noopener noreferrer");
  }
  await sharing.getByRole("button", { name: "Share image" }).click();
  await page.waitForFunction(() => Boolean(window.shareTestResult));
  const shared = await page.evaluate(() => window.shareTestResult);
  assert.equal(shared.name, "year-in-diff-2026-share.png");
  assert.equal(shared.type, "image/png");
  assert.ok(shared.size >= 5000);
  await page.getByRole("button", { name: "Previous card" }).click();
  assert.ok(!(await sharing.isVisible()));

  const touchPage = await browser.newPage({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
  await touchPage.goto(pathToFileURL(path.join(folder, "demo.html")).href);
  assert.ok(await touchPage.getByRole("button", { name: "Next card" }).isVisible());
  assert.ok(!(await touchPage.getByText("Use ← and → to move.", { exact: true }).isVisible()));
  await touchPage.close();

  const site = await freshPage();
  const requests = [];
  site.on("request", request => {
    if (/^https?:/.test(request.url())) requests.push(request.url());
  });
  await site.goto(pathToFileURL(path.join(folder, "site.html")).href);
  assert.equal(await site.title(), "Year-End Diff");
  assert.ok(await site.getByRole("heading", { name: "A year of changes." }).isVisible());
  const siteStage = site.locator("#stage");
  await site.getByRole("button", { name: "Start demo" }).click();
  assert.equal(await site.locator("#deck-player:focus").count(), 1);
  await site.keyboard.press("ArrowRight");
  assert.ok(await siteStage.getByRole("img", { name: "A second set of eyes" }).isVisible());
  await site.keyboard.press("ArrowRight");
  assert.ok(await siteStage.getByRole("img", { name: "Back in the rotation" }).isVisible());
  await site.keyboard.press("ArrowRight");
  assert.ok(await siteStage.getByRole("img", { name: "Straight to the default branch" }).isVisible());

  const highlights = Number(await site.locator("#counter").getAttribute("data-total"));
  const siteShare = site.getByRole("button", { name: "Share card", exact: true });
  const more = site.getByRole("button", { name: "Show me more" });
  assert.ok(!(await more.isVisible()));
  await siteShare.click();
  await more.click();
  const extended = Number(await site.locator("#counter").getAttribute("data-total"));
  assert.ok(extended > highlights);
  assert.equal(await site.locator("#progress span").count(), extended);
  assert.equal(await site.locator("#counter").textContent(), `${highlights} / ${extended}`);
  assert.ok(!(await more.isVisible()));
  await siteShare.click();
  assert.equal(await site.locator("#counter").textContent(), `${extended} / ${extended}`);
  const siteDownload = site.waitForEvent("download");
  await site.getByRole("button", { name: "Download PNG" }).click();
  assert.equal(await (await siteDownload).failure(), null);
  await site.getByRole("button", { name: "Replay highlights" }).click();
  assert.equal(await site.locator("#counter").textContent(), `1 / ${highlights}`);
  assert.equal(await site.locator("#progress span").count(), highlights);
  await site.setViewportSize({ width: 390, height: 844 });
  assert.equal(await site.evaluate(() => document.documentElement.scrollWidth), 390);
  assert.deepEqual(requests, []);
  await site.close();

  const publicSite = "https://year-end-diff.test/project/";
  const publicCalls = [];
  const analyticsURL = "https://eu.i.posthog.com/i/v0/e/";
  const analytics = new Map();
  async function openPublicSite(url, {track = false, gpc = false} = {}) {
    const page = await freshPage();
    const events = [];
    analytics.set(page, events);
    const corsHeaders = {"Access-Control-Allow-Origin": new URL(publicSite).origin,
      "Access-Control-Allow-Methods": "POST, OPTIONS", "Access-Control-Allow-Headers": "content-type"};
    await page.route(analyticsURL, async route => {
      const request = route.request();
      if (request.method() === "OPTIONS") return route.fulfill({status: 204, headers: corsHeaders});
      events.push({headers: await request.allHeaders(), payload: request.postDataJSON()});
      await route.fulfill({status: 200, headers: corsHeaders, json: {status: "Ok"}});
    });
    if (gpc) await page.addInitScript(() => Object.defineProperty(navigator, "globalPrivacyControl", {value: true}));
    await page.addInitScript(() => {
      Object.defineProperty(navigator, "clipboard", {
        value: {writeText: async value => { window.copiedRecap = value; }}
      });
    });
    const fixture = track ? "site-analytics.html" : "site.html";
    await page.route(`${publicSite}**`, route => route.fulfill({path: path.join(folder, fixture), contentType: "text/html"}));
    await page.route("https://api.github.com/**", async route => {
      const request = route.request();
      assert.equal(request.headers().authorization, undefined);
      const url = new URL(request.url());
      publicCalls.push(url);
      if (url.pathname === "/users/missing-user") return route.fulfill({status: 404, json: {}});
      if (url.pathname === "/users/limited") return route.fulfill({status: 429, json: {}});
      if (url.pathname === "/users/NimbleEngineer21" || url.pathname === "/users/nimbleengineer21") {
        return route.fulfill({json: {login: "NimbleEngineer21", type: "User"}});
      }
      if (url.pathname === "/users/octocat") return route.fulfill({json: {login: "octocat", type: "User"}});
      if (url.pathname === "/search/issues") {
        const query = url.searchParams.get("q");
        if (query.includes("is:merged ")) {
          assert.match(query, /^is:pr is:merged author:(NimbleEngineer21|octocat) merged:2026-01-01\.\.2026-12-31$/);
          const count = query.includes("author:octocat ") ? 17 : 1;
          return route.fulfill({json: {total_count: count, incomplete_results: false, items: [{}]}});
        }
        if (query.includes("author:octocat ")) return route.fulfill({status: 429, json: {}});
        assert.equal(query, "is:pr author:NimbleEngineer21 created:2026-01-01..2026-12-31");
        assert.equal(url.searchParams.get("sort"), "created");
        assert.equal(url.searchParams.get("order"), "desc");
        return route.fulfill({json: {total_count: 9, incomplete_results: false, items: [
          {repository_url: "https://api.github.com/repos/NimbleEngineer21/year-in-diff", created_at: "2026-12-10T22:00:00Z"},
          {repository_url: "https://api.github.com/repos/octocat/Hello-World", created_at: "2026-10-01T12:00:00Z"},
          {repository_url: "https://api.github.com/repos/NimbleEngineer21/year-in-diff", created_at: "2026-08-01T12:00:00Z"}
        ]}});
      }
      throw new Error(`Unexpected request ${url}`);
    });
    await page.goto(url);
    return page;
  }

  const creator = await openPublicSite(publicSite, {track: true});
  const previewURL = await creator.locator('meta[property="og:image"]').getAttribute("content");
  assert.equal(previewURL, "https://nimbleengineer21.github.io/year-in-diff/social-preview.png");
  assert.equal(await creator.locator('meta[name="twitter:card"]').getAttribute("content"), "summary_large_image");
  const previewPNG = await readFile(path.join(folder, "social-preview.png"));
  assert.equal(previewPNG.subarray(1, 4).toString(), "PNG");
  assert.equal(previewPNG.readUInt32BE(16), 1200);
  assert.equal(previewPNG.readUInt32BE(20), 630);
  const creatorName = creator.getByRole("textbox", {name: "GitHub username"});
  const submit = creator.getByRole("button", {name: "Make my recap"});
  const coffee = creator.getByRole("link", {name: "Buy me a coffee"});
  assert.equal(await coffee.isVisible(), false);
  assert.equal(publicCalls.length, 0, "The landing page should wait for a username");
  await creatorName.fill("someone/else");
  await submit.click();
  assert.equal(await creatorName.getAttribute("aria-invalid"), "true");
  assert.equal(publicCalls.length, 0);
  await creatorName.fill("missing-user");
  await submit.click();
  await creator.getByText("GitHub couldn’t find that profile.", {exact: false}).waitFor();
  await creatorName.fill("limited");
  await submit.click();
  await creator.getByText("GitHub is limiting public requests.", {exact: false}).waitFor();
  await creatorName.fill("@NimbleEngineer21");
  await submit.click();
  const publicStage = creator.locator("#stage");
  const hero = publicStage.getByRole("img", {name: "Changes you put forward"});
  await hero.waitFor();
  assert.ok(await hero.getByText("@NimbleEngineer21", {exact: true}).isVisible());
  assert.ok(await hero.getByText("9", {exact: true}).isVisible());
  assert.equal(await creator.locator("#counter").textContent(), "1 / 6");
  assert.equal(await coffee.isVisible(), false);
  for (const title of ["Across the finish line", "Where your work landed", "The rhythm of your year", "Back in the rotation"]) {
    await creator.getByRole("button", {name: "Next card"}).click();
    await publicStage.getByRole("img", {name: title}).waitFor();
  }
  assert.ok(await publicStage.getByText("131", {exact: true}).isVisible());
  await creator.keyboard.press("ArrowLeft");
  await publicStage.getByRole("img", {name: "The rhythm of your year"}).waitFor();
  assert.match(await publicStage.locator("svg").getAttribute("aria-label"), /3 sampled public PRs/);
  await creator.getByRole("button", {name: "Share card", exact: true}).click();
  await publicStage.getByRole("img", {name: "2026 in diff"}).waitFor();
  assert.ok(await publicStage.getByText("Public PRs merged", {exact: true}).isVisible());
  assert.equal(await creator.locator("#counter").textContent(), "6 / 6");
  assert.ok(await coffee.isVisible());
  assert.equal(await coffee.getAttribute("href"), "https://ko-fi.com/fixture-support");
  const creatorShareEvent = creator.waitForResponse(response => response.url() === analyticsURL &&
    response.request().postDataJSON()?.event === "share link clicked");
  await creator.getByRole("button", {name: "Share link"}).click();
  const sharedLink = `${publicSite}?u=nimbleengineer21&y=2026`;
  await creator.waitForFunction(link => window.copiedRecap === link, sharedLink);
  assert.equal(creator.url(), sharedLink);
  const publicPng = creator.waitForEvent("download");
  await creator.getByRole("button", {name: "Download PNG"}).click();
  const recapPng = await publicPng;
  assert.equal(recapPng.suggestedFilename(), "year-end-diff-nimbleengineer21-2026.png");
  assert.equal(await recapPng.failure(), null);
  await creatorShareEvent;
  await creator.close();

  const recipient = await openPublicSite(sharedLink, {track: true});
  await recipient.locator("#stage").getByRole("img", {name: "2026 in diff"}).waitFor();
  await recipient.setViewportSize({width: 390, height: 844});
  assert.equal(await recipient.evaluate(() => document.documentElement.scrollWidth), 390);
  await recipient.getByRole("button", {name: "Replay recap"}).click();
  assert.equal(await recipient.locator("#counter").textContent(), "1 / 6");
  assert.equal(await recipient.getByRole("link", {name: "Buy me a coffee"}).isVisible(), false);
  await recipient.locator("#stage").getByRole("img", {name: "Changes you put forward"}).waitFor();
  await recipient.getByRole("button", {name: "Make yours"}).click();
  const recipientName = recipient.getByRole("textbox", {name: "GitHub username"});
  assert.equal(await recipientName.inputValue(), "");
  assert.equal(await recipientName.evaluate(node => node === document.activeElement), true);
  assert.equal(recipient.url(), publicSite);
  await recipientName.fill("octocat");
  await recipient.getByRole("button", {name: "Make my recap"}).click();
  await recipient.getByText("GitHub returned partial public results.", {exact: false}).waitFor();
  assert.equal(await recipient.locator("#counter").textContent(), "1 / 2");
  const recipientSummaryEvent = recipient.waitForResponse(response => response.url() === analyticsURL &&
    response.request().postDataJSON()?.properties.card === "public" && response.request().postDataJSON()?.properties.entry === "created");
  await recipient.getByRole("button", {name: "Share card", exact: true}).click();
  assert.equal(await recipient.locator("#stage").getByText("Public PRs opened", {exact: true}).count(), 0);
  assert.ok(await recipient.locator("#stage").getByText("Public PRs merged", {exact: true}).isVisible());
  await recipientSummaryEvent;
  await recipient.close();

  function assertAnalytics(page, expected) {
    const events = analytics.get(page).sort((a, b) => a.payload.timestamp.localeCompare(b.payload.timestamp));
    const visitID = events[0]?.payload.distinct_id;
    assert.match(visitID, /^[\da-f]{8}-(?:[\da-f]{4}-){3}[\da-f]{12}$/);
    assert.deepEqual(events.map(({headers, payload}) => {
      assert.equal(headers.referer, undefined);
      assert.equal(headers.cookie, undefined);
      const {event, properties, timestamp} = payload;
      const {$process_person_profile, $geoip_disable, ...fields} = properties;
      assert.deepEqual(payload, {api_key: "phc_fixture", event, distinct_id: visitID, timestamp,
        properties: {$process_person_profile: false, $geoip_disable: true, ...fields}});
      return [event, fields];
    }), expected);
    return visitID;
  }
  const creatorVisit = assertAnalytics(creator, [
    ["recap landing viewed", {}],
    ...Array.from({length: 3}, () => ["recap requested", {entry: "created"}]),
    ["recap ready", {entry: "created"}],
    ...["opened", "merged", "repos", "months", "comeback", "public"].map((card, i) =>
      ["recap card viewed", {entry: "created", card, position: i + 1, total_cards: 6}]),
    ["share link clicked", {entry: "created"}]
  ]);
  const recipientVisit = assertAnalytics(recipient, [
    ["recap requested", {entry: "shared"}],
    ["recap ready", {entry: "shared"}],
    ["recap card viewed", {entry: "shared", card: "public", position: 6, total_cards: 6}],
    ["recap card viewed", {entry: "shared", card: "opened", position: 1, total_cards: 6}],
    ["make yours clicked", {entry: "shared"}],
    ["recap landing viewed", {}],
    ["recap requested", {entry: "created"}],
    ["recap ready", {entry: "created"}],
    ["recap card viewed", {entry: "created", card: "merged", position: 1, total_cards: 2}],
    ["recap card viewed", {entry: "created", card: "public", position: 2, total_cards: 2}]
  ]);
  assert.notEqual(creatorVisit, recipientVisit);
  const privateVisit = await openPublicSite(sharedLink, {track: true, gpc: true});
  await privateVisit.locator("#stage").getByRole("img", {name: "2026 in diff"}).waitFor();
  await privateVisit.getByRole("button", {name: "Make yours"}).click();
  assert.deepEqual(analytics.get(privateVisit), []);
  await privateVisit.close();

  const staticPage = await browser.newPage({ javaScriptEnabled: false });
  await staticPage.goto(pathToFileURL(path.join(folder, "demo.html")).href);
  assert.equal(await staticPage.getByRole("heading", { name: "2026 in Diff", exact: true }).first().isVisible(), true);
  await staticPage.close();
  assert.deepEqual(faults, []);
  console.log("Demo, zero series, long labels, XSS, PNGs, quiz autoplay, web replay, and public card sharing passed.");
} finally {
  await browser.close();
}
