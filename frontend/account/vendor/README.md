# Vendored design system

`zeal-haven-design-system-0.4.0.tgz` is the npm tarball of
`@zeal-haven/design-system@0.4.0`, vendored so this repo builds without a
private registry (it is not published to npm). The tarball's own
`package.json` declares `"license": "MIT"`; the package ships no separate
LICENSE file or source tree — only the built `dist/`.

To bump it: build a new tarball from the design-system source, drop it
here, update the `file:` dependency in `../package.json`, and re-run
`npm ci` (then `just publish-frontend` per AGENTS.md).
