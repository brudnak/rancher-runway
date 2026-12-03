package runwayagent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// Exercise real HTTP framing, a disconnect, and new independent client
// connections without a host network listener or any cloud infrastructure.
type pipeListener struct {
	peers chan net.Conn
	done  chan struct{}
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.peers:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}
func (l *pipeListener) Close() error {
	select {
	case <-l.done:
	default:
		close(l.done)
	}
	return nil
}
func (l *pipeListener) Addr() net.Addr { return &net.UnixAddr{Name: "runway-test", Net: "unix"} }
func TestHostRetainsPlanAcrossIndependentClients(t *testing.T) {
	l := &pipeListener{peers: make(chan net.Conn), done: make(chan struct{})}
	var review string
	srv := &http.Server{Handler: hostRoutes(http.NotFoundHandler(), func(_ context.Context, name string, _ json.RawMessage) (any, error) {
		if name == "prepare_environment" {
			review = "fixture-review"
		}
		return map[string]string{"reviewId": review}, nil
	})}
	go srv.Serve(l)
	defer srv.Close()
	for _, name := range []string{"prepare_environment", "get_plan"} {
		tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			c, peer := net.Pipe()
			select {
			case l.peers <- peer:
				return c, nil
			case <-ctx.Done():
				c.Close()
				peer.Close()
				return nil, ctx.Err()
			}
		}}
		client := http.Client{Transport: tr}
		resp, err := client.Post(hostURL+"/internal/agent/plan/"+name, "application/json", bytes.NewBufferString("{}"))
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		tr.CloseIdleConnections()
		if err != nil || resp.StatusCode != 200 || !bytes.Contains(body, []byte("fixture-review")) {
			t.Fatalf("bad %s result: %s (%v)", name, body, err)
		}
	}
}

// Exercise the actual on-demand executable on hosts that permit Unix sockets.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "agent-host" {
		if err := Run(os.Args[1:], nil, os.Stdin, os.Stdout); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}
func TestDetachedHostSharesTheDesktopWorkspace(t *testing.T) {
	if !LocalHostSupported() {
		t.Skip("no Unix socket service on this platform")
	}
	root := t.TempDir()
	client, err := newClient(root)
	if err != nil {
		t.Fatal(err)
	}
	path, _ := socketPath(root)
	defer os.RemoveAll(filepath.Dir(path))
	probe, err := net.Listen("unix", path)
	if errors.Is(err, os.ErrPermission) {
		t.Skip("host denies private Unix socket listeners")
	}
	if err != nil {
		t.Fatal(err)
	}
	probe.Close()
	if err = os.Mkdir(filepath.Join(root, "terratest"), 0700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"go.mod": "module github.com/brudnak/ha-rancher-rke2\n", "tool-config.yml": "total_has: 1\n"} {
		if err = os.WriteFile(filepath.Join(root, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("RANCHER_RUNWAY_WORKSPACE", filepath.Join(root, "terratest"))
	if err = client.ensure(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer func() {
		req, _ := http.NewRequest("POST", hostURL+"/internal/agent/handoff", nil)
		req.Header.Set("X-Runway-Executable", "test-finished")
		if res, e := client.client.Do(req); e == nil {
			res.Body.Close()
		}
		client.transport.CloseIdleConnections()
	}()
	second, err := newClient(root)
	if err != nil {
		t.Fatal(err)
	}
	defer second.transport.CloseIdleConnections()
	if !second.alive(t.Context()) {
		t.Fatal("another client could not reconnect")
	}
	res, err := second.client.Get(hostURL + "/api/assistant/capabilities")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil || !bytes.Contains(data, []byte("my-work")) {
		t.Fatalf("wrong workspace catalog: %v", err)
	}
}
