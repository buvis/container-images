package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/buvis/container-images/apps/koolna-webui/k8s"
	"github.com/gorilla/mux"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	kubefake "k8s.io/client-go/kubernetes/fake"
)

// lsRemoteCall is what one gitLsRemote call received. The credential file is
// read during the call, because the handler removes it before it returns.
type lsRemoteCall struct {
	repoURL     string
	env         []string
	timeLeft    time.Duration
	credPath    string
	credContent string
}

type branchesFixture struct {
	router *mux.Router
	kube   *kubefake.Clientset
	tmpDir string
	calls  []lsRemoteCall
}

// setupBranchesTest replaces the git boundary with a recorder that returns out
// and lsErr, and points temp files at an empty directory the test can inspect.
func setupBranchesTest(t *testing.T, out string, lsErr error) *branchesFixture {
	t.Helper()
	f := &branchesFixture{router: mux.NewRouter(), kube: kubefake.NewSimpleClientset(), tmpDir: t.TempDir()}
	t.Setenv("TMPDIR", f.tmpDir)
	dynClient := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{k8s.KoolnaGVR: "KoolnaList"})
	handler := NewAPIHandler(dynClient, f.kube, nil, testNS)
	handler.gitLsRemote = func(ctx context.Context, repoURL string, env []string) ([]byte, error) {
		call := lsRemoteCall{repoURL: repoURL, env: slices.Clone(env)}
		if deadline, ok := ctx.Deadline(); ok {
			call.timeLeft = time.Until(deadline)
		}
		for _, value := range envValues(env, "GIT_CONFIG_VALUE_0") {
			if path, ok := strings.CutPrefix(value, "store --file="); ok {
				content, err := os.ReadFile(path)
				if err != nil {
					t.Errorf("credential file is not readable during the git call: %v", err)
				}
				call.credPath, call.credContent = path, string(content)
			}
		}
		f.calls = append(f.calls, call)
		return []byte(out), lsErr
	}
	RegisterRoutes(f.router, handler)
	return f
}

func (f *branchesFixture) post(target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, req)
	return w
}

func (f *branchesFixture) assertNoTempFiles(t *testing.T) {
	t.Helper()
	entries, err := os.ReadDir(f.tmpDir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("temp files left after the request: %v", entries)
	}
}

func branchesBody(t *testing.T, fields map[string]string) string {
	t.Helper()
	body, err := json.Marshal(fields)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	return string(body)
}

// envValues returns every value env holds for exactly name, in order.
func envValues(env []string, name string) []string {
	var values []string
	for _, entry := range env {
		if value, ok := strings.CutPrefix(entry, name+"="); ok {
			values = append(values, value)
		}
	}
	return values
}

// gitConfigEntries returns the sorted GIT_CONFIG_* entries of env.
func gitConfigEntries(env []string) []string {
	var entries []string
	for _, entry := range env {
		if strings.HasPrefix(entry, "GIT_CONFIG_") {
			entries = append(entries, entry)
		}
	}
	slices.Sort(entries)
	return entries
}

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(previous) })
	return &buf
}

func TestListBranches_MissingRepo(t *testing.T) {
	bodies := map[string]string{
		"no repo field":    `{}`,
		"token only":       `{"token":"ghp_lonely"}`,
		"empty repo":       `{"repo":""}`,
		"empty body":       ``,
		"body is not JSON": `repo=https://github.com/owner/repo`,
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			f := setupBranchesTest(t, "", nil)

			// The query names a valid repo, so reading it would hide the bad body.
			w := f.post("/api/branches?repo=https://github.com/owner/repo", body)

			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
			}
			if len(f.calls) != 0 {
				t.Errorf("git ran for a rejected request: %v", f.calls[0].repoURL)
			}
		})
	}
}

func TestListBranches_NonHTTPS(t *testing.T) {
	repos := map[string]string{
		"ssh shorthand":        "git@github.com:owner/s3kret.git",
		"http":                 "http://github.com/owner/s3kret",
		"scheme starts https":  "httpsx://github.com/owner/s3kret",
		"https not at start":   "ext::https://github.com/owner/s3kret",
		"empty host":           "https:///owner/s3kret",
		"port does not parse":  "https://github.com:s3kret/owner/repo",
		"bracket is not close": "https://[s3kret/owner/repo",
	}
	for name, repo := range repos {
		t.Run(name, func(t *testing.T) {
			f := setupBranchesTest(t, "", nil)

			w := f.post("/api/branches", branchesBody(t, map[string]string{"repo": repo}))

			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
			}
			if strings.Contains(w.Body.String(), "s3kret") {
				t.Errorf("400 body echoes the repo URL: %s", w.Body.String())
			}
			if len(f.calls) != 0 {
				t.Errorf("git ran for a rejected request: %v", f.calls[0].repoURL)
			}
		})
	}
}

func TestListBranches_GetNoLongerRunsGit(t *testing.T) {
	f := setupBranchesTest(t, "", nil)

	body := `{"repo":"https://github.com/owner/repo"}`
	req := httptest.NewRequest("GET", "/api/branches?repo=https://github.com/owner/repo", strings.NewReader(body))
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, req)

	if w.Code == http.StatusOK || len(f.calls) != 0 {
		t.Errorf("GET was served: status %d, %d git calls", w.Code, len(f.calls))
	}
}

func TestListBranches_ReturnsSortedBranchNames(t *testing.T) {
	cases := []struct {
		name, repo, out string
		want            []string
	}{
		{"several branches", "https://github.com/owner/repo-a",
			"a1\trefs/heads/main\nb2\trefs/heads/feature/main\nc3\trefs/heads/dev\n",
			[]string{"dev", "feature/main", "main"}},
		{"one branch", "https://git.example.com/team/repo-b", "d4\trefs/heads/trunk\n", []string{"trunk"}},
		{"no branches", "https://github.com/owner/empty", "", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := setupBranchesTest(t, tc.out, nil)

			w := f.post("/api/branches", branchesBody(t, map[string]string{"repo": tc.repo}))

			if w.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
			}
			var got []string
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatalf("expected JSON array, got: %s", w.Body.String())
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("branches = %v, want %v", got, tc.want)
			}
			if len(f.calls) != 1 || f.calls[0].repoURL != tc.repo {
				t.Fatalf("git calls = %+v, want one for %s", f.calls, tc.repo)
			}
			if left := f.calls[0].timeLeft; left <= 0 || left > 15*time.Second {
				t.Errorf("git call has %v left on its context, want a deadline within 15s", left)
			}
		})
	}
}

func TestListBranches_IgnoresSecretParameter(t *testing.T) {
	t.Setenv("GIT_CONFIG_COUNT", "3")
	f := setupBranchesTest(t, "a1\trefs/heads/main\n", nil)

	w := f.post("/api/branches?secret=x&token=query-token&repo=https://github.com/query/repo",
		`{"repo":"https://github.com/owner/repo","secret":"x"}`)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	for _, action := range f.kube.Actions() {
		if action.GetResource().Resource == "secrets" {
			t.Errorf("handler called the Secrets API: %s", action.GetVerb())
		}
	}
	if len(f.calls) != 1 {
		t.Fatalf("expected 1 git call, got %d", len(f.calls))
	}
	if got := f.calls[0].repoURL; got != "https://github.com/owner/repo" {
		t.Errorf("git repo = %s, want the repo of the body", got)
	}
	if got := envValues(f.calls[0].env, "GIT_CONFIG_COUNT"); len(got) != 0 {
		t.Errorf("GIT_CONFIG_COUNT = %v, want no entry", got)
	}
}

func TestListBranches_TokenUsedOnlyForThatRequest(t *testing.T) {
	cases := []struct{ name, host, token string }{
		{"plain token", "github.com", "ghp_firstToken123"},
		{"token with URL delimiters, host with port", "git.example.com:8443", "p@ss/w:rd?#%41"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GIT_CONFIG_COUNT", "3")
			f := setupBranchesTest(t, "", nil)
			logs := captureLog(t)
			repo := "https://" + tc.host + "/owner/repo"

			first := f.post("/api/branches", branchesBody(t, map[string]string{"repo": repo, "token": tc.token}))
			if first.Code != http.StatusOK || len(f.calls) != 1 {
				t.Fatalf("with token: status %d, %d git calls: %s", first.Code, len(f.calls), first.Body.String())
			}
			assertTokenCall(t, f, tc.host, tc.token)
			if _, err := os.Stat(f.calls[0].credPath); !os.IsNotExist(err) {
				t.Errorf("credential file still exists after the request (stat err: %v)", err)
			}
			f.assertNoTempFiles(t)

			second := f.post("/api/branches", branchesBody(t, map[string]string{"repo": repo}))
			if second.Code != http.StatusOK || len(f.calls) != 2 {
				t.Fatalf("without token: status %d, %d git calls: %s", second.Code, len(f.calls), second.Body.String())
			}
			if got := gitConfigEntries(f.calls[1].env); len(got) != 0 {
				t.Errorf("without token: git config env = %v, want none", got)
			}
			if strings.Contains(logs.String()+first.Body.String()+second.Body.String(), tc.token) {
				t.Error("token appears in a log line or a response")
			}
		})
	}
}

// assertTokenCall checks that the first git call can read token from its
// credential file, and only from there.
func assertTokenCall(t *testing.T, f *branchesFixture, host, token string) {
	t.Helper()
	call := f.calls[0]
	if !strings.HasPrefix(call.credPath, filepath.Join(f.tmpDir, "gitcred")) {
		t.Fatalf("credential file = %q, want a gitcred file in %s", call.credPath, f.tmpDir)
	}
	want := []string{
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_KEY_0=credential.helper",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_VALUE_0=store --file=" + call.credPath,
	}
	if got := gitConfigEntries(call.env); !slices.Equal(got, want) {
		t.Errorf("git config env = %v, want %v", got, want)
	}
	line, terminated := strings.CutSuffix(call.credContent, "\n")
	cred, err := url.Parse(line)
	if err != nil || !terminated {
		t.Fatalf("credential file is not one URL line (parse err: %v)", err)
	}
	password, _ := cred.User.Password()
	if cred.Scheme != "https" || cred.Host != host || cred.User.Username() != "x-access-token" || password != token {
		t.Errorf("credential = %q, want x-access-token and the token for https://%s", line, host)
	}
	if call.repoURL != "https://"+host+"/owner/repo" {
		t.Errorf("git repo = %s, want the repo without credentials", call.repoURL)
	}
	if strings.Contains(strings.Join(call.env, "\n"), token) {
		t.Error("token appears in the git env")
	}
}

func TestListBranches_DropsServerGitConfigFromEnv(t *testing.T) {
	dropped := []string{"GIT_CONFIG_COUNT", "GIT_CONFIG_KEY_0", "GIT_CONFIG_VALUE_0", "GIT_CONFIG_KEY_1", "GIT_CONFIG_PARAMETERS", "GIT_DIR"}
	kept := []string{"GIT_CONFIGURED", "GIT_DIRECTORY", "MY_GIT_CONFIG_COUNT", "KOOLNA_PROBE"}
	for _, name := range slices.Concat(dropped, kept) {
		t.Setenv(name, "server-"+name)
	}
	t.Setenv("GIT_TERMINAL_PROMPT", "1")

	for name, token := range map[string]string{"with token": "ghp_envToken", "without token": ""} {
		t.Run(name, func(t *testing.T) {
			f := setupBranchesTest(t, "", nil)

			w := f.post("/api/branches", branchesBody(t, map[string]string{"repo": "https://github.com/owner/repo", "token": token}))

			if w.Code != http.StatusOK || len(f.calls) != 1 {
				t.Fatalf("status %d, %d git calls: %s", w.Code, len(f.calls), w.Body.String())
			}
			env := f.calls[0].env
			for _, name := range dropped {
				if slices.Contains(env, name+"=server-"+name) {
					t.Errorf("server value of %s reached git", name)
				}
			}
			for _, name := range kept {
				if got := envValues(env, name); !slices.Equal(got, []string{"server-" + name}) {
					t.Errorf("%s = %v, want the server value", name, got)
				}
			}
			// The last entry of a name wins in os/exec.
			if got := envValues(env, "GIT_TERMINAL_PROMPT"); len(got) == 0 || got[len(got)-1] != "0" {
				t.Errorf("GIT_TERMINAL_PROMPT = %v, want 0 last", got)
			}
		})
	}
}

func TestListBranches_GitFailureHidesTokenAndRemovesCredentialFile(t *testing.T) {
	for token, exitCode := range map[string]string{"ghp_failA": "128", "ghp_failB": "2"} {
		t.Run("exit "+exitCode, func(t *testing.T) {
			// A real ExitError carries stderr, and git can print the token there.
			_, gitErr := exec.Command("sh", "-c", "echo fatal: "+token+" >&2; exit "+exitCode).Output()
			f := setupBranchesTest(t, "", gitErr)
			logs := captureLog(t)

			w := f.post("/api/branches", branchesBody(t, map[string]string{"repo": "https://github.com/owner/repo", "token": token}))

			if w.Code != http.StatusInternalServerError {
				t.Fatalf("expected 500, got %d: %s", w.Code, w.Body.String())
			}
			if want := "git ls-remote failed: exit status " + exitCode; !strings.Contains(w.Body.String(), want) {
				t.Errorf("body = %s, want it to contain %q", w.Body.String(), want)
			}
			if strings.Contains(w.Body.String(), token) || strings.Contains(w.Body.String(), "fatal:") {
				t.Errorf("500 body holds git stderr: %s", w.Body.String())
			}
			if strings.Contains(logs.String(), token) {
				t.Error("token appears in a log line")
			}
			if len(f.calls) != 1 || !strings.Contains(f.calls[0].credContent, token) {
				t.Fatal("git did not run with a credential file that holds the token")
			}
			f.assertNoTempFiles(t)
		})
	}
}

// installFakeGit puts a git script first on PATH and returns the directory it
// records to, together with the env the script needs.
func installFakeGit(t *testing.T, script string) (string, []string) {
	t.Helper()
	bin, record := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return record, []string{"PATH=" + os.Getenv("PATH"), "RECORD=" + record}
}

func TestGitLsRemoteDefault_RunsGitWithGivenURLEnvAndRootDir(t *testing.T) {
	record, env := installFakeGit(t, `printf '%s|' "$(pwd)" "$PROBE" "$SERVER_ONLY" "$@" > "$RECORD/call"
case "$3" in *missing*) exit 3 ;; esac
printf 'out for %s' "$3"
`)
	t.Setenv("SERVER_ONLY", "leaked")
	h := NewAPIHandler(nil, nil, nil, testNS)

	for probe, repo := range map[string]string{"one": "https://github.com/owner/repo", "two": "https://git.example.com/a/b"} {
		out, err := h.gitLsRemote(context.Background(), repo, append(slices.Clone(env), "PROBE="+probe))
		if err != nil || string(out) != "out for "+repo {
			t.Errorf("gitLsRemote(%s) = %q, %v", repo, out, err)
		}
		call, err := os.ReadFile(filepath.Join(record, "call"))
		if err != nil {
			t.Fatalf("git was not run: %v", err)
		}
		if want := "/|" + probe + "||ls-remote|--heads|" + repo + "|"; string(call) != want {
			t.Errorf("git call = %q, want %q", call, want)
		}
	}

	_, err := h.gitLsRemote(context.Background(), "https://github.com/owner/missing", env)
	if err == nil || err.Error() != "exit status 3" {
		t.Errorf("error of a failing git = %v, want exit status 3", err)
	}
}

func TestGitLsRemoteDefault_CancelKillsGitChildren(t *testing.T) {
	// The background child stands for git-remote-https.
	record, env := installFakeGit(t, `(: > "$RECORD/started"; sleep 2; : > "$RECORD/survived") &
wait
`)
	h := NewAPIHandler(nil, nil, nil, testNS)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := h.gitLsRemote(ctx, "https://github.com/owner/repo", env)
		done <- err
	}()

	giveUp := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(record, "started")); err == nil {
			break
		}
		if time.Now().After(giveUp) {
			t.Fatal("fake git did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()

	select {
	case err := <-done:
		if err == nil {
			t.Error("cancelled git call returned no error")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("cancelled git call did not return")
	}
	time.Sleep(2500 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(record, "survived")); !os.IsNotExist(err) {
		t.Errorf("child of git outlived the cancelled call (stat err: %v)", err)
	}
}
