package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestRide: the taxi model (pilot-model of the version make deps checks out,
// or PILOT_MODEL — a checkout of it) on the reasonrd engine with
// this integration service instead of fakes — an order finds a driver, and
// the ride is paid. jwt is the ../engine.yaml configuration (HS256 tokens),
// dev is reasonrd dev --integrations and the service's --test-auth. It needs
// reasonrd in PATH (or REASONRD — the path to it).
func TestRide(t *testing.T) {
	bin := reasonrd(t)
	src := model(t)
	d1, c1 := "00000000-0000-0000-0000-0000000000d1", "00000000-0000-0000-0000-0000000000c1"
	t.Run("jwt", func(t *testing.T) {
		secret := hex(32)
		engine := "http://" + freeAddr(t)
		svc, err := newService(engine, secret, []string{d1}, "1000", slog.New(slog.NewTextHandler(io.Discard, nil)))
		if err != nil {
			t.Fatal(err)
		}
		integrations := httptest.NewServer(svc)
		defer integrations.Close()
		start(t, bin, engine, integrations.URL, secret, src)
		token := func(claims map[string]any) string {
			claims["exp"] = time.Now().Add(time.Hour).Unix()
			return "Bearer " + signHS256([]byte(secret), claims)
		}
		ride(t, engine, token(map[string]any{"tid": "default", "roles": []string{"admin"}}),
			token(map[string]any{"tid": "default", "sub": d1, "actor_type": "Driver"}),
			token(map[string]any{"tid": "default", "sub": c1, "actor_type": "Customer"}))
	})
	t.Run("dev", func(t *testing.T) {
		addr := freeAddr(t)
		engine := "http://" + addr
		svc, err := newService(engine, "", []string{d1}, "1000", slog.New(slog.NewTextHandler(io.Discard, nil)))
		if err != nil {
			t.Fatal(err)
		}
		svc.TestAuth = true
		integrations := httptest.NewServer(svc)
		defer integrations.Close()
		run(t, engine, bin, "dev", "--listen", addr, "--watch", "0",
			"--integrations", "Matching="+integrations.URL+",Payments="+integrations.URL, src)
		ride(t, engine, "Test role=admin", "Test actor=Driver:"+d1, "Test actor=Customer:"+c1)
	})
}

// ride is a ride: the driver d1 is online, the order of the customer c1
// finds them (Matching) and is paid after the ride (Payments).
func ride(t *testing.T, engine, admin, driver, customer string) {
	d1, c1, o1 := "00000000-0000-0000-0000-0000000000d1", "00000000-0000-0000-0000-0000000000c1", "00000000-0000-0000-0000-0000000000a1"
	call(t, engine, "/api/Driver/"+d1+"/Register", admin, `{"driverName":"John","driverCar":{"plate":"A001AA77","model":"Kia Rio","carClass":"economy"}}`)
	call(t, engine, "/api/Driver/"+d1+"/GoOnline", driver, `{}`)
	call(t, engine, "/api/Customer/"+c1+"/SignUp", customer, `{"phoneNumber":"+79990000000"}`)
	call(t, engine, "/api/Customer/"+c1+"/OrderTaxi", customer,
		`{"orderId":"`+o1+`","orderRoute":{"from":{"lat":55.75,"lon":37.62},"to":{"lat":55.8,"lon":37.6},"distanceKm":3},"requestedClass":"economy"}`)
	wait(t, engine, o1, customer, "offered") // Matching answered DriverFound
	call(t, engine, "/api/Driver/"+d1+"/Accept", driver, `{}`)
	call(t, engine, "/api/Driver/"+d1+"/FinishRide", driver, `{}`)
	wait(t, engine, o1, customer, "paid") // Payments answered PaymentCaptured
}

// reasonrd is the path to the engine server; without it the test is skipped.
func reasonrd(t *testing.T) string {
	if testing.Short() {
		t.Skip("running reasonrd")
	}
	if p := os.Getenv("REASONRD"); p != "" {
		return p
	}
	p, err := exec.LookPath("reasonrd")
	if err != nil {
		t.Skip("no reasonrd in PATH")
	}
	return p
}

// model is the sources of the taxi model: PILOT_MODEL or .deps/pilot-model
// (make deps: pilot-model at the version of the Makefile, its modules in
// the module cache).
func model(t *testing.T) string {
	dir := os.Getenv("PILOT_MODEL")
	if dir == "" {
		dir = filepath.Join("..", ".deps", "pilot-model")
	}
	src, err := filepath.Abs(filepath.Join(dir, "src"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(src); err != nil {
		t.Fatalf("the model: %v (make deps)", err)
	}
	return src
}

// start starts reasonrd with the ../engine.yaml configuration: the ingress
// and integration service addresses are the test's own.
func start(t *testing.T, bin, engine, integrations, secret, src string) {
	cfg, err := os.ReadFile(filepath.Join("..", "engine.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(string(cfg), `listen: ":8080"`, fmt.Sprintf("listen: %q", strings.TrimPrefix(engine, "http://")), 1)
	text = strings.Replace(text, "url: http://localhost:8090", "url: "+integrations, 1)
	path := filepath.Join(t.TempDir(), "engine.yaml")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	master := make([]byte, 32)
	_, _ = rand.Read(master)
	t.Setenv("TAXI_JWT_SECRET", secret)
	t.Setenv("REASONR_MASTER_KEY", base64.StdEncoding.EncodeToString(master))
	t.Setenv("REASONR_INTEGRATIONS_KEY", string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})))
	run(t, engine, bin, "--config", path, "--model", src)
}

// run starts reasonrd with the arguments args and waits for its ingress engine.
func run(t *testing.T, engine, bin string, args ...string) {
	var log strings.Builder
	cmd := exec.Command(bin, args...)
	cmd.Stdout, cmd.Stderr = &log, &log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Signal(os.Interrupt)
		_ = cmd.Wait()
		if t.Failed() {
			t.Logf("reasonrd:\n%s", log.String())
		}
	})
	for deadline := time.Now().Add(15 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if resp, err := http.Get(engine + "/readyz"); err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("reasonrd did not start:\n%s", log.String())
		}
	}
}

func call(t *testing.T, engine, path, auth, body string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, engine+path, strings.NewReader(body))
	req.Header.Set("Authorization", auth)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if out, _ := io.ReadAll(resp.Body); resp.StatusCode != http.StatusOK {
		t.Fatalf("%s: %d %s", path, resp.StatusCode, out)
	}
}

// wait waits for an order status: the systems' answers arrive asynchronously.
func wait(t *testing.T, engine, order, auth, status string) {
	t.Helper()
	var body []byte
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		req, _ := http.NewRequest(http.MethodGet, engine+"/api/Order/Card?orderId="+order, nil)
		req.Header.Set("Authorization", auth)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ = io.ReadAll(resp.Body)
		resp.Body.Close()
		if strings.Contains(string(body), `"status":"`+status+`"`) {
			return
		}
	}
	t.Fatalf("order %s: want status %s, %s", order, status, body)
}

func freeAddr(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func hex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%x", b)
}
