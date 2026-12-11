# Evidence: EVRA builds a FastAPI URL shortener

Date: 2026-12-10. Model: `gpt-6-luna` via the local OpenAI-compatible proxy
(`http://localhost:4000/v1`). Executor: `local` sandbox. All work done in a
throwaway directory (`/tmp/evra-demo3`).

## The run

`evra agent create` → `evra task submit --wait`, executed inside tmux so the
terminal output could be captured.

Terminal capture: [02-fastapi-url-shortener-tmux.txt](02-fastapi-url-shortener-tmux.txt)

```
created agent agt_mxi3n0jhc564d5738b687c92  builder3  mode=autonomous  max_budget=$3.00
task tsk_mxi3n1j9c8f2008005e9c664  state=ACCEPTED
  ⏺ bash  pwd && ls -la
  ⏺ write  main.py
  ⏺ write  requirements.txt
  ⏺ write  README.md
  ⏺ bash  python3 -m py_compile main.py && ls -la
  Thought for 21s, 5 tool calls
● Created `main.py`, `requirements.txt`, and `README.md`; `python3 -m py_compile main.py` succeeded.
✻ Brewed for 21s
```

The agent chose its own strategy: probe the workspace, write the three files,
then verify syntax. No workflow was prescribed.

## Generated files

`main.py` (1.1 KB):

```python
from secrets import token_urlsafe
from typing import Dict
from urllib.parse import urlparse

from fastapi import FastAPI, HTTPException
from fastapi.responses import RedirectResponse
from pydantic import BaseModel, HttpUrl

app = FastAPI()

urls: Dict[str, dict] = {}


class ShortenRequest(BaseModel):
    url: HttpUrl


@app.post("/shorten")
def shorten(request: ShortenRequest):
    destination = str(request.url)
    code = token_urlsafe(6)
    while code in urls:
        code = token_urlsafe(6)
    urls[code] = {"url": destination, "clicks": 0}
    return {"code": code}


@app.get("/stats/{code}")
def stats(code: str):
    if code not in urls:
        raise HTTPException(status_code=404, detail="Short URL not found")
    return {"code": code, "clicks": urls[code]["clicks"]}


@app.get("/{code}")
def redirect(code: str):
    if code not in urls:
        raise HTTPException(status_code=404, detail="Short URL not found")
    urls[code]["clicks"] += 1
    return RedirectResponse(url=urls[code]["url"], status_code=307)
```

`requirements.txt`: `fastapi`, `uvicorn`. `README.md`: run instructions.

## Independent verification

The generated app was copied out of the workspace and exercised against a real
FastAPI install ([03-functional-test.py.txt](03-functional-test.py.txt)):

```
POST /shorten -> 200 {'code': '_m6Ut905'}
GET /_m6Ut905 -> 307 Location: https://example.com/very/long/path
GET /stats/_m6Ut905 -> 200 {'code': '_m6Ut905', 'clicks': 1}
GET /nope -> 404
invalid url -> 422
```

Every requirement is met, including URL validation (`HttpUrl` rejects
non-URLs with 422) and click counting.

## Defects found by this exercise (both fixed)

1. **The sandbox rejected any command containing a URL.** The path-confinement
   regex read `http://localhost:8000/shorten` as an absolute filesystem path, so
   the agent could not curl its own server. Fixed by masking URLs before the
   path scan, with regression tests that confirm real escapes (`/etc/passwd`,
   `/root/.bashrc`) are still denied.

2. **A stalled provider call could consume the entire run budget.** The model
   providers used `http.DefaultClient` with no timeout; the local proxy took
   13.7s for a small completion and sometimes stalled, so runs burned 600–900s
   of wall clock and failed with `budget exceeded` after one or two turns. Added
   a bounded default request timeout (5 minutes) and a test asserting it.

The first capture, [01-fastapi-run-budget-timeout.txt](01-fastapi-run-budget-timeout.txt),
is retained as the before-fix evidence: the run spent its budget probing the
environment and produced no files.

## Added 2026-12-11 (TUI study)

- `06-claude-code-spinner-samples.txt` — raw spinner frame samples at 250–350ms
  intervals from two live turns. Key finding: the glyph cycle is *jittered*,
  not a strict loop (adjacent duplicates like `✽→✽`, `·→·`), roughly 120–250ms
  per frame, while the verb (`Boondoggling…`, `Orbiting…`, `Pondering…`,
  `Clauding…`) persists across frames and rotates on a multi-second cadence.
- `07-claude-code-tool-render.txt` — captured tool call rendering:
  `● Write(z.md)` followed by `⎿  Wrote 1 line to z.md` and an indented,
  line-numbered result preview. The tool call uses the same accent bullet as
  assistant messages.
- `docs/tui-reference.md` — the distilled reference: startup block,
  conversation spacing, streaming state (spinner + `⎿ Tip:` line + footer
  gaining `· esc to interrupt`), slash menu above the upper rule with a two
  column layout and `❯` cursor, mode chips, resize reflow, palette, tool
  rendering and the animation measurements.
