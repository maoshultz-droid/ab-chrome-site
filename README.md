# AB Chrome
Local network filtering and cosmetic rules for a separate Chrome profile on macOS, Windows and Ubuntu.

[Website](https://maoshultz-droid.github.io/ab-chrome-site/) · [Downloads and corresponding source](https://github.com/maoshultz-droid/ab-chrome-site/releases) · [Release history](CHANGELOG.md) · [Report an issue](https://github.com/maoshultz-droid/ab-chrome-site/issues/new?template=bug.yml)

Website code is also GPL-3.0-only. The main branch contains the website. Each application release tag contains its own complete source snapshot. For bundled Go dependencies, download the source-with-deps archive. AB Chrome is distributed under GPL-3.0-only, without warranty. This independent project is not affiliated with Google.

## Updating the site

Run `python3 verify-release.py v0.9.6` with the desired release tag from the repository root. This downloads all seven assets anonymously and updates the links in docs/index.html only after checking the complete SHA-256 manifest. Review the diff, commit and push main. Pages serves docs/. Keep stable downloads in place when a later prerelease is published.
