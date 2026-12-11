# Web tools: `web_fetch` and `web_search`

OnlyBash gives the agent Claude Code's two web tools, under its own names
(`web_fetch` ↔ WebFetch, `web_search` ↔ WebSearch). They appear in the
transcript as `● Fetch(url)` → `⎿ Received 88.4KB (200 OK)` and
`● Web Search(query)` → `⎿ Did 1 search · 10 results`.

The code is `internal/runtime/tools_web.go`; the tests,
`internal/runtime/tools_web_test.go`, run against local `httptest` servers
and never touch the network.

## Where they run, and who may use them

Both run **in the OnlyBash server process**, not in the agent's sandbox, as
Claude Code's run in the harness rather than in the shell. So the sandbox's
`sandboxNetwork` switch, which governs what *shell commands* can reach, does
not govern them. They are read-only HTTP requests.

- They are offered to every run unless the settings say `"webTools": false`
  (`onlybash config set webTools false`), which withholds both.
- The approval policy gates them like any other tool: under `"always"` each
  call asks first; `sensitive` (the default) lets them through.
- No new dependencies: the standard library's `net/http`, `html`,
  `regexp` and `encoding/base64`.

## `web_fetch {url, prompt}`

1. **URL.** It must be a full `http(s)` URL; `http://` is upgraded to
   `https://`.
2. **Request.** `GET` with a 30 s timeout, the user agent
   `OnlyBash/1.0 (+https://github.com/jymchng/onlybash)`, and at most
   10 MiB read.
3. **Redirects.** Same-host redirects are followed (up to 10). A redirect to
   **another host** is not followed: the tool returns the new URL and tells
   the model to call `web_fetch` again with it, as Claude Code does, so a
   page cannot quietly send the agent elsewhere.
4. **HTML to text.** HTML (by `Content-Type`, or a `<html` / `<!doctype
   html` sniff) becomes markdown-like text: `script`, `style`, `noscript`,
   `svg`, `head`, `template` and `iframe` blocks are dropped; headings become
   `#`…`######`; list items `- `; links `text (url)`; table cells are joined
   with ` | `; entities are decoded; runs of blank lines collapse. Other
   content types pass through as text.
5. **Cache.** Pages are cached in memory for 15 minutes, keyed by URL.
6. **The prompt.** The first 100 KiB of the text, with the prompt, goes to
   **the agent's own model** (same provider and model as the run), with a
   system prompt that asks for a concise answer from the page alone,
   quoting where it matters and not reproducing long passages. The tool
   returns that answer as `result`. If there is no prompt, or the model call
   fails, the page text itself is returned (`content`, clipped to the tool
   output budget, with a `note` saying why).

Result fields: `url`, `status`, `content_type`, `bytes`, then `result` or
`content`; or `redirect` + `message` for a cross-host redirect.

## `web_search {query, allowed_domains?, blocked_domains?}`

The query must be at least two characters. The tool's description tells the
model today's date, as Claude Code's does, so searches for recent
information carry the right year.

**Engines, in order:**

1. **Brave Search API**, when a key is set (`$BRAVE_API_KEY`, or
   `WebConfig.BraveKey`): `GET https://api.search.brave.com/res/v1/web/search
   ?count=10&q=…` with `X-Subscription-Token`; JSON `web.results[]` gives
   `title`, `url`, `description`. This is the reliable option; use it in
   production.
2. **Bing**, keyless: `GET https://www.bing.com/search?q=…` with a desktop
   browser user agent, parsing each `<li class="b_algo">`: the `<h2><a>`
   gives the title and link, the first `<p>` the snippet. Bing's links are
   click-through URLs (`/ck/a?…&u=a1<base64url>`); the target is decoded
   from `u` (strip `a1`, base64url-decode). Results follow Bing's
   localisation for the server's IP address (from this machine, French
   Google pages ranked first for an English query; asking Bing for a fixed
   market returned no results at all, so the plain query is kept).
3. **DuckDuckGo HTML**, when Bing fails or finds nothing: `POST
   https://html.duckduckgo.com/html/` with `q=…`, parsing `a.result__a`
   (title, link) and `a.result__snippet`; links are DuckDuckGo redirects
   whose target is the `uddg` parameter, and ad links (`/y.js`) are dropped.
   DuckDuckGo often answers automated requests with `HTTP 202` (a bot
   check), which is why it is the fallback, not the default.

**Filtering.** `allowed_domains` keeps only results whose host is one of the
domains or a subdomain of one (`www.` ignored); `blocked_domains` drops them.
At most 10 results are returned.

Result fields: `query`, `engine` (`brave`, `bing` or `duckduckgo`),
`count`, `results[]` of `{title, url, snippet}`.

## Tests and configuration hooks

`runtime.Config.Web` (`*runtime.WebConfig`) points the tools elsewhere:
`Client` (an `*http.Client`), `SearchURL` (DuckDuckGo), `BingURL`,
`BraveURL`, `BraveKey`, and `AllowHTTP` (keeps `http://` URLs, for local test
servers). `runtime.Config.NoWeb` withholds both tools; the server sets it
from `"webTools": false`.
