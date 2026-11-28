package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func node(name string, ready bool, roles ...string) *corev1.Node {
	labels := map[string]string{}
	for _, r := range roles {
		labels["node-role.kubernetes.io/"+r] = ""
	}
	status := corev1.ConditionFalse
	if ready {
		status = corev1.ConditionTrue
	}
	return &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: name, Labels: labels},
		Status: corev1.NodeStatus{
			Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: status}},
			Addresses:  []corev1.NodeAddress{{Type: corev1.NodeInternalIP, Address: "10.0.0." + name[len(name)-1:]}},
			NodeInfo:   corev1.NodeSystemInfo{KubeletVersion: "v1.0.0"},
		},
	}
}

func testRouter(t *testing.T, nodeName string) http.Handler {
	t.Helper()
	client := fake.NewClientset(node("cp-1", true, "control-plane"), node("worker-2", true), node("worker-3", false))
	return newRouter(client, nodeName, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestHealth(t *testing.T) {
	rec := httptest.NewRecorder()
	testRouter(t, "").ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Fatalf("unexpected body: %s", rec.Body.String())
	}
}

func TestNodesMarksCurrentNode(t *testing.T) {
	rec := httptest.NewRecorder()
	testRouter(t, "worker-2").ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/nodes", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var resp NodesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Count != 3 || resp.CurrentNode != "worker-2" {
		t.Fatalf("count=%d currentNode=%q", resp.Count, resp.CurrentNode)
	}
	for _, n := range resp.Nodes {
		if n.Current != (n.Name == "worker-2") {
			t.Errorf("node %s: current=%v", n.Name, n.Current)
		}
		if n.Name == "cp-1" && (len(n.Roles) != 1 || n.Roles[0] != "control-plane") {
			t.Errorf("cp-1 roles = %v", n.Roles)
		}
		if n.Name == "worker-3" && n.Ready {
			t.Errorf("worker-3 should not be ready")
		}
	}
}

func TestMethodNotAllowed(t *testing.T) {
	rec := httptest.NewRecorder()
	testRouter(t, "").ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/nodes", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
}
