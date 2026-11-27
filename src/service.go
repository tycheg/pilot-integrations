package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Reply is a system's answer to the engine: a model API command from the system's role.
type Reply struct {
	Path string // for example /api/Trip/{id}/DriverFound
	Args any    // the command arguments; nil — no arguments
}

// Handler runs an engine request: body is the request arguments in
// canonical JSON (RFC §31.3). nil — the system has nothing to answer.
type Handler func(ctx context.Context, body []byte) (*Reply, error)

// Service is an integration service by the engine contract (RFC §18,
// reasonrd openapi --integrations): POST /requests/{System}/{request} with
// the engine's JWT. A request is accepted at once (202) and runs in the
// background; the answer is a model API command with the system's token.
type Service struct {
	Engine string // the engine API address
	Secret []byte // the shared secret of the engine's auth: jwt — signing system tokens
	// TestAuth: answer the engine in test mode (reasonrd dev):
	// Authorization: Test role=<role>, tenant=<tenant> instead of a token.
	TestAuth bool
	Roles    map[string]string  // system → its role in the model
	Handlers map[string]Handler // "System/request" → handler
	Log      *slog.Logger

	once   sync.Once
	keys   *keys
	client *http.Client
	mux    *http.ServeMux

	mu   sync.Mutex
	seen map[string]bool // the Idempotency-Key of accepted requests: a repeat does not run
}

func (s *Service) init() {
	s.once.Do(func() {
		s.client = &http.Client{Timeout: 10 * time.Second}
		s.keys = &keys{url: strings.TrimRight(s.Engine, "/") + "/.well-known/jwks.json", client: s.client}
		s.seen = map[string]bool{}
		s.mux = http.NewServeMux()
		s.mux.HandleFunc("POST /requests/{system}/{request}", s.request)
		s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	})
}

func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.init()
	s.mux.ServeHTTP(w, r)
}

func (s *Service) request(w http.ResponseWriter, r *http.Request) {
	system, name := r.PathValue("system"), r.PathValue("request")
	h := s.Handlers[system+"/"+name]
	if h == nil {
		http.Error(w, "unknown request "+system+"/"+name, http.StatusNotFound)
		return
	}
	tenant, key := r.Header.Get("X-Reasonr-Tenant"), r.Header.Get("Idempotency-Key")
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	claims, err := s.keys.verify(r.Context(), token, system)
	if err == nil && (claims["tenant"] != tenant || claims["jti"] != key || key == "") {
		err = fmt.Errorf("the tenant %q and the key %q do not match the JWT", tenant, key)
	}
	if err != nil {
		s.Log.Warn("an engine request is rejected", "system", system, "request", name, "err", err)
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	dup := s.seen[key]
	s.seen[key] = true
	s.mu.Unlock()
	w.WriteHeader(http.StatusAccepted)
	if dup {
		return
	}
	go s.run(system, name, tenant, h, body)
}

// run runs a request and sends the answer; an answer the engine did not
// accept because of a fault is repeated.
func (s *Service) run(system, name, tenant string, h Handler, body []byte) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	reply, err := h(ctx, body)
	if err != nil {
		s.Log.Error("the request did not run", "system", system, "request", name, "err", err)
		return
	}
	if reply == nil {
		return
	}
	for attempt := 1; ; attempt++ {
		status, out, err := s.send(ctx, system, tenant, reply)
		switch {
		case err == nil && status == http.StatusOK:
			s.Log.Info("the answer is accepted", "system", system, "tenant", tenant, "command", reply.Path)
			return
		case err == nil && status < 500:
			// The model rejected the answer (the order is already cancelled, etc.): a repeat will not help.
			s.Log.Warn("the model rejected the answer", "system", system, "command", reply.Path, "status", status, "body", out)
			return
		case attempt == 5 || ctx.Err() != nil:
			s.Log.Error("the answer is not delivered", "system", system, "command", reply.Path, "status", status, "err", err)
			return
		}
		time.Sleep(time.Duration(attempt) * 200 * time.Millisecond)
	}
}

func (s *Service) send(ctx context.Context, system, tenant string, reply *Reply) (int, string, error) {
	args := reply.Args
	if args == nil {
		args = struct{}{}
	}
	b, _ := json.Marshal(args)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(s.Engine, "/")+reply.Path, bytes.NewReader(b))
	if err != nil {
		return 0, "", err
	}
	if s.TestAuth {
		req.Header.Set("Authorization", "Test role="+s.Roles[system]+", tenant="+tenant)
	} else {
		now := time.Now()
		token := signHS256(s.Secret, map[string]any{"tid": "*", "roles": []string{s.Roles[system]}, "iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix()})
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-Reasonr-Tenant", tenant)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(out), nil
}
