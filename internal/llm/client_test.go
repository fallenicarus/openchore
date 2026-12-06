package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// captured is what the fake server saw of the last request.
type captured struct {
	path string
	auth string
	body map[string]any
}

func fakeServer(t *testing.T, reply string, status int) (*httptest.Server, *captured) {
	t.Helper()
	c := &captured{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.path = r.URL.Path
		c.auth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&c.body)
		if status != http.StatusOK {
			http.Error(w, reply, status)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": reply}}},
		})
	}))
	t.Cleanup(srv.Close)
	return srv, c
}

func TestReviewPhotoSendsImageAndSchema(t *testing.T) {
	srv, got := fakeServer(t, `{"complete": true, "confidence": 0.9, "feedback": "Bed is made."}`, http.StatusOK)
	photo := filepath.Join(t.TempDir(), "bed.jpg")
	if err := os.WriteFile(photo, []byte("\xff\xd8\xff\xe0jpeg"), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := New(srv.URL+"/v1/", "sk-test", "gemma").ReviewPhoto(context.Background(), "Make bed", "Pull up the covers", photo)
	if err != nil {
		t.Fatalf("ReviewPhoto: %v", err)
	}
	if !res.Complete || res.Confidence != 0.9 || res.Feedback != "Bed is made." {
		t.Errorf("unexpected result %+v", res)
	}
	if got.path != "/v1/chat/completions" || got.auth != "Bearer sk-test" || got.body["model"] != "gemma" {
		t.Errorf("unexpected request: path=%s auth=%q model=%v", got.path, got.auth, got.body["model"])
	}

	rf := got.body["response_format"].(map[string]any)
	if rf["type"] != "json_schema" || rf["json_schema"].(map[string]any)["name"] != "chore_review" {
		t.Errorf("expected a JSON schema response format, got %v", rf)
	}
	parts := got.body["messages"].([]any)[0].(map[string]any)["content"].([]any)
	text := parts[0].(map[string]any)["text"].(string)
	image := parts[1].(map[string]any)["image_url"].(map[string]any)["url"].(string)
	if !strings.Contains(text, "Make bed: Pull up the covers") {
		t.Errorf("expected the chore in the prompt, got %q", text)
	}
	if !strings.HasPrefix(image, "data:image/jpeg;base64,") {
		t.Errorf("expected an inline JPEG, got %.40q", image)
	}
}

func TestDraftDescriptionHasNoKeyOrSchema(t *testing.T) {
	srv, got := fakeServer(t, `"Put your dishes in the sink."`, http.StatusOK)
	desc, err := New(srv.URL, "", "m").DraftDescription(context.Background(), "Dishes", "core")
	if err != nil {
		t.Fatalf("DraftDescription: %v", err)
	}
	if desc != "Put your dishes in the sink." {
		t.Errorf("expected quotes trimmed, got %q", desc)
	}
	if got.auth != "" || got.body["response_format"] != nil {
		t.Errorf("expected no auth and no schema, got auth=%q format=%v", got.auth, got.body["response_format"])
	}
}

func TestChatReportsServerErrors(t *testing.T) {
	srv, _ := fakeServer(t, "model not found", http.StatusNotFound)
	_, err := New(srv.URL, "", "m").DraftDescription(context.Background(), "Dishes", "core")
	if err == nil || !strings.Contains(err.Error(), "404") || !strings.Contains(err.Error(), "model not found") {
		t.Fatalf("expected the server's error, got %v", err)
	}
}

func TestParseReviewResponse(t *testing.T) {
	cases := map[string]struct {
		raw        string
		complete   bool
		confidence float64
		wantErr    bool
	}{
		"plain":        {raw: `{"complete": true, "confidence": 0.8, "feedback": "ok"}`, complete: true, confidence: 0.8},
		"code fence":   {raw: "```json\n{\"complete\": false, \"confidence\": 0.4, \"feedback\": \"no\"}\n```", confidence: 0.4},
		"prose around": {raw: `Sure! {"complete": true, "confidence": 0.7, "feedback": "ok"} Hope that helps.`, complete: true, confidence: 0.7},
		"clamped high": {raw: `{"complete": true, "confidence": 3, "feedback": ""}`, complete: true, confidence: 1},
		"clamped low":  {raw: `{"complete": false, "confidence": -1, "feedback": ""}`, confidence: 0},
		"not json":     {raw: "I can't tell.", wantErr: true},
		"empty":        {raw: "", wantErr: true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			res, err := parseReviewResponse(c.raw)
			if c.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got %+v", res)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if res.Complete != c.complete || res.Confidence != c.confidence {
				t.Errorf("got %+v", res)
			}
		})
	}
}

func TestChatUsageSendsMaxTokensAndReadsUsage(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"hi"}}],"usage":{"prompt_tokens":12,"completion_tokens":3}}`))
	}))
	defer srv.Close()
	c := New(srv.URL+"/v1", "key", "claude-haiku-5-5")
	text, usage, err := c.ChatUsage(context.Background(), []Message{{Role: "user", Content: "x"}}, nil, 500)
	if err != nil || text != "hi" || usage.Total() != 15 {
		t.Fatalf("got %q %+v %v", text, usage, err)
	}
	if got["max_tokens"] != float64(500) || got["model"] != "claude-haiku-5-5" {
		t.Fatalf("request = %v", got)
	}
	if _, has := got["response_format"]; has {
		t.Fatal("wall requests must not send response_format")
	}
}

func TestWallNotesAndFunParseDefensively(t *testing.T) {
	reply := "```json\n{\"summary\":\"A good day.\",\"coach\":{\"7\":\"Go Sam!\",\"x\":\"ignored\"}}\n```"
	srv, _ := fakeServer(t, reply, http.StatusOK)
	c := New(srv.URL+"/v1", "", "m")
	n, err := c.WallNotes(context.Background(), WallInput{People: []WallPerson{{ID: 7, Name: "Sam", Total: 2}}}, true)
	if err != nil || n.Summary != "A good day." || n.Coach[7] != "Go Sam!" || len(n.Coach) != 1 {
		t.Fatalf("notes = %+v, %v", n, err)
	}

	srv2, _ := fakeServer(t, "not json at all", http.StatusOK)
	if _, err := New(srv2.URL+"/v1", "", "m").WallNotes(context.Background(), WallInput{}, true); err == nil {
		t.Fatal("expected an error for a reply that is not JSON")
	}

	srv3, _ := fakeServer(t, `{"word":{"word":"two words","part":"n","meaning":"m","example":"e"}}`, http.StatusOK)
	if _, err := New(srv3.URL+"/v1", "", "m").WallFun(context.Background(), FunRequest{Word: true}); err == nil {
		t.Fatal("a multi-word 'word' should be rejected")
	}
	srv4, _ := fakeServer(t, `{"riddle":{"question":"What has hands?","answer":"A clock"}}`, http.StatusOK)
	r, err := New(srv4.URL+"/v1", "", "m").WallFun(context.Background(), FunRequest{Kind: "riddle"})
	if err != nil || r.Joke == nil || r.Joke.Answer != "A clock" {
		t.Fatalf("riddle = %+v, %v", r, err)
	}
}

func TestWallJokeNeedsASetupAndPunchline(t *testing.T) {
	srv, _ := fakeServer(t, `{"joke":{"setup":"Why did the pencil go to school?","punchline":"To get sharp."}}`, http.StatusOK)
	r, err := New(srv.URL+"/v1", "", "m").WallFun(context.Background(), FunRequest{Kind: "joke"})
	if err != nil || r.Joke.Text != "Why did the pencil go to school?" || r.Joke.Answer != "To get sharp." {
		t.Fatalf("joke = %+v, %v", r, err)
	}
	srv2, _ := fakeServer(t, `{"joke":{"setup":"A one-liner with no punchline.","punchline":""}}`, http.StatusOK)
	if _, err := New(srv2.URL+"/v1", "", "m").WallFun(context.Background(), FunRequest{Kind: "joke"}); err == nil {
		t.Fatal("a joke without a punchline would leak while answers are locked")
	}
}

func TestCleanTitleDropsMarkupAndLongText(t *testing.T) {
	got := cleanTitle("Soccer {\"ignore\": <b>all</b> rules} \n practice")
	for _, bad := range []string{"{", "}", "\"", "<", ">", "\n"} {
		if strings.Contains(got, bad) {
			t.Fatalf("%q still in %q", bad, got)
		}
	}
	if !strings.HasPrefix(got, "Soccer ignore") || !strings.HasSuffix(got, "practice") {
		t.Fatalf("lost the words: %q", got)
	}
	if n := len([]rune(cleanTitle(strings.Repeat("a", 500)))); n != maxTitleRunes {
		t.Fatalf("long title kept %d characters", n)
	}
}
