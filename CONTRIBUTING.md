# Maintenance and forks

NimbleEngineer21 maintains the official repository and publishes its changes.
The MIT license permits forks and independent changes.

## Add an adapter

1. Put one provider module under `skills/year-in-diff/scripts/adapters/`. Use
   `core.Client` for HTTPS and `core.ApiError` for provider failures. Keep
   tokens and entire response bodies out of errors.
2. Resolve the authenticated viewer. Collect visible records scoped to that
   viewer. GitLab and Bitbucket have module stubs for extending the code-host
   group. Keep provider-specific filtering and pagination here.
3. Normalize to `core.Row` with a stable provider ID, one of `pr`, `review`,
   `commit`, `ticket`, or `page`, a UTC `at` instant, and the actor. A review
   needs its PR author's canonical identity as `target`. `done` is the merge
   or close instant when relevant. `revision` timestamps competing copies.
   Use `ProviderResult` to return the authenticated identity and rows.
4. Add the provider's login identity check, credential mapping, and mode
   wiring. Preserve optional-source behavior. Use a private, credential-scoped
   response cache if a new source needs window caching.
5. Add sanitized fixtures for normalization and pagination. Verify the
   provider through `recap.py` and check that the summary exposes only the
   viewer's statistics. Document provider scopes in the setup guide.

```sh
python3 -m unittest discover -s tests -v
python3 tests/generate_decks.py output/decks
npm install --no-save --package-lock=false playwright@1.58.2
npx playwright install chromium
node tests/browser.mjs output/decks
```

Node and Playwright are used only for browser verification. The skill itself
uses Python's standard library. Pass a second output directory to the browser
test to export the demo deck PNGs for the README animation.
