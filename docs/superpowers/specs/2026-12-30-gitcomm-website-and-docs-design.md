# gitcomm website and documentation design

Date: 2026-12-30
Status: Approved in chat

## Goal

Optimize `AGENTS.md`, add user and developer documentation, and create a GitHub Pages website with a clean product landing page linked to the documentation.

## Scope

- Optimize `AGENTS.md` as a shorter, agent-neutral development guide.
- Add `docs/user.md` for installation, quick start, configuration, AI providers, CLI options, examples, and safety behavior.
- Add `docs/developer.md` for architecture, build/test/lint commands, contribution workflow, Conventional Commits, and releases.
- Add a static website under `site/` with a responsive landing page.
- Add a GitHub Actions workflow to deploy `site/` to GitHub Pages.
- Add `llms.txt` and `llms-full.txt` for AI discoverability.
- Expose Markdown versions of the landing page and guides using the same documentation sources.
- Update `README.md` with a concise overview and links to the guides and website.

## Documentation design

`AGENTS.md` will remain agent-neutral and focus on development workflow rather than duplicating the README. The user guide will cover the end-user workflow and configuration. The developer guide will cover architecture, development commands, testing, linting, contributions, and releases. The README will link to these guides instead of repeating all details.

## Website design

The selected direction is a clean product site. The landing page will contain a hero, quick start, features, AI providers, and documentation cards. It will use custom responsive CSS and static HTML.

Data flow:

```text
site/ source files → GitHub Actions Pages workflow → https://golgoth31.github.io/gitcomm/
```

The website will have no backend, CMS, search, analytics, or custom domain. The site will link to `docs/user.md` and `docs/developer.md` in the repository.

## AI consumability

Follow Cloudflare's AI-consumability approach:

- Add `llms.txt` and `llms-full.txt` to the deployed site.
- Expose Markdown versions of the landing page and guides using the same documentation sources, avoiding duplicate content.
- Keep essential instructions in the main HTML flow, not inside tabs or collapsible sections.
- Use semantic HTML, clear headings, and fenced code blocks.
- GitHub Pages cannot provide Cloudflare's network-layer `Accept: text/markdown` conversion, so Markdown will be exposed directly rather than converted per request.

## Rollout

1. Write and commit this design spec without staging existing changes.
2. After spec approval, create the implementation plan.
3. Implement the documentation, static site, Pages workflow, and README links.
4. Configure GitHub Pages to use the GitHub Actions source. Repository settings may require one manual selection.

Existing unstaged changes will remain untouched and excluded from the spec commit.

## Verification

- Validate Markdown links, `llms.txt`, `llms-full.txt`, and workflow YAML.
- Preview the site locally in a browser and check responsive layout, links, and Markdown outputs.
- Run `git diff --check`.
- No Go application code will change, so application tests are not required unless code changes are introduced.

## Out of scope

- Backend services, CMS, search, analytics, and custom domains.
- Changes to Go application code.
- Removal or rewriting of historical documents under `specs/`.
