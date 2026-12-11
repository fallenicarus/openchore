package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math/rand/v2"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/liftedkilt/openchore/internal/calendar"
	"github.com/liftedkilt/openchore/internal/llm"
	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/store"
	"github.com/liftedkilt/openchore/internal/wallfun"
)

// Wall page text (Manage → Settings → Wall AI). Written once a day, and on
// "Write it now", from counts and streaks only: never points, penalties,
// behaviour notes, photos or chore titles. Event titles go only when the
// parent turns that on. If AI is off or fails, the summary and coach notes
// are simply not shown; the word and the joke or riddle fall back to a
// bundled list.
const (
	settingWallSummary     = "wallai_summary"                  // "false" turns off; default on
	settingWallCoach       = "wallai_coach"                    // same
	settingWallWord        = "wallai_word"                     // same
	settingWallTitles      = "wallai_titles"                   // "true" sends event titles; default off
	settingWallTime        = "wallai_time"                     // "HH:MM[,HH:MM…]" auto-write times, or "off"; default 06:30
	settingWallFun         = "wallai_fun"                      // joke | riddle | alternate | off
	settingWallReveal      = "wallai_reveal"                   // anytime | time | parent
	settingWallRevealTime  = "wallai_reveal_time"              // "HH:MM", default 16:00
	settingWallRevealOpen  = "wallai_reveal_open"              // a date: answers open for that day (parent mode)
	settingWallAttemptDay  = "wallai_attempt_day"              // last day the scheduled run was tried
	settingWallNewCount    = "wallai_new_count"                // "date:n" New-one requests by kids
	settingWallNewPerDay   = "wallai_new_per_day"              // kids' New-one limit, default 5
	settingWallRewrites    = "wallai_summary_rewrites_per_day" // parents' Regenerate limit, default 3
	settingWallRewriteUsed = "wallai_summary_rewrite_count"    // "date:n" Regenerate requests
	defaultWallTime        = "06:30"
	defaultWallRevealTime  = "16:00"
	defaultKidNewPerDay    = 5
	defaultRewritesPerDay  = 3
	maxWallDailyLimit      = 50 // the most either limit can be set to
	maxFunToday            = 50 // the most of today's jokes and riddles kept for ◀ ▶
	wallHistoryForPrompt   = 60
	wallFallbackSource     = "bundled"
	wallAISource           = "ai"
	wallKindSummary        = "summary"
	wallKindCoach          = "coach"
	wallKindWord           = "word"
	wallKindFun            = "fun"
	wallKindFunToday       = "fun_today" // today's jokes and riddles, oldest first
	wallRunTimeout         = 3 * time.Minute
	wallDailyRetentionDays = 10
)

type WallAIHandler struct {
	store    *store.Store
	ai       *AIServices
	calendar *calendar.Service
	now      func() time.Time

	mu    sync.Mutex // one generation at a time: each is a paid request
	capMu sync.Mutex // guards the daily New-one and Regenerate counts
	lists *wallfun.Lists
}

func NewWallAIHandler(s *store.Store, ai *AIServices, cal *calendar.Service) *WallAIHandler {
	h := &WallAIHandler{store: s, ai: ai, calendar: cal, now: time.Now}
	l, err := wallfun.Load()
	if err != nil {
		log.Printf("wall: %v", err)
		l = &wallfun.Lists{}
	}
	h.lists = l
	return h
}

// SetClock replaces the handler's clock (tests).
func (h *WallAIHandler) SetClock(now func() time.Time) { h.now = now }

func (h *WallAIHandler) on(ctx context.Context, key string) bool {
	v, _ := h.store.GetSetting(ctx, key)
	return v != "false"
}

func (h *WallAIHandler) setting(ctx context.Context, key, def string) string {
	if v, _ := h.store.GetSetting(ctx, key); v != "" {
		return v
	}
	return def
}

// funMode is joke, riddle, alternate or off.
func (h *WallAIHandler) funMode(ctx context.Context) string {
	switch m := h.setting(ctx, settingWallFun, "alternate"); m {
	case "joke", "riddle", "off":
		return m
	}
	return "alternate"
}

// kindFor is the kind of fun for a day under the mode ("" when off).
func kindFor(mode string, now time.Time) string {
	switch mode {
	case "joke", "riddle":
		return mode
	case "alternate":
		days := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).Unix() / 86400
		if days%2 == 0 {
			return "joke"
		}
		return "riddle"
	}
	return ""
}

// maxWallTimes is how many auto-write times a day the household may set.
const maxWallTimes = 6

// wallTimesOff in wallai_time turns automatic writing off: the note and
// coach notes wait for a tap on the wall; the word and the joke or riddle
// still come from the bundled list each day, at no AI cost.
const wallTimesOff = "off"

// parseWallTimes reads wallai_time: "off" (no times), or one to
// maxWallTimes times like "06:30,12:00". It gives minutes since midnight,
// sorted, without repeats.
func parseWallTimes(v string) ([]int, bool) {
	v = strings.TrimSpace(v)
	if v == wallTimesOff {
		return []int{}, true
	}
	seen := map[int]bool{}
	var out []int
	for _, p := range strings.Split(v, ",") {
		p = strings.TrimSpace(p)
		if !validHHMM(p) {
			return nil, false
		}
		hr, mn := hhmm(p, defaultWallTime)
		if m := hr*60 + mn; !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	if len(out) == 0 || len(out) > maxWallTimes {
		return nil, false
	}
	sort.Ints(out)
	return out, true
}

// wallTimes is the household's auto-write times (empty when off); a bad
// value falls back to the default time.
func (h *WallAIHandler) wallTimes(ctx context.Context) []int {
	if t, ok := parseWallTimes(h.setting(ctx, settingWallTime, defaultWallTime)); ok {
		return t
	}
	t, _ := parseWallTimes(defaultWallTime)
	return t
}

func hhmm(s, def string) (int, int) {
	t, err := time.Parse("15:04", s)
	if err != nil {
		t, _ = time.Parse("15:04", def)
	}
	return t.Hour(), t.Minute()
}

// reveal says whether answers may be shown now.
func (h *WallAIHandler) reveal(ctx context.Context, now time.Time) (open bool, mode, opensAt string) {
	mode = h.setting(ctx, settingWallReveal, "anytime")
	day := now.Format(model.DateFormat)
	switch mode {
	case "time":
		opensAt = h.setting(ctx, settingWallRevealTime, defaultWallRevealTime)
		hr, mn := hhmm(opensAt, defaultWallRevealTime)
		open = now.Hour()*60+now.Minute() >= hr*60+mn
		return open, mode, opensAt
	case "parent":
		v, _ := h.store.GetSetting(ctx, settingWallRevealOpen)
		return v == day, mode, ""
	}
	return true, "anytime", ""
}

// ---- reading ----

// Get is what the wall page shows. Public, like the rest of the wall.
func (h *WallAIHandler) Get(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	now := h.now()
	out := h.snapshot(ctx, now)
	writeJSON(w, http.StatusOK, out)
}

func (h *WallAIHandler) snapshot(ctx context.Context, now time.Time) model.WallAI {
	day := now.Format(model.DateFormat)
	open, mode, opensAt := h.reveal(ctx, now)
	out := model.WallAI{Day: day, RevealOpen: open, RevealMode: mode, OpensAt: opensAt}
	out.NewPerDay = h.dailyLimit(ctx, settingWallNewPerDay, defaultKidNewPerDay)
	out.NewLeft = max(0, out.NewPerDay-h.dayCount(ctx, settingWallNewCount, day))
	out.RewritesPerDay = h.dailyLimit(ctx, settingWallRewrites, defaultRewritesPerDay)
	out.RewritesLeft = h.rewritesLeft(ctx, day)
	out.AIConfigured = h.ai.AI() != nil && h.on(ctx, settingWallSummary)
	out.AutoWrite = len(h.wallTimes(ctx)) > 0
	if h.on(ctx, settingWallSummary) {
		if row, ok, _ := h.store.GetWallDaily(ctx, wallKindSummary, "", day); ok {
			out.Summary = row.Payload
		}
	}
	if h.on(ctx, settingWallWord) {
		if row, ok, _ := h.store.GetWallDaily(ctx, wallKindWord, "", day); ok {
			var w model.WallWord
			if json.Unmarshal([]byte(row.Payload), &w) == nil && w.Word != "" {
				out.Word = &w
			}
		}
	}
	if h.funMode(ctx) != "off" {
		if row, ok, _ := h.store.GetWallDaily(ctx, wallKindFun, "", day); ok {
			var f model.WallFun
			if json.Unmarshal([]byte(row.Payload), &f) == nil && f.Text != "" {
				list := h.funToday(ctx, day)
				// A day written before the list was kept has only its current one.
				if n := len(list); n == 0 || list[n-1].Kind != f.Kind || list[n-1].Text != f.Text {
					list = append(list, f)
				}
				for _, item := range list {
					out.FunToday = append(out.FunToday, prepFun(item, open))
				}
				cur := out.FunToday[len(out.FunToday)-1]
				out.Fun = &cur
			}
		}
	}
	return out
}

// prepFun splits a joke's punchline off and, while answers are locked,
// leaves the answer out: it never leaves the server.
func prepFun(f model.WallFun, open bool) model.WallFun {
	if f.Kind == "joke" && f.Answer == "" {
		f.Text, f.Answer = splitJoke(f.Text)
	}
	f.HasAnswer = f.Answer != ""
	if !open {
		f.Answer = ""
	}
	return f
}

// funToday is the day's jokes and riddles so far, oldest first.
func (h *WallAIHandler) funToday(ctx context.Context, day string) []model.WallFun {
	row, ok, _ := h.store.GetWallDaily(ctx, wallKindFunToday, "", day)
	if !ok {
		return nil
	}
	var list []model.WallFun
	if json.Unmarshal([]byte(row.Payload), &list) != nil {
		return nil
	}
	return list
}

// splitJoke separates a question-and-answer joke into its setup and its
// punchline, so the punchline can wait for a tap. A joke that isn't in that
// shape stays whole, with no punchline to hold back.
func splitJoke(text string) (setup, punchline string) {
	i := strings.Index(text, "?")
	if i < 0 || i == len(text)-1 {
		return text, ""
	}
	if rest := strings.TrimSpace(text[i+1:]); rest != "" {
		return strings.TrimSpace(text[:i+1]), rest
	}
	return text, ""
}

// Coach is the signed-in person's coach note for today.
func (h *WallAIHandler) Coach(w http.ResponseWriter, r *http.Request) {
	user := UserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusBadRequest, "sign in as a person to see their coach note")
		return
	}
	note := ""
	if h.on(r.Context(), settingWallCoach) {
		if row, ok, _ := h.store.GetWallDaily(r.Context(), wallKindCoach, strconv.FormatInt(user.ID, 10), h.now().Format(model.DateFormat)); ok {
			note = row.Payload
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"note": note})
}

// Status is for the settings page: whether AI is connected and what was
// last written.
func (h *WallAIHandler) Status(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	day := h.now().Format(model.DateFormat)
	st := map[string]any{"ai_configured": h.ai.AI() != nil}
	open, _ := h.store.GetSetting(ctx, settingWallRevealOpen)
	st["day"], st["reveal_open_today"] = day, open == day
	if row, ok, _ := h.store.GetWallDaily(ctx, wallKindSummary, "", day); ok {
		st["summary_written_at"] = row.CreatedAt
		st["summary_tokens"] = row.Tokens
	}
	st["summary_rewrites_per_day"] = h.dailyLimit(ctx, settingWallRewrites, defaultRewritesPerDay)
	st["summary_rewrites_left"] = h.rewritesLeft(ctx, day)
	writeJSON(w, http.StatusOK, st)
}

// OpenToday opens (or closes again) answers for the rest of today, by the
// server's own date, so a parent in another time zone can't get it wrong.
func (h *WallAIHandler) OpenToday(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Open bool `json:"open"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	day := ""
	if body.Open {
		day = h.now().Format(model.DateFormat)
	}
	if err := h.store.SetSetting(r.Context(), settingWallRevealOpen, day); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save")
		return
	}
	writeJSON(w, http.StatusOK, h.snapshot(r.Context(), h.now()))
}

// ---- writing ----

// WriteNow rewrites today's summary and coach notes and fills in anything
// missing. Parents only.
func (h *WallAIHandler) WriteNow(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), wallRunTimeout)
	defer cancel()
	writeJSON(w, http.StatusOK, h.Run(ctx, h.now(), true))
}

// Run writes today's text. force rewrites the summary and coach notes even
// when they exist; the word and fun are only filled in when missing.
func (h *WallAIHandler) Run(ctx context.Context, now time.Time, force bool) model.WallRunResult {
	h.mu.Lock()
	defer h.mu.Unlock()
	day := now.Format(model.DateFormat)
	res := model.WallRunResult{Summary: "off", Word: "off", Fun: "off"}
	ai := h.ai.AI()

	wantSummary, wantCoach := h.on(ctx, settingWallSummary), h.on(ctx, settingWallCoach)
	if wantSummary || wantCoach {
		_, haveSummary, _ := h.store.GetWallDaily(ctx, wallKindSummary, "", day)
		switch {
		case ai == nil:
			res.Summary = "no_ai"
		case haveSummary && !force:
			res.Summary = "kept"
		default:
			res.Summary, res.Error = h.writeNotes(ctx, ai, now, wantSummary, wantCoach)
		}
	}

	h.writeFunPart(ctx, ai, now, &res)
	return res
}

// runBundled is the daily write with automatic writing off: the word and
// the joke or riddle from the bundled list (no AI call), no notes.
func (h *WallAIHandler) runBundled(ctx context.Context, now time.Time) model.WallRunResult {
	h.mu.Lock()
	defer h.mu.Unlock()
	res := model.WallRunResult{Summary: "off", Word: "off", Fun: "off"}
	h.writeFunPart(ctx, nil, now, &res)
	return res
}

// rewriteNotes is a later auto-write time of the day: a fresh note and
// coach notes; the word and joke stay. It doesn't use the Regenerate limit.
func (h *WallAIHandler) rewriteNotes(ctx context.Context, now time.Time) model.WallRunResult {
	h.mu.Lock()
	defer h.mu.Unlock()
	res := model.WallRunResult{Summary: "off", Word: "kept", Fun: "kept"}
	wantSummary, wantCoach := h.on(ctx, settingWallSummary), h.on(ctx, settingWallCoach)
	if !wantSummary && !wantCoach {
		return res
	}
	ai := h.ai.AI()
	if ai == nil {
		res.Summary = "no_ai"
		return res
	}
	res.Summary, res.Error = h.writeNotes(ctx, ai, now, wantSummary, wantCoach)
	return res
}

// writeFunPart writes the day's word and joke or riddle if they're missing.
func (h *WallAIHandler) writeFunPart(ctx context.Context, ai *llm.Client, now time.Time, res *model.WallRunResult) {
	day := now.Format(model.DateFormat)
	wantWord := h.on(ctx, settingWallWord)
	kind := kindFor(h.funMode(ctx), now)
	_, haveWord, _ := h.store.GetWallDaily(ctx, wallKindWord, "", day)
	_, haveFun, _ := h.store.GetWallDaily(ctx, wallKindFun, "", day)
	needWord, needFun := wantWord && !haveWord, kind != "" && !haveFun
	if needWord || needFun {
		wordRes, funRes := h.writeFun(ctx, ai, day, needWord, kindIf(needFun, kind))
		if needWord {
			res.Word = wordRes
		}
		if needFun {
			res.Fun = funRes
		}
	} else {
		if wantWord {
			res.Word = "kept"
		}
		if kind != "" {
			res.Fun = "kept"
		}
	}
}

func kindIf(ok bool, kind string) string {
	if ok {
		return kind
	}
	return ""
}

// writeNotes asks for the summary and coach notes. Nothing is stored when
// the request fails or its reply can't be used.
func (h *WallAIHandler) writeNotes(ctx context.Context, ai *llm.Client, now time.Time, wantSummary, wantCoach bool) (string, string) {
	in, ok := h.buildInput(ctx, now)
	if !ok {
		return "no_people", ""
	}
	notes, err := ai.WallNotes(ctx, in, wantSummary)
	if err != nil {
		log.Printf("wall: summary failed: %v", err)
		return "failed", "The AI could not write today's note."
	}
	day := now.Format(model.DateFormat)
	if wantSummary {
		_ = h.store.PutWallDaily(ctx, wallKindSummary, "", day, notes.Summary, wallAISource, notes.Usage.Total())
	}
	if wantCoach {
		// A rewrite replaces everyone's note, so a person the new reply left
		// out doesn't keep an older one.
		_ = h.store.DeleteWallKindDay(ctx, wallKindCoach, day)
		for _, p := range in.People {
			if note := notes.Coach[p.ID]; note != "" {
				_ = h.store.PutWallDaily(ctx, wallKindCoach, strconv.FormatInt(p.ID, 10), day, note, wallAISource, 0)
			}
		}
	}
	log.Printf("wall: wrote summary and %d coach notes (%d tokens)", len(notes.Coach), notes.Usage.Total())
	return "written", ""
}

// buildInput gathers counts, streaks and (if allowed) event titles.
func (h *WallAIHandler) buildInput(ctx context.Context, now time.Time) (llm.WallInput, bool) {
	day := now.Format(model.DateFormat)
	in := llm.WallInput{Weekday: now.Weekday().String(), Date: now.Format("January 2"), TimeNote: partOfDay(now)}
	users, err := h.store.ListUsers(ctx)
	if err != nil {
		return in, false
	}
	for _, u := range users {
		if u.Paused {
			continue
		}
		chores, err := h.store.GetScheduledChoresForUser(ctx, u.ID, []string{day}, now)
		if err != nil {
			continue
		}
		p := llm.WallPerson{ID: u.ID, Name: firstName(u.Name)}
		for _, c := range chores {
			if !model.CountsTowardDay(c.Category) {
				continue
			}
			p.Total++
			if c.Completed {
				p.Done++
			}
		}
		if p.Total == 0 {
			continue
		}
		if st, err := h.store.GetUserStreak(ctx, u.ID); err == nil {
			p.Streak = st.CurrentStreak
		}
		in.People = append(in.People, p)
	}
	if len(in.People) == 0 {
		return in, false
	}
	if h.calendar != nil {
		titles := h.setting(ctx, settingWallTitles, "false") == "true"
		if view, err := h.calendar.View(ctx, nil); err == nil {
			in.Events = wallEvents(view.Events, now, titles)
		}
	}
	return in, true
}

func partOfDay(t time.Time) string {
	switch h := t.Hour(); {
	case h < 12:
		return "morning"
	case h < 17:
		return "afternoon"
	}
	return "evening"
}

func firstName(name string) string {
	if f := strings.Fields(name); len(f) > 0 {
		return f[0]
	}
	return name
}

// wallEvents keeps today's and tomorrow's events (at most eight).
func wallEvents(events []model.CalendarEvent, now time.Time, titles bool) []llm.WallEvent {
	today := now.Format(model.DateFormat)
	tomorrow := now.AddDate(0, 0, 1).Format(model.DateFormat)
	var out []llm.WallEvent
	for _, e := range events {
		var label, when string
		var date string
		if e.AllDay {
			date, when = e.StartDate, "all day"
			if e.StartDate <= today && today <= e.EndDate {
				date = today
			}
		} else if e.Start != nil {
			start := e.Start.In(now.Location())
			date, when = start.Format(model.DateFormat), start.Format("3:04 PM")
		} else {
			continue
		}
		switch date {
		case today:
			label = "today"
		case tomorrow:
			label = "tomorrow"
		default:
			continue
		}
		ev := llm.WallEvent{Day: label, When: when}
		if titles {
			ev.Title = e.Title
		}
		out = append(out, ev)
		if len(out) == 8 {
			break
		}
	}
	return out
}

// writeFun stores today's word and/or fun, from the AI when it answers and
// from the bundled list when it doesn't. It returns how each went.
func (h *WallAIHandler) writeFun(ctx context.Context, ai *llm.Client, day string, wantWord bool, kind string) (wordRes, funRes string) {
	var word *model.WallWord
	var fun *model.WallFun
	tokens := 0
	source := wallFallbackSource
	if ai != nil {
		req := llm.FunRequest{Word: wantWord, Kind: kind}
		if wantWord {
			req.AvoidWords = h.recent(ctx, "word")
		}
		if kind == "joke" {
			req.AvoidJokes = h.recent(ctx, "joke")
		}
		if kind == "riddle" {
			req.AvoidRiddles = h.recent(ctx, "riddle")
		}
		got, err := ai.WallFun(ctx, req)
		if err != nil {
			log.Printf("wall: word/joke failed, using the bundled list: %v", err)
		} else {
			tokens, source = got.Usage.Total(), wallAISource
			if got.Word != nil {
				if seen, _ := h.store.WallHistoryHas(ctx, "word", got.Word.Word); !seen {
					word = &model.WallWord{Word: got.Word.Word, Part: got.Word.Part, Meaning: got.Word.Meaning, Example: got.Word.Example}
				}
			}
			if got.Joke != nil {
				if seen, _ := h.store.WallHistoryHas(ctx, got.Joke.Kind, got.Joke.Text); !seen {
					fun = &model.WallFun{Kind: got.Joke.Kind, Text: got.Joke.Text, Answer: got.Joke.Answer}
				}
			}
		}
	}
	wordSrc, funSrc := source, source
	if wantWord && word == nil {
		word, wordSrc = h.bundledWord(ctx), wallFallbackSource
	}
	if kind != "" && fun == nil {
		fun, funSrc = h.bundledFun(ctx, kind), wallFallbackSource
	}
	wordRes, funRes = "off", "off"
	if wantWord {
		wordRes = h.saveWord(ctx, day, word, wordSrc, tokens)
	}
	if kind != "" {
		funRes = h.saveFun(ctx, day, fun, funSrc, tokens)
	}
	return wordRes, funRes
}

func (h *WallAIHandler) recent(ctx context.Context, kind string) []string {
	items, _ := h.store.RecentWallHistory(ctx, kind, wallHistoryForPrompt)
	return items
}

func (h *WallAIHandler) saveWord(ctx context.Context, day string, w *model.WallWord, source string, tokens int) string {
	if w == nil {
		return "failed"
	}
	b, _ := json.Marshal(w)
	if err := h.store.PutWallDaily(ctx, wallKindWord, "", day, string(b), source, tokens); err != nil {
		return "failed"
	}
	_, _ = h.store.AddWallHistory(ctx, "word", w.Word, day)
	return source
}

func (h *WallAIHandler) saveFun(ctx context.Context, day string, f *model.WallFun, source string, tokens int) string {
	if f == nil {
		return "failed"
	}
	list := h.funToday(ctx, day)
	if len(list) == 0 {
		// Keep the one shown before the list existed (a day written by an
		// older version), so it doesn't vanish from ◀.
		if row, ok, _ := h.store.GetWallDaily(ctx, wallKindFun, "", day); ok {
			var prev model.WallFun
			if json.Unmarshal([]byte(row.Payload), &prev) == nil && prev.Text != "" {
				list = append(list, prev)
			}
		}
	}
	b, _ := json.Marshal(f)
	if err := h.store.PutWallDaily(ctx, wallKindFun, "", day, string(b), source, tokens); err != nil {
		return "failed"
	}
	_, _ = h.store.AddWallHistory(ctx, f.Kind, f.Text, day)
	h.putFunToday(ctx, day, append(list, *f))
	return source
}

// putFunToday saves the day's jokes and riddles, so the wall can step back
// through them. The row is keyed by day: a new list starts at the family's
// midnight, and old ones are pruned with the rest of wall_daily.
func (h *WallAIHandler) putFunToday(ctx context.Context, day string, list []model.WallFun) {
	if len(list) > maxFunToday {
		list = list[len(list)-maxFunToday:]
	}
	b, _ := json.Marshal(list)
	_ = h.store.PutWallDaily(ctx, wallKindFunToday, "", day, string(b), wallFallbackSource, 0)
}

// bundledWord picks a word not shown before, starting over if all were.
func (h *WallAIHandler) bundledWord(ctx context.Context) *model.WallWord {
	if len(h.lists.Words) == 0 {
		return nil
	}
	for attempt := 0; attempt < 2; attempt++ {
		var pool []wallfun.Word
		for _, w := range h.lists.Words {
			if seen, _ := h.store.WallHistoryHas(ctx, "word", w.Word); !seen {
				pool = append(pool, w)
			}
		}
		if len(pool) > 0 {
			w := pool[rand.IntN(len(pool))]
			return &model.WallWord{Word: w.Word, Part: w.Part, Meaning: w.Meaning, Example: w.Example}
		}
		_ = h.store.ClearWallHistory(ctx, "word")
	}
	return nil
}

func (h *WallAIHandler) bundledFun(ctx context.Context, kind string) *model.WallFun {
	for attempt := 0; attempt < 2; attempt++ {
		var pool []model.WallFun
		if kind == "joke" {
			for _, j := range h.lists.Jokes {
				setup, punchline := splitJoke(j.Text)
				if punchline == "" {
					continue // nothing to hold back while answers are locked
				}
				if seen, _ := h.store.WallHistoryHas(ctx, "joke", setup); !seen {
					pool = append(pool, model.WallFun{Kind: "joke", Text: setup, Answer: punchline})
				}
			}
		} else {
			for _, q := range h.lists.Riddles {
				if seen, _ := h.store.WallHistoryHas(ctx, "riddle", q.Question); !seen {
					pool = append(pool, model.WallFun{Kind: "riddle", Text: q.Question, Answer: q.Answer})
				}
			}
		}
		if len(pool) > 0 {
			f := pool[rand.IntN(len(pool))]
			return &f
		}
		_ = h.store.ClearWallHistory(ctx, kind)
	}
	return nil
}

// ---- New one ----

// NewOne swaps in another joke or riddle. On the wall (no sign-in) it is
// limited per day; a parent's own request is not.
func (h *WallAIHandler) NewOne(w http.ResponseWriter, r *http.Request) { h.newOne(w, r, true) }

// NewOneParent is NewOne without the daily limit.
func (h *WallAIHandler) NewOneParent(w http.ResponseWriter, r *http.Request) { h.newOne(w, r, false) }

func (h *WallAIHandler) newOne(w http.ResponseWriter, r *http.Request, limited bool) {
	ctx, cancel := context.WithTimeout(r.Context(), wallRunTimeout)
	defer cancel()
	now := h.now()
	day := now.Format(model.DateFormat)
	mode := h.funMode(ctx)
	if mode == "off" {
		writeError(w, http.StatusBadRequest, "jokes and riddles are switched off")
		return
	}
	// A kid's request takes its slot before any paid call and gives it back
	// if nothing was found, so a failing save can't make the limit useless.
	if limited && !h.reserveNew(ctx, day) {
		writeError(w, http.StatusTooManyRequests, "That's enough new ones for today. Try again tomorrow!")
		return
	}
	// One generation at a time; a request that finds one running doesn't queue
	// up behind it (each would be another paid call).
	if !h.mu.TryLock() {
		if limited {
			h.refundNew(ctx, day)
		}
		writeError(w, http.StatusConflict, "Busy writing today's text. Try again in a minute.")
		return
	}
	defer h.mu.Unlock()
	kind := mode
	if mode == "alternate" {
		kind = kindFor("alternate", now)
		if row, ok, _ := h.store.GetWallDaily(ctx, wallKindFun, "", day); ok {
			var cur model.WallFun
			if json.Unmarshal([]byte(row.Payload), &cur) == nil && cur.Kind == kind {
				kind = map[string]string{"joke": "riddle", "riddle": "joke"}[kind] // swap to the other kind
			}
		}
	}
	if _, fun := h.writeFunOnly(ctx, day, kind); fun == "failed" {
		if limited {
			h.refundNew(ctx, day)
		}
		writeError(w, http.StatusInternalServerError, "could not find a new one")
		return
	}
	writeJSON(w, http.StatusOK, h.snapshot(ctx, now))
}

func (h *WallAIHandler) writeFunOnly(ctx context.Context, day, kind string) (string, string) {
	return h.writeFun(ctx, h.ai.AI(), day, false, kind)
}

// dayCount reads a "date:n" counter; it is 0 on any other day.
func (h *WallAIHandler) dayCount(ctx context.Context, key, day string) int {
	v, _ := h.store.GetSetting(ctx, key)
	d, n, ok := strings.Cut(v, ":")
	if !ok || d != day {
		return 0
	}
	c, _ := strconv.Atoi(n)
	return c
}

// dailyLimit reads a per-day limit setting (0 to maxWallDailyLimit).
func (h *WallAIHandler) dailyLimit(ctx context.Context, key string, def int) int {
	v, _ := h.store.GetSetting(ctx, key)
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n < 0 {
		return def
	}
	return min(n, maxWallDailyLimit)
}

// reserve takes one of the day's slots on a counter, if any are left.
func (h *WallAIHandler) reserve(ctx context.Context, key, day string, limit int) bool {
	h.capMu.Lock()
	defer h.capMu.Unlock()
	n := h.dayCount(ctx, key, day)
	if n >= limit {
		return false
	}
	return h.store.SetSetting(ctx, key, fmt.Sprintf("%s:%d", day, n+1)) == nil
}

// refund gives a slot back after the request it was taken for failed.
func (h *WallAIHandler) refund(ctx context.Context, key, day string) {
	// The request may have been cancelled (client gone, timeout) by the time
	// it failed; the slot must still come back.
	ctx = context.WithoutCancel(ctx)
	h.capMu.Lock()
	defer h.capMu.Unlock()
	if n := h.dayCount(ctx, key, day); n > 0 {
		_ = h.store.SetSetting(ctx, key, fmt.Sprintf("%s:%d", day, n-1))
	}
}

// reserveNew takes one of the day's New-one slots, if any are left.
func (h *WallAIHandler) reserveNew(ctx context.Context, day string) bool {
	return h.reserve(ctx, settingWallNewCount, day, h.dailyLimit(ctx, settingWallNewPerDay, defaultKidNewPerDay))
}

func (h *WallAIHandler) refundNew(ctx context.Context, day string) {
	h.refund(ctx, settingWallNewCount, day)
}

// ---- Regenerate (the wall) ----

func (h *WallAIHandler) rewritesLeft(ctx context.Context, day string) int {
	limit := h.dailyLimit(ctx, settingWallRewrites, defaultRewritesPerDay)
	return max(0, limit-h.dayCount(ctx, settingWallRewriteUsed, day))
}

// RegenerateSummary rewrites today's wall note only (not the coach notes,
// word or joke). The wall runs signed out, so anyone at it may ask, within a
// per-day household limit; a parent's unlimited rewrite is Write now in
// Manage. The admin route uses the same limit.
func (h *WallAIHandler) RegenerateSummary(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), wallRunTimeout)
	defer cancel()
	now := h.now()
	day := now.Format(model.DateFormat)
	if !h.on(ctx, settingWallSummary) {
		writeError(w, http.StatusBadRequest, "the daily wall note is switched off")
		return
	}
	ai := h.ai.AI()
	if ai == nil {
		writeError(w, http.StatusBadRequest, "no AI connection is set up")
		return
	}
	// The slot is taken before the paid call and given back if it fails.
	if !h.reserve(ctx, settingWallRewriteUsed, day, h.dailyLimit(ctx, settingWallRewrites, defaultRewritesPerDay)) {
		writeError(w, http.StatusTooManyRequests, "No rewrites left today. The note can be rewritten again tomorrow.")
		return
	}
	if !h.mu.TryLock() {
		h.refund(ctx, settingWallRewriteUsed, day)
		writeError(w, http.StatusConflict, "Busy writing today's text. Try again in a minute.")
		return
	}
	defer h.mu.Unlock()
	// With nothing written yet today (automatic writing off), this is the
	// day's first write, so the coach notes come with it.
	_, haveNote, _ := h.store.GetWallDaily(ctx, wallKindSummary, "", day)
	switch res, _ := h.writeNotes(ctx, ai, now, true, !haveNote && h.on(ctx, settingWallCoach)); res {
	case "written":
	case "no_people":
		h.refund(ctx, settingWallRewriteUsed, day)
		writeError(w, http.StatusBadRequest, "Nobody has chores today, so there is nothing to write about.")
		return
	default:
		h.refund(ctx, settingWallRewriteUsed, day)
		writeError(w, http.StatusBadGateway, "The AI couldn't rewrite the note. Try again in a minute.")
		return
	}
	writeJSON(w, http.StatusOK, model.WallRegenerateResult{Wall: h.snapshot(ctx, now), RewritesLeft: h.rewritesLeft(ctx, day)})
}

// ---- schedule ----

// Start writes the day's text at the set time (default 6:30 AM). If the
// server was off then, it writes once when it comes back later that day.
// A failed run is not retried; a parent can use "Write it now". Blocks
// until ctx ends.
func (h *WallAIHandler) Start(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		h.RunIfDue(ctx, h.now())
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// RunIfDue runs the write for the latest auto-write time that has passed
// today, once per time. The first of the day writes everything; later ones
// rewrite the note and coach notes only. If the server was off at several
// times, only the latest runs. With automatic writing off, the word and the
// joke or riddle still come from the bundled list once a day.
func (h *WallAIHandler) RunIfDue(ctx context.Context, now time.Time) bool {
	day := now.Format(model.DateFormat)
	times := h.wallTimes(ctx)
	tried, _ := h.store.GetSetting(ctx, settingWallAttemptDay) // "day", "day HH:MM" or "day off"
	triedDay, triedSlot, _ := strings.Cut(tried, " ")
	runCtx, cancel := context.WithTimeout(ctx, wallRunTimeout)
	defer cancel()
	if len(times) == 0 {
		if triedDay == day {
			return false
		}
		_ = h.store.SetSetting(ctx, settingWallAttemptDay, day+" "+wallTimesOff)
		res := h.runBundled(runCtx, now)
		log.Printf("wall: daily write (auto-write off): word=%s fun=%s", res.Word, res.Fun)
		_ = h.store.PruneWallDaily(ctx, now.AddDate(0, 0, -wallDailyRetentionDays).Format(model.DateFormat))
		return true
	}
	nowMin, slot := now.Hour()*60+now.Minute(), -1
	for _, m := range times {
		if m <= nowMin {
			slot = m
		}
	}
	if slot < 0 {
		return false
	}
	first := triedDay != day || triedSlot == wallTimesOff
	if !first {
		done := times[0] // an old "day" record: the day's first time ran
		if triedSlot != "" {
			hr, mn := hhmm(triedSlot, defaultWallTime)
			done = hr*60 + mn
		}
		if done >= slot {
			return false
		}
	}
	_ = h.store.SetSetting(ctx, settingWallAttemptDay, fmt.Sprintf("%s %02d:%02d", day, slot/60, slot%60))
	if first {
		res := h.Run(runCtx, now, false)
		log.Printf("wall: daily write: summary=%s word=%s fun=%s", res.Summary, res.Word, res.Fun)
		_ = h.store.PruneWallDaily(ctx, now.AddDate(0, 0, -wallDailyRetentionDays).Format(model.DateFormat))
	} else {
		res := h.rewriteNotes(runCtx, now)
		log.Printf("wall: auto rewrite at %02d:%02d: summary=%s", slot/60, slot%60, res.Summary)
	}
	return true
}
