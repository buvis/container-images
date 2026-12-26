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
	"sync"
	"testing"
	"time"

	"github.com/buvis/container-images/apps/koolna-webui/k8s"
	"github.com/gorilla/mux"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	kubefake "k8s.io/client-go/kubernetes/fake"
)

// TestMain removes the GIT_CONFIG_* variables of the shell that runs the tests,
// so that only the values a test sets itself can reach the handler.
func TestMain(m *testing.M) {
	for _, entry := range gitConfigEntries(os.Environ()) {
		name, _, _ := strings.Cut(entry, "=")
		if err := os.Unsetenv(name); err != nil {
			log.Fatalf("Unsetenv %s: %v", name, err)
		}
	}
	os.Exit(m.Run())
}

// lsRemoteCall is what one gitLsRemote call received. The credential file is
// read during the call, because the handler removes it before it returns.
type lsRemoteCall struct {
	repoURL     string
	env         []string
	ctxErr      error
	timeLeft    time.Duration
	credPath    string
	credContent string
	credMode    os.FileMode
}

type branchesFixture struct {
	router *mux.Router
	kube   *kubefake.Clientset
	tmpDir string
	// duringGit, when set, runs in each git call before the credential file is read.
	duringGit func()
	mu        sync.Mutex
	calls     []lsRemoteCall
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
		call := lsRemoteCall{repoURL: repoURL, env: slices.Clone(env), ctxErr: ctx.Err()}
		if deadline, ok := ctx.Deadline(); ok {
			call.timeLeft = time.Until(deadline)
		}
		if f.duringGit != nil {
			f.duringGit()
		}
		for _, value := range envValues(env, "GIT_CONFIG_VALUE_0") {
			if path, ok := strings.CutPrefix(value, "store --file="); ok {
				call.credPath = path
				call.credContent, call.credMode = readCredentialFile(t, path)
			}
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		f.calls = append(f.calls, call)
		return []byte(out), lsErr
	}
	RegisterRoutes(f.router, handler)
	return f
}

// readCredentialFile runs inside a git call, which can be on another goroutine,
// so it reports a failure without stopping the test.
func readCredentialFile(t *testing.T, path string) (string, os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Errorf("credential file does not exist during the git call: %v", err)
		return "", 0
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Errorf("credential file is not readable during the git call: %v", err)
	}
	return string(content), info.Mode().Perm()
}

func (f *branchesFixture) post(target, body string) *httptest.ResponseRecorder {
	return f.postContext(context.Background(), target, body)
}

func (f *branchesFixture) postContext(ctx context.Context, target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(ctx, "POST", target, strings.NewReader(body))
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
		"file scheme":          "file:///srv/s3kret.git",
		"ssh scheme":           "ssh://git@github.com/owner/s3kret.git",
		"bare local path":      "/srv/s3kret.git",
		"git option":           "--upload-pack=s3kret-cmd",
	}
	for label, info := range map[string]*url.Userinfo{
		"userinfo name only": url.User("s3kret"),
		"userinfo pair":      url.UserPassword("user", "s3kret"),
	} {
		repos[label] = (&url.URL{Scheme: "https", User: info, Host: "github.com", Path: "/owner/repo"}).String()
	}
	for name, repo := range repos {
		for _, typed := range []string{"", "ghp_typed"} {
			t.Run(name+" typed="+typed, func(t *testing.T) {
				f := setupBranchesTest(t, "", nil)

				w := f.post("/api/branches", branchesBody(t, map[string]string{"repo": repo, "token": typed}))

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
			// JSON null decodes to a nil slice, [] does not.
			if got == nil || !slices.Equal(got, tc.want) {
				t.Errorf("body = %s, want the array %v", w.Body.String(), tc.want)
			}
			if len(f.calls) != 1 || f.calls[0].repoURL != tc.repo {
				t.Fatalf("git calls = %+v, want one for %s", f.calls, tc.repo)
			}
			if left := f.calls[0].timeLeft; left <= 14*time.Second || left > 15*time.Second {
				t.Errorf("git call has %v left on its context, want a deadline of 15s", left)
			}
		})
	}
}

func TestListBranches_CancelledRequestCancelsGitContext(t *testing.T) {
	f := setupBranchesTest(t, "", nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	f.postContext(ctx, "/api/branches", `{"repo":"https://github.com/owner/repo"}`)

	if len(f.calls) != 1 {
		t.Fatalf("expected 1 git call, got %d", len(f.calls))
	}
	if f.calls[0].ctxErr == nil {
		t.Error("git context is still live after the request was cancelled")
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
		{"token with a second credential line", "github.com", "ghp a\nhttps://x-access-token:b@evil.example.com"},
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
	if call.credMode != 0o600 {
		t.Errorf("credential file mode = %o, want 600", call.credMode)
	}
	line, terminated := strings.CutSuffix(call.credContent, "\n")
	if !terminated || strings.Contains(line, "\n") {
		t.Fatalf("credential file = %q, want exactly one line", call.credContent)
	}
	cred, err := url.Parse(line)
	if err != nil {
		t.Fatalf("credential line is not a URL: %v", err)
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

func TestListBranches_OverlappingRequestsKeepTheirOwnToken(t *testing.T) {
	f := setupBranchesTest(t, "", nil)
	var inGit sync.WaitGroup
	inGit.Add(2)
	bothInGit := make(chan struct{})
	go func() {
		inGit.Wait()
		close(bothInGit)
	}()
	// Both credential files are written before either one is read.
	f.duringGit = func() {
		inGit.Done()
		select {
		case <-bothInGit:
		case <-time.After(5 * time.Second):
			t.Error("the two requests did not overlap")
		}
	}

	tokens := map[string]string{"https://github.com/owner/repo-a": "alpha", "https://github.com/owner/repo-b": "bravo"}
	var requests sync.WaitGroup
	for repo, token := range tokens {
		body := branchesBody(t, map[string]string{"repo": repo, "token": token})
		requests.Go(func() { f.post("/api/branches", body) })
	}
	requests.Wait()

	if len(f.calls) != 2 || f.calls[0].repoURL == f.calls[1].repoURL {
		t.Fatalf("git calls = %+v, want one for each repo", f.calls)
	}
	if f.calls[0].credPath == f.calls[1].credPath {
		t.Errorf("both requests used the credential file %q", f.calls[0].credPath)
	}
	for _, call := range f.calls {
		if want := "https://x-access-token:" + tokens[call.repoURL] + "@github.com\n"; call.credContent != want {
			t.Errorf("credential for %s = %q, want %q", call.repoURL, call.credContent, want)
		}
	}
	f.assertNoTempFiles(t)
}

func TestListBranches_NoCredentialFileMeansNoGitCall(t *testing.T) {
	f := setupBranchesTest(t, "", nil)
	t.Setenv("TMPDIR", filepath.Join(f.tmpDir, "missing"))

	w := f.post("/api/branches", branchesBody(t, map[string]string{"repo": "https://github.com/owner/repo", "token": "charlie"}))

	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d: %s", w.Code, w.Body.String())
	}
	if len(f.calls) != 0 {
		t.Error("git ran without a credential file for the token")
	}
	if strings.Contains(w.Body.String(), "charlie") {
		t.Errorf("500 body holds the token: %s", w.Body.String())
	}
}

func TestListBranches_DropsServerGitConfigFromEnv(t *testing.T) {
	dropped := []string{"GIT_CONFIG_COUNT", "GIT_CONFIG_KEY_0", "GIT_CONFIG_VALUE_0", "GIT_CONFIG_KEY_1", "GIT_CONFIG_KEY_7",
		"GIT_CONFIG_VALUE_7", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_SYSTEM", "GIT_CONFIG_PARAMETERS", "GIT_DIR"}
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
echo 'noise on stderr' >&2
case "$3" in *missing*) exit 3 ;; *denied*) exit 128 ;; esac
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

	for name, want := range map[string]string{"missing": "exit status 3", "denied": "exit status 128"} {
		_, err := h.gitLsRemote(context.Background(), "https://github.com/owner/"+name, env)
		if err == nil || err.Error() != want {
			t.Errorf("error of a failing git = %v, want %s", err, want)
		}
	}
}

func TestGitLsRemoteDefault_CancelKillsGitChildren(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	record, done := startHangingGit(t, ctx)

	cancel()

	assertGitChildrenKilled(t, record, done)
}

func TestGitLsRemoteDefault_DeadlineKillsGitChildren(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	record, done := startHangingGit(t, ctx)

	<-ctx.Done()

	assertGitChildrenKilled(t, record, done)
}

// startHangingGit runs gitLsRemote on a git whose child works for 2 seconds,
// and returns when that child has started.
func startHangingGit(t *testing.T, ctx context.Context) (string, <-chan error) {
	t.Helper()
	// The background child stands for git-remote-https.
	record, env := installFakeGit(t, `(: > "$RECORD/started"; sleep 2; : > "$RECORD/survived") &
wait
`)
	h := NewAPIHandler(nil, nil, nil, testNS)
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
	return record, done
}

// assertGitChildrenKilled is called right after the context of the git call
// ended. It waits longer than the child works, so a live child leaves its mark.
func assertGitChildrenKilled(t *testing.T, record string, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err == nil {
			t.Error("git call returned no error after its context ended")
		}
	case <-time.After(1500 * time.Millisecond):
		t.Error("git call did not return soon after its context ended")
	}
	time.Sleep(2500 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(record, "survived")); !os.IsNotExist(err) {
		t.Errorf("child of git outlived the call (stat err: %v)", err)
	}
}
