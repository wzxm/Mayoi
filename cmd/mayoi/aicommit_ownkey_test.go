package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
)

// fakeDeepSeek is an OpenAI-compatible API, as DeepSeek's, answering with
// the pieces of answer.
type fakeDeepSeek struct {
	*httptest.Server
	answer []string
	status int
	body   string
	mu     sync.Mutex
	path   string
	auth   string
	asked  struct {
		Model    string `json:"model"`
		Stream   bool   `json:"stream"`
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
}

func newFakeDeepSeek(t *testing.T) *fakeDeepSeek {
	f := &fakeDeepSeek{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.path, f.auth = r.URL.Path, r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &f.asked)
		if f.status != 0 {
			w.WriteHeader(f.status)
			io.WriteString(w, f.body)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, ": keep-alive\n\n")
		fmt.Fprint(w, `data: {"choices":[{"delta":{"role":"assistant","content":""}}]}

`)
		for _, s := range f.answer {
			q, _ := json.Marshal(s)
			fmt.Fprintf(w, `data: {"choices":[{"delta":{"content":%s}}]}

`, q)
			w.(http.Flusher).Flush()
		}
		fmt.Fprint(w, `data: [DONE]

`)
	}))
	t.Cleanup(f.Close)
	return f
}

func TestWriteCommitMessageOwnKey(t *testing.T) {
	hs := newHarness(t, true)
	hs.gitRepo()
	a := hs.a
	a.run("view.scm")
	hs.settleGit()
	os.WriteFile(hs.path("main.go"), []byte("package main\n\nfunc main() { println(1) }\n"), 0o644)
	hs.settleGit()

	// Signed out of Mon, the key shows the button and needs no sign-in.
	if _, ok := hs.tt.Find("Write the Message with AI"); ok {
		t.Fatal("the button shows while signed out and with no key")
	}
	f := newFakeDeepSeek(t)
	a.settings.AIAPIKey = "sk-own"
	a.settings.AIBaseURL = f.URL + "/v1/"
	hs.settle()
	if _, ok := hs.tt.Find("Write the Message with AI"); !ok {
		t.Fatal("no button with a key of the person's own")
	}

	f.answer = []string{"Print ", "one"}
	if err := hs.tt.Click("Write the Message with AI"); err != nil {
		t.Fatal(err)
	}
	hs.settleWriting()
	if hs.h.signIns != 0 {
		t.Errorf("asked to sign in %d times", hs.h.signIns)
	}
	if a.git.message != "Print one" {
		t.Errorf("message %q", a.git.message)
	}
	if f.path != "/v1/chat/completions" || f.auth != "Bearer sk-own" {
		t.Errorf("asked %s with %q", f.path, f.auth)
	}
	if f.asked.Model != "deepseek-chat" || !f.asked.Stream {
		t.Errorf("asked %+v", f.asked)
	}
	if len(f.asked.Messages) != 2 || f.asked.Messages[0].Role != "system" || f.asked.Messages[0].Content != aiSystem ||
		f.asked.Messages[1].Role != "user" || !strings.Contains(f.asked.Messages[1].Content, "+func main() { println(1) }") {
		t.Errorf("messages %+v", f.asked.Messages)
	}

	// The aiModel setting names another model, and a base without /v1.
	a.settings.AIModel = "deepseek-reasoner"
	a.settings.AIBaseURL = f.URL
	a.git.message = ""
	a.writeMessage()
	hs.settleWriting()
	if f.asked.Model != "deepseek-reasoner" || f.path != "/chat/completions" {
		t.Errorf("model %q at %s", f.asked.Model, f.path)
	}
	a.settings.AIModel = ""

	// With the key and signed in to Mon, the key's API is asked, not Mon's.
	g := newFakeGateway(t)
	hs.signInTo(g, "mon_good")
	a.git.message = ""
	a.writeMessage()
	hs.settleWriting()
	if g.asked.Model != "" || a.git.message != "Print one" {
		t.Errorf("Mon asked %+v, message %q", g.asked, a.git.message)
	}

	// A refused key says so, without signing out of Mon.
	f.status, f.body = http.StatusUnauthorized, `{"error":{"message":"Authentication Fails","type":"authentication_error"}}`
	a.git.message = ""
	a.errors = nil
	a.writeMessage()
	hs.settleWriting()
	if hs.h.aiSignOuts != 0 || !hs.tt.HasText("the AI API refused the aiApiKey (401)") {
		t.Errorf("refused key: sign-outs %d, errors %q", hs.h.aiSignOuts, a.errors)
	}

	// Without the key, Mon's gateway is asked as before.
	a.settings.AIAPIKey, a.settings.AIBaseURL = "", ""
	g.answer = []string{"From Mon"}
	a.git.message = ""
	a.writeMessage()
	hs.settleWriting()
	if g.asked.Model != aiModel || a.git.message != "From Mon" {
		t.Errorf("without the key: Mon asked %+v, message %q", g.asked, a.git.message)
	}
}

func TestChatURL(t *testing.T) {
	for in, want := range map[string]string{
		"":                               "https://api.deepseek.com/chat/completions",
		"https://api.deepseek.com":       "https://api.deepseek.com/chat/completions",
		"https://api.deepseek.com/":      "https://api.deepseek.com/chat/completions",
		"https://api.deepseek.com/v1":    "https://api.deepseek.com/v1/chat/completions",
		" https://api.deepseek.com/v1/ ": "https://api.deepseek.com/v1/chat/completions",
		"https://api.deepseek.com/v1/chat/completions": "https://api.deepseek.com/v1/chat/completions",
		"https://proxy.example/chat/completions/":      "https://proxy.example/chat/completions",
	} {
		if got := chatURL(in); got != want {
			t.Errorf("chatURL(%q) = %q, want %q", in, got, want)
		}
	}
}
