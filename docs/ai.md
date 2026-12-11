# AI features

Everything here is optional and off by default. OpenChore works fully without
it: chores are still read aloud by the device's own voice, and photo proof is
still checked by a parent.

| Feature | Needs | What it does |
|---------|-------|--------------|
| Photo review | a vision model | Adds a note to photo chores waiting in **Approvals** ("Bed is made, pillows on the floor"). Can approve clear passes for you. |
| Weekly summaries | a text model | Writes up each person's week. Shown in Reports, and each Monday shared via Discord and the `report.weekly_summary` webhook. |
| Wall page text | a text model | A short note under the wall clock, a coach note on each person's screen, a word of the day and a joke or riddle. See [Wall page text](#wall-page-text). |
| Description drafts | a text model | The **AI** button next to Description in the new-chore wizard writes a short, kid-friendly description. |
| Recorded voices | a speech service | Records each chore's title and description in a natural voice, instead of the browser's built-in one. |

## The AI only advises

Photo review never rejects a chore and never keeps a kid waiting. The kid
finishes the chore, it goes to **Approvals** like any chore that needs
approval, and the review runs in the background. When it's done, its note
appears on the chore's card in Approvals ("AI: looks done · 92% sure", then
the model's note) and you decide. Kids never see it.

If you turn on **Approve clear passes automatically**, a chore the model is
confident is done (at or above the threshold you set) is approved for you,
through the same path as tapping Approve. Anything else waits for you.

Photo review applies to chores that **need approval**. A photo on a chore that
doesn't need approval is just kept as a record.

Kids can also finish a photo chore without a photo ("No photo? Finish
anyway…"); it then waits for a parent instead.

## Connecting a model

OpenChore talks to anything that speaks the OpenAI API: a local server or a
hosted provider. The easiest way to connect one is **Manage → Settings → AI
connections**: fill in the base URL (**including** `/v1`), the model name and,
for hosted providers, an API key. Changes apply straight away, with no
restart. Leave a base URL blank to turn that service off. API keys are
write-only: the page shows that one is saved, never the key itself, and config
export leaves them out.

You can also set them on the API container (for Docker Compose, in `.env`
next to `compose.yaml`). **An environment variable wins over the settings
page**: while `AI_BASE_URL` is set, the AI model is shown read-only there, and
the same goes for `TTS_BASE_URL` and the speech service.

| Variable | Example | |
|----------|---------|---|
| `AI_BASE_URL` | `http://llama:8080/v1` | Base URL **including** `/v1` (or the provider's equivalent). |
| `AI_MODEL` | `gemma-4-e4b` | Model name as the server knows it. Required with `AI_BASE_URL`. |
| `AI_API_KEY` | `sk-…` | Sent as a bearer token. Leave empty for local servers. |
| `TTS_BASE_URL` | `http://kokoro:8880/v1` | Speech service base URL. |
| `TTS_MODEL` | `kokoro` | Defaults to `kokoro`. |
| `TTS_API_KEY` | | For hosted speech services. |

Restart the API after changing environment variables. **Manage → Settings**
also has a **Try photo review** box for testing a model on your own photos
before you rely on it. When a speech service is connected (or changed), any
chore still missing a recording is recorded in the background.

### Hosted: Claude (Haiku)

Anthropic's OpenAI-compatible endpoint works with the same settings: base URL
`https://api.anthropic.com/v1`, model `claude-haiku-5-5`, and an API key from
the Anthropic Console. It bills your API account, separately from any Claude
subscription. Only the text features are meant for it: Anthropic's endpoint
accepts `response_format` only as a strict JSON schema, which photo review's
schema may not satisfy, so leave photo review off with this connection. The
wall page text asks for plain JSON and reads it defensively, so it works the
same way with a local model later: change the base URL and model, nothing else.

### Local: the bundled compose profiles

```bash
# .env
AI_BASE_URL=http://llama:8080/v1
AI_MODEL=gemma-4-e4b
TTS_BASE_URL=http://kokoro:8880/v1
```

```bash
docker compose --profile ai --profile tts up -d
```

- `ai` runs llama.cpp's server with **Gemma 4 E4B** (Q4). It downloads the
  model (about 5 GB) on first start and needs about 6 GB of RAM. A photo review
  takes a few seconds to a minute depending on your CPU.
- `tts` runs **Kokoro** (about 2 GB of RAM).

Either profile can run on its own.

### Local: Ollama, LM Studio, or your own server

Enter its address under **AI connections** (or point `AI_BASE_URL` at it). For Ollama that's `http://<host>:11434/v1`, with
a model you've pulled, for example `AI_MODEL=gemma4:e4b` or
`AI_MODEL=qwen3.5:9b`.

### Hosted

Use the provider's OpenAI-compatible endpoint, a vision-capable model, and
an API key. At household volumes a small hosted model costs very little: a
photo review is a fraction of a cent. **Photos of your home and your kids are
sent to that provider**, so decide if you're comfortable with that. The local
options keep everything on your machine.

### Choosing a model

- **Smallest footprint:** Gemma 4 E4B (the bundled default). Good at "is this
  bed made"; less reliable on subtle judgements.
- **Better judgement, more RAM:** a 9B-class vision model such as Qwen 3.5 9B
  (roughly 8–10 GB).
- **No hardware to spare:** a small hosted model.

Structured output (JSON schema) is requested for photo reviews. Servers that
don't support it still work; the reply is parsed leniently.

## Settings

Under **Manage → Settings → AI** (or `ai:` in `config.yaml` on first boot):

| Setting | Default | |
|---------|---------|---|
| Review photos awaiting approval (`ai_photo_review`) | off | |
| Approve clear passes automatically (`ai_auto_approve`) | off | |
| Auto-approve confidence (`ai_auto_approve_threshold`) | 0.85 | |
| Write a weekly summary (`ai_weekly_summary`) | off | Generated on Monday after noon for everyone with activity last week. |
| Read-aloud voice (`tts_voice`) | `af_heart` | A voice your speech service knows (`alloy` etc. for OpenAI). Changing it re-records every chore. |

Read-aloud audio is recorded when a chore is created, and again when its title
or description changes. Chores without audio are filled in at startup.

## Upgrading from the LiteRT/Ollama setup

This release replaces the bundled AI sidecar with the OpenAI-compatible setup
above.

- `AI_ENDPOINT`, `OLLAMA_ENDPOINT` and `TTS_ENDPOINT` are no longer read (the
  server logs a warning if they're set). Use `AI_BASE_URL` + `AI_MODEL` and
  `TTS_BASE_URL`, **with** the `/v1` suffix.
- The `litert` image is no longer built, and the `litert` and `ollama` compose
  services are gone. Run `docker compose up -d --remove-orphans` to clean up
  the old containers, and remove the old `litert-model` / `ollama-models`
  volumes (see `docker volume ls`) if you don't need them.
- Kokoro moved from the `ai` profile to its own `tts` profile.
- Photo review no longer rejects chores. Past AI rejections (`ai_rejected`)
  are removed by the migration; they never earned points.
- Your "AI photo review" switch carries over as **Review photos awaiting
  approval**; auto-approval starts off.
- The rewritten "spoken description" is gone: audio now reads the chore's own
  title and description, and is re-recorded on first start if a speech
  service is configured.
- Point and time suggestions have been removed.

## Wall page text

Manage → Settings → **Wall AI**. **Write automatically** sets the times
(`wallai_time`, e.g. `06:30,12:00,17:00`, up to 6; default 06:30, server time
zone). The first time of the day writes everything; later times rewrite the
daily note and coach notes with the day's progress (the word and joke stay).
Automatic writes don't use the wall's daily rewrite limit. If the server was
off at one or more times it runs once, for the latest that has passed. A
failed run is not retried; nothing is shown in its place. A parent can always
tap **Write it now**.

With automatic writing **off** (`wallai_time` = `off`) no AI call is made on
a schedule: the word and the joke or riddle still change each day from the
bundled list, and the wall shows **Write today's note** where the note goes.
That first write also writes the coach notes, and it counts toward **Summary
rewrites per day** like Regenerate.

| Part | Where | If AI is off or fails |
|------|-------|-----------------------|
| Daily note (2–3 sentences) | Under the wall clock | Not shown |
| Coach note | Each person's own Today screen | Not shown |
| Word of the day (ages 7–8) | Wall and Today screens | Bundled list of 60 words |
| Joke or riddle | Wall and Today screens | Bundled list |

What the AI is sent: first names, how many required and core chores each
person has and has done today, current streaks, and today's and tomorrow's
calendar events as times only. **Event titles are sent only if you turn on
"Send event titles"** (off by default). It is never sent penalties, behaviour
notes, points, photos or chore titles.

Joke or riddle: choose joke, riddle, alternate or off. Answers (a riddle's
answer, a joke's punchline) wait for a tap. Under **Who can show answers**
pick anytime, after a set time, or parents decide (a checkbox that opens them
for the rest of the day). While locked, the server does not send the answer.
**New one** swaps in another; on the wall and kid screens it is limited by
**New jokes/riddles per day** (`wallai_new_per_day`, default 5, 0–50; 0 means
only a signed-in parent can, and the wall and kid screens hide the button), and a parent signed in (on the wall too) has no limit. `GET /api/wall-ai` carries `new_per_day` and `new_left`. Every joke
and riddle shown today is kept in order (`wall_daily`, kind `fun_today`) and
sent with `GET /api/wall-ai` as `fun_today`, so **◀ ▶** on the card step back
through them on any screen and after a reload; the newest shows by default,
earlier riddles' answers follow the same lock, and the list starts again at
the family's midnight. The last 60 or so words, jokes and
riddles are passed to the model to avoid, and anything it repeats is replaced
from the bundled list. The family's history of shown items is kept in
`wall_history`.

**Regenerate**: the wall runs signed out (parents sit behind their PIN), so
anyone at the wall may tap Regenerate under the daily note. It rewrites
today's note only (coach notes, the word and the joke stay) via
`POST /api/wall-ai/summary/regenerate`. It is limited by **Summary rewrites
per day** (`wallai_summary_rewrites_per_day`, default 3, 0–50; 0 hides the
button), and the button shows how many are left (`summary_rewrites_left`,
with `summary_rewrites_per_day` and `ai_configured`, in `GET /api/wall-ai`).
`POST /api/admin/wall-ai/summary/regenerate` does the same for a parent and
shares the same count; a parent's unlimited rewrite is **Write now** in
Manage. A slot is taken before the AI call and given back if the call fails;
when none are left the server answers 429. With AI off, or the note switched
off, it answers 400 and the button is hidden. Both daily counts start again at the family's midnight.

Each daily write is two requests (note and coach notes together; word and
joke together). The server logs the token count of each.

