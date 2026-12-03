package runwayagent

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/brudnak/ha-rancher-rke2/internal/buildinfo"
	panel "github.com/brudnak/ha-rancher-rke2/terratest"
)

// The GUI and agent share one Setup editor, operation queue, and review ID.
// The private socket is never registered as a network-accessible MCP endpoint.
func LocalHostSupported() bool { return runtime.GOOS == "darwin" || runtime.GOOS == "linux" }
func socketPath(root string) (string, error) {
	if !LocalHostSupported() {
		return "", errors.New("background provisioning is available on macOS and Linux")
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	real, err = filepath.Abs(real)
	if err != nil {
		return "", err
	}
	key := sha256.Sum256([]byte(real))
	dir := filepath.Join("/tmp", fmt.Sprintf("runway-%d-%x", os.Getuid(), key[:10]))
	if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 || !ownedDirectory(info) {
		return "", errors.New("invalid private Runway socket directory")
	}
	return filepath.Join(dir, "panel.sock"), nil
}

type hostClient struct {
	transport *http.Transport
	client    *http.Client
	root      string
	mu        sync.Mutex
}

func newClient(root string) (*hostClient, error) {
	path, err := socketPath(root)
	if err != nil {
		return nil, err
	}
	tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", path)
	}}
	return &hostClient{transport: tr, client: &http.Client{Transport: tr}, root: root}, nil
}

const hostURL = "http://runway.local"

var executableVersion = sync.OnceValue(func() string {
	meta := buildinfo.Current()
	path, _ := os.Executable()
	identity := path + " " + meta.Version + " " + meta.BuildNumber + " " + meta.Commit
	if stat, err := os.Stat(path); err == nil {
		identity += fmt.Sprint(stat.Size(), stat.ModTime().UnixNano())
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(identity)))
})

func (h *hostClient) handoffIdleHost(ctx context.Context) error {
	req, _ := http.NewRequestWithContext(ctx, "POST", hostURL+"/internal/agent/handoff", nil)
	req.Header.Set("X-Runway-Executable", executableVersion())
	res, err := h.client.Do(req)
	if err != nil {
		return nil
	}
	res.Body.Close()
	if res.StatusCode != http.StatusAccepted {
		return nil
	}
	path, err := socketPath(h.root)
	if err != nil {
		return err
	}
	release, err := panel.LockAgentHost(ctx, path+".lock")
	if err != nil {
		return err
	}
	release()
	return nil
}
func (h *hostClient) alive(ctx context.Context) bool {
	probe, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(probe, "GET", hostURL+"/internal/agent/ping", nil)
	resp, err := h.client.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == 204
}
func (h *hostClient) ensure(ctx context.Context) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.alive(ctx) {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "agent-host", "-repo", h.root)
	detach(cmd)
	reader, writer, err := os.Pipe()
	if err != nil {
		return err
	}
	defer reader.Close()
	cmd.ExtraFiles = []*os.File{writer}
	cmd.Env = append(os.Environ(), "RANCHER_RUNWAY_AGENT_STARTUP_PIPE=1")
	if err = cmd.Start(); err != nil {
		writer.Close()
		return err
	}
	writer.Close()
	go cmd.Wait()
	wait, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	started := make(chan string, 1)
	go func() { line, _ := bufio.NewReader(reader).ReadString('\n'); started <- strings.TrimSpace(line) }()
	select {
	case <-wait.Done():
		return wait.Err()
	case message := <-started:
		switch message {
		case "ready":
			return nil
		case "busy": // Another starter holds the election lock.
		case "socket denied":
			return errSocketDenied
		default:
			return errors.New("could not initialize the Runway workspace: " + message)
		}
	}
	for {
		if h.alive(wait) {
			return nil
		}
		select {
		case <-wait.Done():
			return fmt.Errorf("Runway background service could not start: %w", wait.Err())
		case <-time.After(75 * time.Millisecond):
		}
	}
}
func callHost(ctx context.Context, root, name string, raw json.RawMessage) (any, error) {
	h, err := newClient(root)
	if err != nil {
		return nil, err
	}
	defer h.transport.CloseIdleConnections()
	if err = h.ensure(ctx); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", hostURL+"/internal/agent/plan/"+name, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	resp, err := h.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, fmt.Errorf("%s", bytes.TrimSpace(msg))
	}
	var result json.RawMessage
	err = json.NewDecoder(resp.Body).Decode(&result)
	return result, err
}

// Reverse proxy keeps streams and native panel routes available without the
// lifetime of a webview controlling background jobs.
func DesktopHandler(root string) (http.Handler, *panel.ControlPanelServer, func(), error) {
	h, err := newClient(root)
	if err != nil {
		return nil, nil, nil, err
	}
	startup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err = h.handoffIdleHost(startup); err != nil {
		return nil, nil, nil, err
	}
	// App sandboxes that prohibit local sockets still support the original
	// embedded desktop. Hold the same election lock while it owns the workspace.
	if err = h.ensure(context.Background()); err != nil {
		if !errors.Is(err, errSocketDenied) {
			return nil, nil, nil, err
		}
		path, err := socketPath(root)
		if err != nil {
			return nil, nil, nil, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		release, err := panel.LockAgentHost(ctx, path+".lock")
		if err != nil {
			return nil, nil, nil, err
		}
		server, handler, err := panel.StartHAControlPanelHandler(root)
		if err != nil {
			release()
			return nil, nil, nil, err
		}
		return handler, server, release, nil
	}
	u, _ := url.Parse(hostURL)
	proxy := httputil.NewSingleHostReverseProxy(u)
	proxy.Transport = h.transport
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/internal/") {
			http.NotFound(w, r)
			return
		}
		if err := h.ensure(r.Context()); err != nil {
			http.Error(w, err.Error(), 503)
			return
		}
		proxy.ServeHTTP(w, r)
	}), nil, h.transport.CloseIdleConnections, nil
}

var errSocketDenied = errors.New("this process cannot create Runway’s private local socket")

func serveHost(root string, ready io.Writer) error {
	path, err := socketPath(root)
	if err != nil {
		return err
	}
	lockCtx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	unlock, err := panel.LockAgentHost(lockCtx, path+".lock")
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			fmt.Fprintln(ready, "busy")
		}
		return err
	}
	defer unlock()
	// Only the lock holder can remove a dead predecessor's socket.
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	listener, err := net.Listen("unix", path)
	if errors.Is(err, os.ErrPermission) {
		fmt.Fprintln(ready, "socket denied")
		return errSocketDenied
	}
	if err != nil {
		return err
	}
	defer listener.Close()
	if err = os.Chmod(path, 0600); err != nil {
		return err
	}
	backend, handler, err := panel.StartHAControlPanelHandler(root)
	if err != nil {
		return err
	}
	stampAtStartup := executableVersion()
	mux := http.NewServeMux()
	mux.Handle("/", hostRoutes(handler, backend.AgentPlan))
	var mu sync.Mutex
	last := time.Now()
	active := 0
	closing := false
	server := http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		if closing {
			mu.Unlock()
			http.Error(w, "Runway is shutting down", 503)
			return
		}
		active++
		mu.Unlock()
		defer func() { mu.Lock(); active--; last = time.Now(); mu.Unlock() }()
		mux.ServeHTTP(w, r)
	})}
	mux.HandleFunc("POST /internal/agent/handoff", func(w http.ResponseWriter, r *http.Request) {
		stamp := r.Header.Get("X-Runway-Executable")
		if stamp == "" || stamp == stampAtStartup {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		mu.Lock()
		idle := active == 1 && !backend.AgentHostBusy()
		if idle {
			closing = true
		}
		mu.Unlock()
		if !idle {
			w.WriteHeader(http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusAccepted)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = server.Shutdown(ctx)
		}()
	})
	done := make(chan struct{})
	defer close(done)
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				mu.Lock()
				idle := active == 0 && time.Since(last) > 20*time.Minute && !backend.AgentHostBusy()
				if idle {
					closing = true
				}
				mu.Unlock()
				if idle {
					_ = server.Close()
					return
				}
			}
		}
	}()
	fmt.Fprintln(ready, "ready")
	err = server.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	stop, stopCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer stopCancel()
	return errors.Join(err, server.Shutdown(stop), backend.Shutdown(stop))
}

func hostRoutes(handler http.Handler, plan func(context.Context, string, json.RawMessage) (any, error)) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", handler)
	mux.HandleFunc("GET /internal/agent/ping", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	mux.HandleFunc("POST /internal/agent/plan/{name}", func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<10))
		if err != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		out, err := plan(r.Context(), r.PathValue("name"), raw)
		if err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
	return mux
}
