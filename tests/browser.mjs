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

  const staticPage = await browser.newPage({ javaScriptEnabled: false });
  await staticPage.goto(pathToFileURL(path.join(folder, "demo.html")).href);
  assert.equal(await staticPage.getByRole("heading", { name: "2026 in Diff", exact: true }).first().isVisible(), true);
  await staticPage.close();
  assert.deepEqual(faults, []);
  console.log("Demo, zero series, long labels, XSS, PNGs, quiz autoplay, and sharing passed.");
} finally {
  await browser.close();
}
