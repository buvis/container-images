package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/buvis/container-images/apps/koolna-webui/k8s"
	"github.com/gorilla/mux"
	"github.com/gorilla/websocket"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes"
	kubefake "k8s.io/client-go/kubernetes/fake"
	k8sscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
)

const testNS = "test-ns"

func setupTest(t *testing.T, objects ...runtime.Object) *mux.Router {
	t.Helper()
	scheme := runtime.NewScheme()
	gvrMap := map[schema.GroupVersionResource]string{
		k8s.KoolnaGVR: "KoolnaList",
	}
	dynClient := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, gvrMap, objects...)
	kubeClient := kubefake.NewSimpleClientset()
	handler := NewAPIHandler(dynClient, kubeClient, nil, testNS)
	terminalHandler := NewTerminalHandler(kubeClient, nil, testNS)
	router := mux.NewRouter()
	RegisterRoutes(router, handler)
	RegisterTerminalRoutes(router, terminalHandler)
	return router
}

func makeKoolnaUnstructured(name, repo, branch, phase, ip string) *unstructured.Unstructured {
	return &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "koolna.buvis.net/v1alpha1",
			"kind":       "Koolna",
			"metadata": map[string]interface{}{
				"name":      name,
				"namespace": testNS,
			},
			"spec": map[string]interface{}{
				"repo":    repo,
				"branch":  branch,
				"image":   "ghcr.io/buvis/koolna-base:latest",
				"storage": "10Gi",
			},
			"status": map[string]interface{}{
				"phase": phase,
				"ip":    ip,
			},
		},
	}
}

func TestSetupCompiles(t *testing.T) {
	router := setupTest(t)
	if router == nil {
		t.Fatal("setup returned nil")
	}
}

func TestCreateKoolna_FlatPayload(t *testing.T) {
	router := setupTest(t)

	body := `{"name":"my-env","repo":"https://github.com/owner/repo","branch":"main","image":"ghcr.io/buvis/koolna-base:latest","storage":"10Gi"}`
	req := httptest.NewRequest("POST", "/api/koolnas", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if resp["name"] != "my-env" {
		t.Errorf("name = %v, want my-env", resp["name"])
	}
	if resp["repo"] != "https://github.com/owner/repo" {
		t.Errorf("repo = %v, want owner/repo", resp["repo"])
	}
	if resp["branch"] != "main" {
		t.Errorf("branch = %v, want main", resp["branch"])
	}
}

func TestCreateKoolna_MissingName(t *testing.T) {
	router := setupTest(t)

	body := `{"repo":"https://github.com/owner/repo","branch":"main"}`
	req := httptest.NewRequest("POST", "/api/koolnas", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

func TestCreateKoolna_MissingRepo(t *testing.T) {
	router := setupTest(t)

	body := `{"name":"test"}`
	req := httptest.NewRequest("POST", "/api/koolnas", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

func TestCreateKoolna_Defaults(t *testing.T) {
	router := setupTest(t)

	body := `{"name":"minimal","repo":"https://github.com/owner/repo"}`
	req := httptest.NewRequest("POST", "/api/koolnas", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if resp["branch"] != "main" {
		t.Errorf("branch default = %v, want main", resp["branch"])
	}
}

func TestListKoolnas_ReturnsFlatArray(t *testing.T) {
	existing := makeKoolnaUnstructured("env-1", "https://github.com/owner/repo", "main", "Running", "10.0.0.1")
	router := setupTest(t, existing)

	req := httptest.NewRequest("GET", "/api/koolnas", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var items []map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &items); err != nil {
		t.Fatalf("expected JSON array, got: %s", w.Body.String())
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	if items[0]["name"] != "env-1" {
		t.Errorf("name = %v, want env-1", items[0]["name"])
	}
	if items[0]["repo"] != "https://github.com/owner/repo" {
		t.Errorf("repo = %v, want owner/repo", items[0]["repo"])
	}
	if items[0]["phase"] != "Running" {
		t.Errorf("phase = %v, want Running", items[0]["phase"])
	}
}

func TestListKoolnas_Empty(t *testing.T) {
	router := setupTest(t)

	req := httptest.NewRequest("GET", "/api/koolnas", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	var items []map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &items); err != nil {
		t.Fatalf("expected JSON array, got: %s", w.Body.String())
	}
	if len(items) != 0 {
		t.Errorf("expected empty array, got %d items", len(items))
	}
}

func TestGetKoolna_ReturnsFlatObject(t *testing.T) {
	existing := makeKoolnaUnstructured("env-1", "https://github.com/owner/repo", "dev", "Running", "10.0.0.1")
	router := setupTest(t, existing)

	req := httptest.NewRequest("GET", "/api/koolnas/env-1", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if resp["name"] != "env-1" {
		t.Errorf("name = %v, want env-1", resp["name"])
	}
	if resp["repo"] != "https://github.com/owner/repo" {
		t.Errorf("repo = %v, want owner/repo", resp["repo"])
	}
	if resp["branch"] != "dev" {
		t.Errorf("branch = %v, want dev", resp["branch"])
	}
	if resp["phase"] != "Running" {
		t.Errorf("phase = %v, want Running", resp["phase"])
	}
	if resp["ip"] != "10.0.0.1" {
		t.Errorf("ip = %v, want 10.0.0.1", resp["ip"])
	}
}

func TestGetKoolna_NotFound(t *testing.T) {
	router := setupTest(t)

	req := httptest.NewRequest("GET", "/api/koolnas/nonexistent", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestDeleteKoolna_Success(t *testing.T) {
	existing := makeKoolnaUnstructured("env-1", "https://github.com/owner/repo", "main", "Running", "10.0.0.1")
	router := setupTest(t, existing)

	req := httptest.NewRequest("DELETE", "/api/koolnas/env-1", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["message"] != "deleted" {
		t.Errorf("message = %v, want deleted", resp["message"])
	}
}

func TestDeleteKoolna_NotFound(t *testing.T) {
	router := setupTest(t)

	req := httptest.NewRequest("DELETE", "/api/koolnas/ghost", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", w.Code, w.Body.String())
	}
}

func TestPauseKoolna_Success(t *testing.T) {
	existing := makeKoolnaUnstructured("env-1", "https://github.com/owner/repo", "main", "Running", "10.0.0.1")
	router := setupTest(t, existing)

	req := httptest.NewRequest("POST", "/api/koolnas/env-1/pause", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

func TestPauseKoolna_NotFound(t *testing.T) {
	router := setupTest(t)

	req := httptest.NewRequest("POST", "/api/koolnas/ghost/pause", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", w.Code, w.Body.String())
	}
}

func TestResumeKoolna_Success(t *testing.T) {
	existing := makeKoolnaUnstructured("env-1", "https://github.com/owner/repo", "main", "Suspended", "")
	router := setupTest(t, existing)

	req := httptest.NewRequest("POST", "/api/koolnas/env-1/resume", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

func TestCreateKoolna_InvalidJSON(t *testing.T) {
	router := setupTest(t)

	req := httptest.NewRequest("POST", "/api/koolnas", strings.NewReader("not json"))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestCreateKoolna_EmptyBody(t *testing.T) {
	router := setupTest(t)

	req := httptest.NewRequest("POST", "/api/koolnas", strings.NewReader(""))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestCreateKoolna_WithDotfiles(t *testing.T) {
	router := setupTest(t)

	body := `{"name":"with-dots","repo":"https://github.com/owner/repo","dotfilesRepo":"https://github.com/owner/dotfiles"}`
	req := httptest.NewRequest("POST", "/api/koolnas", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["name"] != "with-dots" {
		t.Errorf("name = %v, want with-dots", resp["name"])
	}
}

func TestCreateKoolna_Duplicate(t *testing.T) {
	existing := makeKoolnaUnstructured("dup", "https://github.com/owner/repo", "main", "Running", "")
	router := setupTest(t, existing)

	body := `{"name":"dup","repo":"https://github.com/owner/repo"}`
	req := httptest.NewRequest("POST", "/api/koolnas", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", w.Code, w.Body.String())
	}
}

func TestListKoolnas_MultipleItems(t *testing.T) {
	obj1 := makeKoolnaUnstructured("env-1", "https://github.com/owner/repo-a", "main", "Running", "10.0.0.1")
	obj2 := makeKoolnaUnstructured("env-2", "https://github.com/owner/repo-b", "dev", "Pending", "")
	router := setupTest(t, obj1, obj2)

	req := httptest.NewRequest("GET", "/api/koolnas", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	var items []map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &items); err != nil {
		t.Fatalf("expected JSON array: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}

	names := map[string]bool{}
	for _, item := range items {
		if name, ok := item["name"].(string); ok {
			names[name] = true
		}
	}
	if !names["env-1"] || !names["env-2"] {
		t.Errorf("expected env-1 and env-2, got %v", names)
	}
}

func TestCreateKoolna_WithSSHPublicKey(t *testing.T) {
	router := setupTest(t)

	body := `{"name":"ssh-env","repo":"https://github.com/owner/repo","sshPublicKey":"ssh-ed25519 AAAAC3test user@host"}`
	req := httptest.NewRequest("POST", "/api/koolnas", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["sshPublicKey"] != "ssh-ed25519 AAAAC3test user@host" {
		t.Errorf("sshPublicKey = %v, want ssh-ed25519 key", resp["sshPublicKey"])
	}
}

func TestGetKoolna_ReturnsSSHPublicKey(t *testing.T) {
	existing := makeKoolnaUnstructured("ssh-env", "https://github.com/owner/repo", "main", "Running", "10.0.0.1")
	existing.Object["spec"].(map[string]interface{})["sshPublicKey"] = "ssh-ed25519 AAAAC3test user@host"
	router := setupTest(t, existing)

	req := httptest.NewRequest("GET", "/api/koolnas/ssh-env", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["sshPublicKey"] != "ssh-ed25519 AAAAC3test user@host" {
		t.Errorf("sshPublicKey = %v, want ssh-ed25519 key", resp["sshPublicKey"])
	}
}

func TestKoolnaResponses_ReturnStatusLastErrorAndOmitItWhenEmpty(t *testing.T) {
	run := time.Now().Format("150405.000000000") // differs per run, so a hardcoded message cannot match
	want := map[string]string{"env-1": `pods "env-1" is forbidden ` + run, "env-10": strings.Repeat("admission webhook denied it; ", 15) + run + "\n", "env-2": "suspend refused " + run, "env-ok": "", "env-empty": "", "env-no-key": "", "env-idle": ""}
	phase := map[string]string{"env-1": "Running", "env-10": "Failed", "env-2": "Suspended", "env-ok": "Running", "env-empty": "Failed", "env-no-key": "Pending", "env-idle": "Suspended"}
	var objects []runtime.Object
	for name, lastError := range want {
		obj := makeKoolnaUnstructured(name, "https://github.com/owner/repo", "main", phase[name], map[string]string{"Running": "10.0.0.1"}[phase[name]])
		obj.Object["spec"] = map[string]interface{}{"repo": "https://github.com/owner/repo", "suspended": phase[name] == "Suspended", "lastError": "not a status error"}
		if name != "env-no-key" {
			obj.Object["status"].(map[string]interface{})["lastError"] = lastError
		}
		objects = append(objects, obj)
	}
	router := setupTest(t, objects...)
	listed := httptest.NewRecorder()
	router.ServeHTTP(listed, httptest.NewRequest("GET", "/api/koolnas", nil))
	var items []map[string]interface{}
	if err := json.Unmarshal(listed.Body.Bytes(), &items); err != nil || len(items) != len(want) {
		t.Fatalf("expected %d items, got %d (%v): %s", len(want), listed.Code, err, listed.Body.String())
	}
	for name := range want {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", "/api/koolnas/"+name, nil))
		var single map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &single); err != nil || single["name"] != name {
			t.Fatalf("expected %s, got %d (%v): %s", name, w.Code, err, w.Body.String())
		}
		items = append(items, single)
	}
	for i, item := range items {
		got, present := item["lastError"]
		wantText, known := want[item["name"].(string)]
		if !known || present != (wantText != "") || (present && got != wantText) {
			t.Errorf("response %d (first %d are the list): %v lastError = %v (present %t), want %q", i, len(want), item["name"], got, present, wantText)
		}
	}
}

func TestMountScript_NotFound(t *testing.T) {
	router := setupTest(t)

	req := httptest.NewRequest("GET", "/api/koolnas/nonexistent/mount-script", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", w.Code, w.Body.String())
	}
}

func TestMountScript_Success(t *testing.T) {
	obj := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "koolna.buvis.net/v1alpha1",
			"kind":       "Koolna",
			"metadata": map[string]interface{}{
				"name":      "ssh-env",
				"namespace": testNS,
			},
			"spec": map[string]interface{}{
				"repo":         "https://github.com/owner/repo",
				"branch":       "main",
				"image":        "ghcr.io/buvis/koolna-base:latest",
				"storage":      "10Gi",
				"sshPublicKey": "ssh-ed25519 AAAAC3test user@host",
			},
			"status": map[string]interface{}{
				"phase": "Running",
				"ip":    "10.0.0.1",
			},
		},
	}
	router := setupTest(t, obj)

	req := httptest.NewRequest("GET", "/api/koolnas/ssh-env/mount-script", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	ct := w.Header().Get("Content-Type")
	if ct != "application/x-sh" {
		t.Errorf("Content-Type = %s, want application/x-sh", ct)
	}

	cd := w.Header().Get("Content-Disposition")
	if !strings.Contains(cd, "ssh-env") {
		t.Errorf("Content-Disposition = %s, want it to contain ssh-env", cd)
	}

	body := w.Body.String()
	if !strings.Contains(body, "#!/bin/sh") {
		t.Error("script should start with shebang")
	}
	if !strings.Contains(body, "ssh-env") {
		t.Error("script should contain the koolna name")
	}
	if !strings.Contains(body, testNS) {
		t.Errorf("script should contain namespace %s", testNS)
	}
	if !strings.Contains(body, `USERNAME="bob"`) {
		t.Error("script should default USERNAME to bob")
	}
}

func TestMountScript_FixedPaths(t *testing.T) {
	obj := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "koolna.buvis.net/v1alpha1",
			"kind":       "Koolna",
			"metadata": map[string]interface{}{
				"name":      "custom-user-env",
				"namespace": testNS,
			},
			"spec": map[string]interface{}{
				"repo":    "https://github.com/owner/repo",
				"branch":  "main",
				"image":   "ghcr.io/buvis/koolna-base:latest",
				"storage": "10Gi",
			},
			"status": map[string]interface{}{
				"phase": "Running",
				"ip":    "10.0.0.2",
			},
		},
	}
	router := setupTest(t, obj)

	req := httptest.NewRequest("GET", "/api/koolnas/custom-user-env/mount-script", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	body := w.Body.String()
	if !strings.Contains(body, `USERNAME="bob"`) {
		t.Error("script should contain USERNAME=\"bob\"")
	}
	if !strings.Contains(body, `REMOTE_PATH="/workspace"`) {
		t.Error("script should contain REMOTE_PATH=\"/workspace\"")
	}
}

func TestListKoolnas_IncludesSSHPublicKey(t *testing.T) {
	obj := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "koolna.buvis.net/v1alpha1",
			"kind":       "Koolna",
			"metadata": map[string]interface{}{
				"name":      "ssh-list-env",
				"namespace": testNS,
			},
			"spec": map[string]interface{}{
				"repo":         "https://github.com/owner/repo",
				"branch":       "main",
				"image":        "ghcr.io/buvis/koolna-base:latest",
				"storage":      "10Gi",
				"sshPublicKey": "ssh-ed25519 AAAAC3test user@host",
			},
			"status": map[string]interface{}{
				"phase": "Running",
				"ip":    "10.0.0.1",
			},
		},
	}
	router := setupTest(t, obj)

	req := httptest.NewRequest("GET", "/api/koolnas", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var items []map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &items); err != nil {
		t.Fatalf("expected JSON array: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	if items[0]["sshPublicKey"] != "ssh-ed25519 AAAAC3test user@host" {
		t.Errorf("sshPublicKey = %v, want ssh-ed25519 key", items[0]["sshPublicKey"])
	}
}

func TestUpdateDefaults_WithSSHPublicKey(t *testing.T) {
	router := setupTest(t)

	body := `{"sshPublicKey":"ssh-ed25519 AAAAC3default user@host"}`
	req := httptest.NewRequest("PUT", "/api/defaults", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	req = httptest.NewRequest("GET", "/api/defaults", nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["sshPublicKey"] != "ssh-ed25519 AAAAC3default user@host" {
		t.Errorf("sshPublicKey = %v, want ssh-ed25519 key", resp["sshPublicKey"])
	}
}

func TestTerminalProxy_WebSocketUpgradeHappyPath(t *testing.T) {
	pod := corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "demo-0",
			Namespace: testNS,
			Labels:    map[string]string{"koolna.buvis.net/name": "demo"},
		},
	}
	podList := corev1.PodList{
		TypeMeta: metav1.TypeMeta{Kind: "PodList", APIVersion: "v1"},
		Items:    []corev1.Pod{pod},
	}
	kubeAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && r.URL.Path == "/api/v1/namespaces/"+testNS+"/pods" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(podList)
			return
		}
		http.NotFound(w, r)
	}))
	defer kubeAPI.Close()

	config := &rest.Config{
		Host: kubeAPI.URL,
		ContentConfig: rest.ContentConfig{
			GroupVersion:         &corev1.SchemeGroupVersion,
			NegotiatedSerializer: k8sscheme.Codecs.WithoutConversion(),
		},
	}
	kubeClient, err := kubernetes.NewForConfig(config)
	if err != nil {
		t.Fatalf("NewForConfig: %v", err)
	}

	router := mux.NewRouter()
	RegisterTerminalRoutes(router, NewTerminalHandler(kubeClient, config, testNS))
	frontend := httptest.NewServer(router)
	defer frontend.Close()

	wsURL := "ws" + strings.TrimPrefix(frontend.URL, "http") + "/api/koolnas/demo/terminal"
	dialer := websocket.DefaultDialer
	dialer.HandshakeTimeout = 2 * time.Second
	conn, resp, err := dialer.Dial(wsURL, nil)
	if err != nil {
		body := ""
		if resp != nil {
			body = resp.Status
		}
		t.Fatalf("WS dial: %v (response: %s)", err, body)
	}
	defer conn.Close()
	if resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("upgrade status = %d, want 101", resp.StatusCode)
	}
}

func TestTerminalProxy_BuildsKoolnaAttachExec(t *testing.T) {
	// The fake clientset's RESTClient() is nil, so we use a real Clientset
	// pointed at an unreachable host. We never issue HTTP calls - we only
	// build the request and inspect its URL().
	config := &rest.Config{
		Host: "http://kubernetes.invalid",
		ContentConfig: rest.ContentConfig{
			GroupVersion:         &corev1.SchemeGroupVersion,
			NegotiatedSerializer: k8sscheme.Codecs.WithoutConversion(),
		},
	}
	kubeClient, err := kubernetes.NewForConfig(config)
	if err != nil {
		t.Fatalf("NewForConfig: %v", err)
	}
	h := NewTerminalHandler(kubeClient, config, testNS)

	req := h.buildAttachExecRequest("any-pod")
	u := req.URL()
	values := u.Query()

	commands := values["command"]
	if len(commands) != 1 || commands[0] != "koolna-attach" {
		t.Errorf("command query = %v, want [koolna-attach]", commands)
	}
	if got := values.Get("container"); got != "session-manager" {
		t.Errorf("container query = %q, want session-manager", got)
	}
	for _, k := range []string{"stdin", "stdout", "stderr", "tty"} {
		if got := values.Get(k); got != "true" {
			t.Errorf("%s query = %q, want true", k, got)
		}
	}
	if got, want := u.Path, "/api/v1/namespaces/"+testNS+"/pods/any-pod/exec"; got != want {
		t.Errorf("exec path = %q, want %q", got, want)
	}
}

// TestTerminalProxy_NoSessionValidation asserts the handler no longer rejects
// requests based on a `?session=` query parameter. Under the previous
// manager/worker contract, `?session=garbage` returned 400; under the
// single-session contract any value (or none) must be accepted (the request
// then fails with 404 because no pods exist in the fake client, which proves
// the session-validation branch was removed).
func TestTerminalProxy_NoSessionValidation(t *testing.T) {
	router := setupTest(t)

	cases := []struct {
		name string
		path string
	}{
		{"no session query", "/api/koolnas/missing/terminal"},
		{"manager session (legacy)", "/api/koolnas/missing/terminal?session=manager"},
		{"worker session (legacy)", "/api/koolnas/missing/terminal?session=worker"},
		{"garbage session", "/api/koolnas/missing/terminal?session=garbage"},
		{"empty session", "/api/koolnas/missing/terminal?session="},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", tc.path, nil)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			if w.Code == http.StatusBadRequest {
				t.Fatalf("session-validation 400 should be gone; got body: %s", w.Body.String())
			}
			if w.Code != http.StatusNotFound {
				t.Fatalf("expected 404 (no pods found), got %d: %s", w.Code, w.Body.String())
			}
			if !strings.Contains(w.Body.String(), "no pods found") {
				t.Errorf("expected 'no pods found' body, got %q", w.Body.String())
			}
		})
	}
}
