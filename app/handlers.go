package main

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// NodeInfo is one entry in the /nodes response.
type NodeInfo struct {
	Name           string   `json:"name"`
	Roles          []string `json:"roles"`
	Ready          bool     `json:"ready"`
	KubeletVersion string   `json:"kubeletVersion"`
	InternalIP     string   `json:"internalIP"`
	Current        bool     `json:"current"`
}

// NodesResponse is the body of GET /nodes.
type NodesResponse struct {
	CurrentNode string     `json:"currentNode"`
	Count       int        `json:"count"`
	Nodes       []NodeInfo `json:"nodes"`
}

func newRouter(client kubernetes.Interface, nodeName string, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /health", instrument("/health", healthHandler()))
	mux.Handle("GET /nodes", instrument("/nodes", nodesHandler(client, nodeName, logger)))
	mux.Handle("GET /metrics", promhttp.Handler())
	return logRequests(logger, mux)
}

// healthHandler answers liveness and readiness probes. It deliberately does
// not call the Kubernetes API: if the API server is slow, restarting every
// pod of this service would not help and would make things worse.
func healthHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}

func nodesHandler(client kubernetes.Interface, nodeName string, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		list, err := client.CoreV1().Nodes().List(r.Context(), metav1.ListOptions{})
		if err != nil {
			logger.Error("listing nodes failed", "error", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "cannot list nodes from the Kubernetes API"})
			return
		}
		resp := NodesResponse{CurrentNode: nodeName, Nodes: make([]NodeInfo, 0, len(list.Items))}
		for _, n := range list.Items {
			resp.Nodes = append(resp.Nodes, toNodeInfo(n, nodeName))
		}
		resp.Count = len(resp.Nodes)
		writeJSON(w, http.StatusOK, resp)
	}
}

func toNodeInfo(n corev1.Node, currentNode string) NodeInfo {
	info := NodeInfo{
		Name:           n.Name,
		Roles:          []string{},
		KubeletVersion: n.Status.NodeInfo.KubeletVersion,
		Current:        n.Name == currentNode,
	}
	// Roles are labels like node-role.kubernetes.io/control-plane="".
	for label := range n.Labels {
		if role, ok := strings.CutPrefix(label, "node-role.kubernetes.io/"); ok && role != "" {
			info.Roles = append(info.Roles, role)
		}
	}
	sort.Strings(info.Roles)
	for _, c := range n.Status.Conditions {
		if c.Type == corev1.NodeReady {
			info.Ready = c.Status == corev1.ConditionTrue
		}
	}
	for _, a := range n.Status.Addresses {
		if a.Type == corev1.NodeInternalIP {
			info.InternalIP = a.Address
		}
	}
	return info
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// logRequests writes one JSON log line per request. Probe and scrape traffic
// (/health, /metrics) is logged at debug level so it doesn't drown real traffic.
func logRequests(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		level := slog.LevelInfo
		if r.URL.Path == "/health" || r.URL.Path == "/metrics" {
			level = slog.LevelDebug
		}
		logger.Log(r.Context(), level, "request",
			"method", r.Method, "path", r.URL.Path, "status", rec.status,
			"duration_ms", time.Since(start).Milliseconds())
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}
