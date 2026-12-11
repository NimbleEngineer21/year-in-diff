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
  const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
  const faults = [];
  page.on("pageerror", error => faults.push(error.message));
  for (const name of ["demo", "catalog", "edge", "long", "xss"]) {
    const unexpectedRequests = [];
    const track = request => {
      if (/^https?:/.test(request.url())) unexpectedRequests.push(request.url());
    };
    page.on("request", track);
    await page.goto(pathToFileURL(path.join(folder, name + ".html")).href);
    assert.equal(await page.locator('#stage svg').count(), 1);
    const total = Number(await page.locator("#counter").getAttribute("data-total"));
    assert.ok(total > 0);
    if (name === "demo") assert.ok(total >= 12 && total <= 18);
    const motifs = new Set();
    let lastTheme = null;
    for (let index = 0; index < total; index += 1) {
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
      const download = await waiting;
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
    page.off("request", track);
  }
  await page.goto(pathToFileURL(path.join(folder, "demo.html")).href);
  let quiz = page.getByRole("group", { name: "Quiz answers" });
  while (!(await quiz.isVisible()) && !(await page.getByRole("button", { name: "Next card" }).isDisabled())) {
    await page.getByRole("button", { name: "Next card" }).click();
  }
  assert.ok(await quiz.isVisible());
  await page.clock.install();
  await page.getByRole("button", { name: "Autoplay" }).click();
  await page.clock.fastForward(18000);
  assert.ok(await quiz.isVisible(), "Autoplay should wait on an unanswered quiz");
  await quiz.getByRole("button").first().click();
  assert.ok(await page.locator("#status").textContent());
  await page.clock.runFor(8500);
  assert.ok(!(await quiz.isVisible()), "Autoplay should continue after a quiz answer");
  await page.setViewportSize({ width: 390, height: 844 });
  assert.ok(await page.getByRole("button", { name: "Download PNG" }).isVisible());
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), 390);
  assert.deepEqual(faults, []);
  console.log("Demo, zero series, long labels, XSS, offline PNGs, and quiz autoplay passed.");
} finally {
  await browser.close();
}
