package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/liftedkilt/openchore/internal/llm"
	"github.com/liftedkilt/openchore/internal/model"
)

// wallFake is an OpenAI-compatible chat server for the wall page: it
// remembers what it was sent and answers with whatever reply is set.
type wallFake struct {
	server *httptest.Server
	mu     sync.Mutex
	reply  string
	status int
	bodies []string
}

func newWallFake(t *testing.T) *wallFake {
	t.Helper()
	f := &wallFake{status: http.StatusOK}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		defer f.mu.Unlock()
		f.bodies = append(f.bodies, string(b))
		if f.status != http.StatusOK {
			http.Error(w, "boom", f.status)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": f.reply}}},
			"usage":   map[string]int{"prompt_tokens": 300, "completion_tokens": 100},
		})
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *wallFake) set(reply string, status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reply, f.status = reply, status
}

func (f *wallFake) sent() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.bodies...)
}

func wallEnv(t *testing.T, withAI bool) (*testEnv, *wallFake, int) {
	t.Helper()
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Maya Rivers")
	env.createScheduledChore(t, "Secret chore title", kid, map[string]any{"category": "required"})
	f := newWallFake(t)
	if withAI {
		env.reports.SetAI(llm.New(f.server.URL+"/v1", "", "test-model"))
	}
	return env, f, kid
}

func getWall(t *testing.T, env *testEnv) model.WallAI {
	t.Helper()
	var out model.WallAI
	decodeBody(t, env.expectStatus(t, "GET", "/api/wall-ai", nil, nil, http.StatusOK), &out)
	return out
}

func TestWallAI_WritesSummaryAndCoachWithoutPrivateDetails(t *testing.T) {
	env, f, kid := wallEnv(t, true)
	env.setSetting(t, "wallai_word", "false")
	env.setSetting(t, "wallai_fun", "off")
	f.set(fmt.Sprintf(`Sure! {"summary":"Maya has one chore today.","coach":{"%d":"Nice start, Maya!"}}`, kid), 200)

	var res map[string]string
	decodeBody(t, env.expectStatus(t, "POST", "/api/admin/wall-ai/write", nil, adminHeaders(), http.StatusOK), &res)
	if res["summary"] != "written" {
		t.Fatalf("summary result = %q, want written", res["summary"])
	}
	if got := getWall(t, env).Summary; got != "Maya has one chore today." {
		t.Fatalf("summary = %q", got)
	}
	var coach map[string]string
	decodeBody(t, env.expectStatus(t, "GET", "/api/me/coach", nil, childHeaders(kid), http.StatusOK), &coach)
	if coach["note"] != "Nice start, Maya!" {
		t.Fatalf("coach = %q", coach["note"])
	}
	sent := strings.Join(f.sent(), "\n")
	if !strings.Contains(sent, "Maya") || strings.Contains(sent, "Rivers") {
		t.Fatalf("should send first name only: %s", sent)
	}
	if strings.Contains(sent, "Secret chore title") {
		t.Fatalf("prompt contains a chore title: %s", sent)
	}
}

func TestWallAI_FailureShowsNoSummaryAndRunsOnlyOncePerDay(t *testing.T) {
	env, f, _ := wallEnv(t, true)
	f.set("", http.StatusInternalServerError)
	h := env.reports.WallAI()
	now := time.Now()
	morning := time.Date(now.Year(), now.Month(), now.Day(), 6, 29, 0, 0, now.Location())
	if h.RunIfDue(t.Context(), morning) {
		t.Fatal("ran before 6:30")
	}
	after := time.Date(now.Year(), now.Month(), now.Day(), 6, 31, 0, 0, now.Location())
	if !h.RunIfDue(t.Context(), after) {
		t.Fatal("did not run after 6:30")
	}
	if h.RunIfDue(t.Context(), after.Add(time.Hour)) {
		t.Fatal("retried a failed run")
	}
	out := getWall(t, env)
	if out.Summary != "" {
		t.Fatalf("summary shown after a failure: %q", out.Summary)
	}
	if out.Word == nil || out.Word.Word == "" || out.Fun == nil || out.Fun.Text == "" {
		t.Fatalf("word and fun should fall back to the bundled list: %+v", out)
	}
}

func TestWallAI_NoAIStillGivesBundledWordAndFun(t *testing.T) {
	env, _, _ := wallEnv(t, false)
	env.setSetting(t, "wallai_fun", "riddle")
	var res map[string]string
	decodeBody(t, env.expectStatus(t, "POST", "/api/admin/wall-ai/write", nil, adminHeaders(), http.StatusOK), &res)
	if res["summary"] != "no_ai" {
		t.Fatalf("summary = %q, want no_ai", res["summary"])
	}
	out := getWall(t, env)
	if out.Summary != "" || out.Word == nil || out.Fun == nil || out.Fun.Kind != "riddle" {
		t.Fatalf("unexpected wall: %+v", out)
	}
}

func TestWallAI_AnswersStayOnServerWhileLocked(t *testing.T) {
	env, _, _ := wallEnv(t, false)
	env.setSetting(t, "wallai_fun", "riddle")
	env.setSetting(t, "wallai_reveal", "parent")
	env.expectStatus(t, "POST", "/api/admin/wall-ai/write", nil, adminHeaders(), http.StatusOK)

	out := getWall(t, env)
	if out.RevealOpen || out.Fun == nil || out.Fun.Answer != "" {
		t.Fatalf("answer leaked while locked: %+v", out)
	}
	env.expectStatus(t, "PUT", "/api/admin/wall-ai/open-today", map[string]any{"open": true}, adminHeaders(), http.StatusOK)
	out = getWall(t, env)
	if !out.RevealOpen || out.Fun.Answer == "" {
		t.Fatalf("answer missing once a parent opened it: %+v", out)
	}
	env.setSetting(t, "wallai_reveal", "time")
	env.setSetting(t, "wallai_reveal_time", "23:59")
	if now := time.Now(); now.Hour()*60+now.Minute() < 23*60+59 {
		if out = getWall(t, env); out.RevealOpen || out.Fun.Answer != "" {
			t.Fatalf("answer shown before the set time: %+v", out)
		}
	}
}

func TestWallAI_NewOneIsLimitedForKidsAndNeverRepeats(t *testing.T) {
	env, _, _ := wallEnv(t, false)
	env.setSetting(t, "wallai_fun", "joke")
	seen := map[string]bool{}
	for i := 0; i < 5; i++ {
		var out model.WallAI
		decodeBody(t, env.expectStatus(t, "POST", "/api/wall-ai/new", nil, nil, http.StatusOK), &out)
		if seen[out.Fun.Text] {
			t.Fatalf("repeated joke %q", out.Fun.Text)
		}
		seen[out.Fun.Text] = true
	}
	env.expectStatus(t, "POST", "/api/wall-ai/new", nil, nil, http.StatusTooManyRequests)
	for i := 0; i < 8; i++ { // parents have no limit
		var out model.WallAI
		decodeBody(t, env.expectStatus(t, "POST", "/api/admin/wall-ai/new", nil, adminHeaders(), http.StatusOK), &out)
		if seen[out.Fun.Text] {
			t.Fatalf("repeated joke %q", out.Fun.Text)
		}
		seen[out.Fun.Text] = true
	}
	env.setSetting(t, "wallai_fun", "off")
	env.expectStatus(t, "POST", "/api/admin/wall-ai/new", nil, adminHeaders(), http.StatusBadRequest)
}

func TestWallAI_AIRepeatIsReplacedFromBundle(t *testing.T) {
	env, f, _ := wallEnv(t, true)
	env.setSetting(t, "wallai_summary", "false")
	env.setSetting(t, "wallai_coach", "false")
	env.setSetting(t, "wallai_word", "false")
	env.setSetting(t, "wallai_fun", "joke")
	f.set(`{"joke":{"setup":"Why did the chicken cross the road?","punchline":"To get to the other side."}}`, 200)
	var first, second model.WallAI
	decodeBody(t, env.expectStatus(t, "POST", "/api/admin/wall-ai/new", nil, adminHeaders(), http.StatusOK), &first)
	decodeBody(t, env.expectStatus(t, "POST", "/api/admin/wall-ai/new", nil, adminHeaders(), http.StatusOK), &second)
	if first.Fun.Text != "Why did the chicken cross the road?" {
		t.Fatalf("first = %q", first.Fun.Text)
	}
	if second.Fun.Text == first.Fun.Text {
		t.Fatal("the AI repeated a joke and it was shown again")
	}
}

func TestWallAI_CoachNeedsASession(t *testing.T) {
	env, _, _ := wallEnv(t, false)
	env.expectStatus(t, "GET", "/api/me/coach", nil, nil, http.StatusUnauthorized)
	env.expectStatus(t, "POST", "/api/admin/wall-ai/write", nil, nil, http.StatusUnauthorized)
}

func TestWallAI_JokePunchlineWaitsWhileLocked(t *testing.T) {
	env, f, _ := wallEnv(t, true)
	for _, k := range []string{"wallai_summary", "wallai_coach", "wallai_word"} {
		env.setSetting(t, k, "false")
	}
	env.setSetting(t, "wallai_fun", "joke")
	env.setSetting(t, "wallai_reveal", "parent")
	f.set(`{"joke":{"setup":"Why did the pencil go to school?","punchline":"To get sharp."}}`, 200)
	env.expectStatus(t, "POST", "/api/admin/wall-ai/write", nil, adminHeaders(), http.StatusOK)
	out := getWall(t, env)
	if out.Fun == nil || out.Fun.Text != "Why did the pencil go to school?" || out.Fun.Answer != "" || !out.Fun.HasAnswer {
		t.Fatalf("punchline leaked or joke not split: %+v", out.Fun)
	}
	env.expectStatus(t, "PUT", "/api/admin/wall-ai/open-today", map[string]any{"open": true}, adminHeaders(), http.StatusOK)
	if out = getWall(t, env); out.Fun.Answer != "To get sharp." {
		t.Fatalf("punchline = %q", out.Fun.Answer)
	}
}

func TestWallAI_OpenTodayCanBeClosedAgain(t *testing.T) {
	env, _, _ := wallEnv(t, false)
	env.setSetting(t, "wallai_reveal", "parent")
	env.expectStatus(t, "PUT", "/api/admin/wall-ai/open-today", map[string]any{"open": true}, adminHeaders(), http.StatusOK)
	if !getWall(t, env).RevealOpen {
		t.Fatal("answers should be open")
	}
	env.expectStatus(t, "PUT", "/api/admin/wall-ai/open-today", map[string]any{"open": false}, adminHeaders(), http.StatusOK)
	if getWall(t, env).RevealOpen {
		t.Fatal("answers should be locked again")
	}
	env.expectStatus(t, "PUT", "/api/admin/wall-ai/open-today", map[string]any{"open": true}, nil, http.StatusUnauthorized)
}

func TestWallAI_ForcedRewriteReplacesCoachNotes(t *testing.T) {
	env, f, kid := wallEnv(t, true)
	env.setSetting(t, "wallai_word", "false")
	env.setSetting(t, "wallai_fun", "off")
	f.set(fmt.Sprintf(`{"summary":"One.","coach":{"%d":"First note"}}`, kid), 200)
	env.expectStatus(t, "POST", "/api/admin/wall-ai/write", nil, adminHeaders(), http.StatusOK)
	f.set(`{"summary":"Two.","coach":{}}`, 200)
	env.expectStatus(t, "POST", "/api/admin/wall-ai/write", nil, adminHeaders(), http.StatusOK)
	var coach map[string]string
	decodeBody(t, env.expectStatus(t, "GET", "/api/me/coach", nil, childHeaders(kid), http.StatusOK), &coach)
	if coach["note"] != "" {
		t.Fatalf("old coach note survived a rewrite: %q", coach["note"])
	}
}

func TestWallAI_CoachNotesWorkWithSummaryOff(t *testing.T) {
	env, f, kid := wallEnv(t, true)
	env.setSetting(t, "wallai_summary", "false")
	env.setSetting(t, "wallai_word", "false")
	env.setSetting(t, "wallai_fun", "off")
	f.set(fmt.Sprintf(`{"coach":{"%d":"Keep going!"}}`, kid), 200)
	env.expectStatus(t, "POST", "/api/admin/wall-ai/write", nil, adminHeaders(), http.StatusOK)
	var coach map[string]string
	decodeBody(t, env.expectStatus(t, "GET", "/api/me/coach", nil, childHeaders(kid), http.StatusOK), &coach)
	if coach["note"] != "Keep going!" {
		t.Fatalf("coach = %q", coach["note"])
	}
}

func TestWallAI_NewOneLimitIsAHouseholdSetting(t *testing.T) {
	env, _, _ := wallEnv(t, false)
	env.setSetting(t, "wallai_fun", "joke")
	env.setSetting(t, "wallai_new_per_day", "2")
	for i := 0; i < 2; i++ {
		env.expectStatus(t, "POST", "/api/wall-ai/new", nil, nil, http.StatusOK)
	}
	env.expectStatus(t, "POST", "/api/wall-ai/new", nil, nil, http.StatusTooManyRequests)
	env.expectStatus(t, "POST", "/api/admin/wall-ai/new", nil, adminHeaders(), http.StatusOK) // parents: no limit

	env.setSetting(t, "wallai_new_per_day", "0")
	env.expectStatus(t, "POST", "/api/wall-ai/new", nil, nil, http.StatusTooManyRequests)
	for _, bad := range []string{"lots", "-1", "51"} {
		env.expectStatus(t, "PUT", "/api/admin/settings/wallai_new_per_day", map[string]string{"value": bad}, adminHeaders(), http.StatusBadRequest)
	}
}

func wallStatus(t *testing.T, env *testEnv) map[string]any {
	t.Helper()
	var st map[string]any
	decodeBody(t, env.expectStatus(t, "GET", "/api/admin/wall-ai", nil, adminHeaders(), http.StatusOK), &st)
	return st
}

func TestWallAI_RegenerateRewritesOnlyTheSummary(t *testing.T) {
	env, f, kid := wallEnv(t, true)
	env.setSetting(t, "wallai_word", "false")
	env.setSetting(t, "wallai_fun", "riddle")
	f.set(fmt.Sprintf(`{"summary":"One.","coach":{"%d":"First note"}}`, kid), 200)
	env.expectStatus(t, "POST", "/api/admin/wall-ai/write", nil, adminHeaders(), http.StatusOK)
	before := getWall(t, env)
	if before.Fun == nil {
		t.Fatal("no riddle written")
	}
	if left := wallStatus(t, env)["summary_rewrites_left"]; left != float64(3) {
		t.Fatalf("default rewrites left = %v, want 3", left)
	}

	f.set(`{"summary":"Two.","coach":{}}`, 200)
	var res model.WallRegenerateResult
	decodeBody(t, env.expectStatus(t, "POST", "/api/admin/wall-ai/summary/regenerate", nil, adminHeaders(), http.StatusOK), &res)
	if res.Wall.Summary != "Two." || res.RewritesLeft != 2 {
		t.Fatalf("regenerate = %q, %d left", res.Wall.Summary, res.RewritesLeft)
	}
	if res.Wall.Fun == nil || res.Wall.Fun.Text != before.Fun.Text {
		t.Fatalf("regenerate changed the riddle: %+v", res.Wall.Fun)
	}
	var coach map[string]string
	decodeBody(t, env.expectStatus(t, "GET", "/api/me/coach", nil, childHeaders(kid), http.StatusOK), &coach)
	if coach["note"] != "First note" {
		t.Fatalf("regenerate touched coach notes: %q", coach["note"])
	}
}

func TestWallAI_RegenerateLimitAndRefund(t *testing.T) {
	env, f, _ := wallEnv(t, true)
	env.setSetting(t, "wallai_word", "false")
	env.setSetting(t, "wallai_fun", "off")
	env.setSetting(t, "wallai_summary_rewrites_per_day", "1")

	// A failed AI call gives its slot back.
	f.set("", http.StatusInternalServerError)
	env.expectStatus(t, "POST", "/api/admin/wall-ai/summary/regenerate", nil, adminHeaders(), http.StatusBadGateway)
	if left := wallStatus(t, env)["summary_rewrites_left"]; left != float64(1) {
		t.Fatalf("rewrites left after a failure = %v, want 1", left)
	}
	f.set(`{"summary":"Fresh."}`, 200)
	env.expectStatus(t, "POST", "/api/admin/wall-ai/summary/regenerate", nil, adminHeaders(), http.StatusOK)
	env.expectStatus(t, "POST", "/api/admin/wall-ai/summary/regenerate", nil, adminHeaders(), http.StatusTooManyRequests)
	if left := wallStatus(t, env)["summary_rewrites_left"]; left != float64(0) {
		t.Fatalf("rewrites left = %v, want 0", left)
	}

	// Raising the limit opens another; 0 means none at all.
	env.setSetting(t, "wallai_summary_rewrites_per_day", "2")
	env.expectStatus(t, "POST", "/api/admin/wall-ai/summary/regenerate", nil, adminHeaders(), http.StatusOK)
	env.setSetting(t, "wallai_summary_rewrites_per_day", "0")
	env.expectStatus(t, "POST", "/api/admin/wall-ai/summary/regenerate", nil, adminHeaders(), http.StatusTooManyRequests)

	// The count starts again at the family's midnight.
	env.setSetting(t, "wallai_summary_rewrites_per_day", "1")
	tomorrow := time.Now().AddDate(0, 0, 1)
	env.reports.WallAI().SetClock(func() time.Time {
		return time.Date(tomorrow.Year(), tomorrow.Month(), tomorrow.Day(), 0, 1, 0, 0, time.Local)
	})
	if left := wallStatus(t, env)["summary_rewrites_left"]; left != float64(1) {
		t.Fatalf("rewrites left after midnight = %v, want 1", left)
	}
}

func TestWallAI_RegenerateIsForParentsWithAI(t *testing.T) {
	env, _, kid := wallEnv(t, true)
	env.expectStatus(t, "POST", "/api/admin/wall-ai/summary/regenerate", nil, nil, http.StatusUnauthorized)
	env.expectStatus(t, "POST", "/api/admin/wall-ai/summary/regenerate", nil, childHeaders(kid), http.StatusForbidden)

	off, _, _ := wallEnv(t, false)
	off.expectStatus(t, "POST", "/api/admin/wall-ai/summary/regenerate", nil, adminHeaders(), http.StatusBadRequest)
	if left := wallStatus(t, off)["summary_rewrites_left"]; left != float64(3) {
		t.Fatalf("a refused request used a slot: %v left", left)
	}
}

func TestWallAI_TodaysJokesAreKeptInOrderUntilMidnight(t *testing.T) {
	env, _, _ := wallEnv(t, false)
	env.setSetting(t, "wallai_fun", "riddle")
	env.setSetting(t, "wallai_reveal", "parent")
	h := env.reports.WallAI()
	today := time.Now()
	h.SetClock(func() time.Time { return time.Date(today.Year(), today.Month(), today.Day(), 12, 0, 0, 0, time.Local) })

	var texts []string
	for i := 0; i < 3; i++ {
		var out model.WallAI
		path, hdr := "/api/wall-ai/new", map[string]string(nil)
		if i == 2 {
			path, hdr = "/api/admin/wall-ai/new", adminHeaders()
		}
		decodeBody(t, env.expectStatus(t, "POST", path, nil, hdr, http.StatusOK), &out)
		texts = append(texts, out.Fun.Text)
	}
	out := getWall(t, env)
	if len(out.FunToday) != 3 {
		t.Fatalf("fun_today has %d, want 3: %+v", len(out.FunToday), out.FunToday)
	}
	for i, f := range out.FunToday {
		if f.Text != texts[i] {
			t.Fatalf("fun_today[%d] = %q, want %q", i, f.Text, texts[i])
		}
		if f.Answer != "" || !f.HasAnswer {
			t.Fatalf("an earlier riddle's answer leaked while locked: %+v", f)
		}
	}
	if out.Fun == nil || out.Fun.Text != texts[2] {
		t.Fatalf("the newest should be current: %+v", out.Fun)
	}
	env.expectStatus(t, "PUT", "/api/admin/wall-ai/open-today", map[string]any{"open": true}, adminHeaders(), http.StatusOK)
	for _, f := range getWall(t, env).FunToday {
		if f.Answer == "" {
			t.Fatalf("earlier riddle has no answer once opened: %+v", f)
		}
	}

	tomorrow := today.AddDate(0, 0, 1)
	h.SetClock(func() time.Time {
		return time.Date(tomorrow.Year(), tomorrow.Month(), tomorrow.Day(), 0, 1, 0, 0, time.Local)
	})
	if out := getWall(t, env); out.Fun != nil || len(out.FunToday) != 0 {
		t.Fatalf("yesterday's jokes still shown after midnight: %+v", out)
	}
	var next model.WallAI
	decodeBody(t, env.expectStatus(t, "POST", "/api/wall-ai/new", nil, nil, http.StatusOK), &next)
	if len(next.FunToday) != 1 {
		t.Fatalf("new day's list = %+v, want one", next.FunToday)
	}
}

func TestWallAI_SnapshotCarriesTheNewOneLimit(t *testing.T) {
	env, _, _ := wallEnv(t, false)
	env.setSetting(t, "wallai_fun", "joke")
	if w := getWall(t, env); w.NewPerDay != 5 || w.NewLeft != 5 {
		t.Fatalf("default = %d/%d, want 5/5", w.NewLeft, w.NewPerDay)
	}
	env.setSetting(t, "wallai_new_per_day", "2")
	var out model.WallAI
	decodeBody(t, env.expectStatus(t, "POST", "/api/wall-ai/new", nil, nil, http.StatusOK), &out)
	if out.NewPerDay != 2 || out.NewLeft != 1 {
		t.Fatalf("after one = %d/%d, want 1/2", out.NewLeft, out.NewPerDay)
	}
	// A parent's own request doesn't use a kid slot.
	decodeBody(t, env.expectStatus(t, "POST", "/api/admin/wall-ai/new", nil, adminHeaders(), http.StatusOK), &out)
	if out.NewLeft != 1 {
		t.Fatalf("parent request used a slot: %d left", out.NewLeft)
	}
	env.setSetting(t, "wallai_new_per_day", "0")
	if w := getWall(t, env); w.NewPerDay != 0 || w.NewLeft != 0 {
		t.Fatalf("limit 0 = %d/%d, want 0/0", w.NewLeft, w.NewPerDay)
	}
}

func TestWallAI_RefundSurvivesACancelledRequest(t *testing.T) {
	env, _, _ := wallEnv(t, false)
	env.setSetting(t, "wallai_summary_rewrites_per_day", "1")
	ctx, cancel := context.WithCancel(context.Background())
	// The "AI" answers only after the parent's request has gone away.
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body) // lets the server notice the client hang up
		cancel()
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer slow.Close()
	env.reports.SetAI(llm.New(slow.URL+"/v1", "", "test-model"))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/admin/wall-ai/summary/regenerate", nil).WithContext(ctx)
	env.reports.WallAI().RegenerateSummary(rec, req)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", rec.Code)
	}
	if left := wallStatus(t, env)["summary_rewrites_left"]; left != float64(1) {
		t.Fatalf("a cancelled request kept its slot: %v left, want 1", left)
	}
}

// The wall runs signed out: anyone at it may regenerate the note, within the
// household's daily limit, and GET /wall-ai says how many are left.
func TestWallAI_RegenerateFromTheSignedOutWall(t *testing.T) {
	env, f, kid := wallEnv(t, true)
	env.setSetting(t, "wallai_word", "false")
	env.setSetting(t, "wallai_fun", "off")
	f.set(fmt.Sprintf(`{"summary":"One.","coach":{"%d":"Note"}}`, kid), 200)
	env.expectStatus(t, "POST", "/api/admin/wall-ai/write", nil, adminHeaders(), http.StatusOK)
	env.setSetting(t, "wallai_summary_rewrites_per_day", "2")

	w := getWall(t, env)
	if !w.AIConfigured || w.RewritesPerDay != 2 || w.RewritesLeft != 2 {
		t.Fatalf("wall before = ai %v, %d per day, %d left", w.AIConfigured, w.RewritesPerDay, w.RewritesLeft)
	}
	f.set(`{"summary":"Two.","coach":{}}`, 200)
	var res model.WallRegenerateResult
	decodeBody(t, env.expectStatus(t, "POST", "/api/wall-ai/summary/regenerate", nil, nil, http.StatusOK), &res)
	if res.Wall.Summary != "Two." || res.RewritesLeft != 1 || res.Wall.RewritesLeft != 1 {
		t.Fatalf("regenerate = %q, %d left (wall says %d)", res.Wall.Summary, res.RewritesLeft, res.Wall.RewritesLeft)
	}
	// The wall and the admin route share one count.
	env.expectStatus(t, "POST", "/api/admin/wall-ai/summary/regenerate", nil, adminHeaders(), http.StatusOK)
	env.expectStatus(t, "POST", "/api/wall-ai/summary/regenerate", nil, nil, http.StatusTooManyRequests)
	if w := getWall(t, env); w.RewritesLeft != 0 {
		t.Fatalf("left after the limit = %d", w.RewritesLeft)
	}

	// No AI: the wall says so and the button refuses without using a slot.
	off, _, _ := wallEnv(t, false)
	if w := getWall(t, off); w.AIConfigured {
		t.Fatal("wall says AI is set up when it isn't")
	}
	off.expectStatus(t, "POST", "/api/wall-ai/summary/regenerate", nil, nil, http.StatusBadRequest)
}

// Several auto-write times: the first writes everything, later ones rewrite
// the note and coach notes only, each once; missed times run only the latest.
// None of it uses the Regenerate limit.
func TestWallAI_SeveralAutoWriteTimes(t *testing.T) {
	env, f, kid := wallEnv(t, true)
	env.setSetting(t, "wallai_time", "17:00, 06:30,12:00")
	h := env.reports.WallAI()
	now := time.Now()
	at := func(hr, mn int) time.Time { return time.Date(now.Year(), now.Month(), now.Day(), hr, mn, 0, 0, now.Location()) }

	f.set(fmt.Sprintf(`{"summary":"Morning.","coach":{"%d":"Morning note"}}`, kid), 200)
	if !h.RunIfDue(t.Context(), at(6, 31)) {
		t.Fatal("first time didn't run")
	}
	first := getWall(t, env)
	if first.Summary != "Morning." || first.Word == nil || first.Fun == nil {
		t.Fatalf("first write = %+v", first)
	}
	if h.RunIfDue(t.Context(), at(11, 59)) {
		t.Fatal("ran again before the next time")
	}
	f.set(fmt.Sprintf(`{"summary":"Noon.","coach":{"%d":"Noon note"}}`, kid), 200)
	if !h.RunIfDue(t.Context(), at(12, 1)) {
		t.Fatal("second time didn't run")
	}
	noon := getWall(t, env)
	if noon.Summary != "Noon." || noon.Word.Word != first.Word.Word || noon.Fun.Text != first.Fun.Text {
		t.Fatalf("later time should rewrite the note only: %+v", noon)
	}
	var coach map[string]string
	decodeBody(t, env.expectStatus(t, "GET", "/api/me/coach", nil, childHeaders(kid), http.StatusOK), &coach)
	if coach["note"] != "Noon note" {
		t.Fatalf("coach note not rewritten: %q", coach["note"])
	}
	if h.RunIfDue(t.Context(), at(12, 30)) {
		t.Fatal("ran the same time twice")
	}
	if left := wallStatus(t, env)["summary_rewrites_left"]; left != float64(3) {
		t.Fatalf("auto writes used the Regenerate limit: %v left", left)
	}

	// Missed times: a server that comes back at 18:00 runs once, for 17:00.
	env2, f2, _ := wallEnv(t, true)
	env2.setSetting(t, "wallai_time", "06:30,12:00,17:00")
	h2 := env2.reports.WallAI()
	f2.set(`{"summary":"Late.","coach":{}}`, 200)
	if !h2.RunIfDue(t.Context(), at(18, 0)) || h2.RunIfDue(t.Context(), at(18, 10)) {
		t.Fatal("missed times should run exactly once")
	}
	if got := getWall(t, env2); got.Summary != "Late." || got.Word == nil {
		t.Fatalf("first run after missed times should write everything: %+v", got)
	}
}

// Automatic writing off: no AI call; the word and joke or riddle still come
// from the bundled list; the wall offers Write, which (as the day's first
// write) also writes the coach notes and uses the daily limit.
func TestWallAI_AutoWriteOff(t *testing.T) {
	env, f, kid := wallEnv(t, true)
	env.setSetting(t, "wallai_time", "off")
	h := env.reports.WallAI()
	now := time.Now()
	early := time.Date(now.Year(), now.Month(), now.Day(), 0, 5, 0, 0, now.Location())
	if !h.RunIfDue(t.Context(), early) || h.RunIfDue(t.Context(), early.Add(10*time.Hour)) {
		t.Fatal("off should do the bundled word and fun once a day")
	}
	if n := len(f.sent()); n != 0 {
		t.Fatalf("off made %d AI calls", n)
	}
	w := getWall(t, env)
	if w.AutoWrite || w.Summary != "" || w.Word == nil || w.Fun == nil {
		t.Fatalf("off wall = auto %v, summary %q, word %v, fun %v", w.AutoWrite, w.Summary, w.Word, w.Fun)
	}

	f.set(fmt.Sprintf(`{"summary":"Tapped.","coach":{"%d":"Tapped note"}}`, kid), 200)
	var res model.WallRegenerateResult
	decodeBody(t, env.expectStatus(t, "POST", "/api/wall-ai/summary/regenerate", nil, nil, http.StatusOK), &res)
	if res.Wall.Summary != "Tapped." || res.RewritesLeft != 2 {
		t.Fatalf("write = %q, %d left", res.Wall.Summary, res.RewritesLeft)
	}
	var coach map[string]string
	decodeBody(t, env.expectStatus(t, "GET", "/api/me/coach", nil, childHeaders(kid), http.StatusOK), &coach)
	if coach["note"] != "Tapped note" {
		t.Fatalf("first write should bring coach notes: %q", coach["note"])
	}
}

func TestWallAI_AutoWriteTimesValidated(t *testing.T) {
	env, _, _ := wallEnv(t, false)
	for _, bad := range []string{"", "25:00", "6:30", "off,06:30", "01:00,02:00,03:00,04:00,05:00,06:00,07:00"} {
		env.expectStatus(t, "PUT", "/api/admin/settings/wallai_time", map[string]any{"value": bad}, adminHeaders(), http.StatusBadRequest)
	}
	for _, good := range []string{"off", "06:30", "06:30, 12:00,17:00", "06:30,06:30"} {
		env.setSetting(t, "wallai_time", good)
	}
}
