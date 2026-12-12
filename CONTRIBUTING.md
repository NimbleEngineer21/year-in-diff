# Maintenance and forks

NimbleEngineer21 maintains the official repository. The MIT license permits
forks and independent changes.

When updating a GitHub Action, resolve its release tag to a full commit SHA
in the action's official repository. Update the SHA and version comment
together wherever CI and the release workflow use that action.

## Add an adapter

1. Resolve the authenticated viewer and keep provider-specific filtering and
   pagination in the adapter. Reuse the HTTPS client in `client.go`. Keep
   tokens and provider response bodies out of errors.
2. Normalize activity into a `row` in `model.go`. Use a stable provider ID,
   an actor, and a UTC instant for each PR, review, commit, ticket, or page.
   A review needs its PR author's identity as `Target`. Use `Done` for merge
   and close instants and `Revision` for competing copies.
3. Return the viewer identity and rows. Register the provider in `live.go`,
   add its credential and identity probe, and document its scope. Add future GitLab or Bitbucket
   collectors as provider-specific functions that return the same normalized
   result as GitHub.
4. Add sanitized normalization and pagination fixtures. Verify only
   the viewer's statistics reach the summary.

## Verify changes

```sh
go -C skills/year-in-diff test ./...
go -C skills/year-in-diff build -o ../../year-in-diff .
YID_FIXTURE_DIR="$PWD/output/decks" go -C skills/year-in-diff test -count=1 -run TestBrowserFixtures
npm install --no-save --package-lock=false playwright@1.58.2
npx playwright install chromium
node tests/browser.mjs output/decks
node tests/review-duet.mjs output/decks/site.html
```

Node and Playwright are for browser verification. The tagged release workflow
builds per-platform bundles with a pinned toolchain and generates provenance attestations and checksums. Pass a second output directory to
the browser test to export the synthetic README frames.

## Publish the static recap

Build the public page from the source checkout.

```sh
go -C skills/year-in-diff run . web-demo --output ../../dist/index.html --ko-fi nimbleengineer21
```

GitHub Pages serves the root of the `gh-pages` branch. Update that branch with
the generated `index.html` and `social-preview.png`. Keep `.nojekyll` and preserve
the `CNAME` file GitHub creates when a custom domain is configured. Use the
synthetic build for this branch and keep personal deck exports local.

Slack and Discord read the preview title and image from the page's HTML head.
The static image is shared by all recap links. The personalized recap loads in
the browser when someone opens the link.

`--ko-fi` adds a plain link below the final public recap card. For a fork,
replace the username with the one in your public Ko-fi URL or omit the flag.

### Anonymous PostHog analytics

Use the PostHog Cloud Free plan. Under **Project Settings**, enable **Discard
client IP data** and keep **Session replay** off. Build with the public `phc_`
project token and the project's `us` or `eu` region.

```sh
go -C skills/year-in-diff run . web-demo --output ../../dist/index.html \
  --ko-fi nimbleengineer21 --posthog-token "$POSTHOG_PROJECT_TOKEN" --posthog-region us
```

The app sends only named events, the way a recap was opened, and card IDs and
positions. A random ID connects events until the page reloads. The public build
collects events when a project token is configured and honors Global Privacy
Control and Do Not Track. Session recordings, GitHub usernames, recap URLs,
referrers, and person profiles are excluded.

- **Drop-off funnel**. Use `recap landing viewed`, `recap requested` with
  `entry = created`, then `recap ready` with `entry = created`.
  End with `recap card viewed` with `card = public` and `entry = created`.
  Break card views down by `position` or `card` to see which cards people reach.
- **Sharing**. Use Trends to count `share link clicked` and `make yours clicked`.
  Filter `make yours clicked` to `entry = shared` for recipients. These events
  count button clicks. Use `recap ready` with `entry = shared` to count shared
  recaps that loaded successfully.

[PostHog IP data settings](https://posthog.com/docs/privacy/data-storage#discarding-ip-addresses-at-project-level) ·
[PostHog funnels](https://posthog.com/docs/product-analytics/funnels)

### Connect yearenddiff.com after registration

1. In your GitHub account's **Settings → Pages**, add `yearenddiff.com` and
   verify ownership using the TXT record GitHub gives you.
2. In **Repository Settings → Pages**, save `yearenddiff.com` as the custom domain.
3. At your DNS provider, set four apex `A` records for `@`, one per GitHub Pages
   address. Use `185.199.108.153`, `185.199.109.153`, `185.199.110.153`, and
   `185.199.111.153`. If you also want a `www` address, add a `CNAME` from
   `www` to `nimbleengineer21.github.io`. Use **DNS only** for these records in
   Cloudflare.
4. Turn on **Enforce HTTPS** when GitHub makes it available. Open both the home
   page and a shared card on the new domain.

[GitHub Pages custom domains](https://docs.github.com/en/pages/configuring-a-custom-domain-for-your-github-pages-site/managing-a-custom-domain-for-your-github-pages-site)
