// Command taxi-integrations is the taxi integration service: driver
// matching (Matching) and payments (Payments) by the engine contract
// (reasonrd openapi --integrations ../.deps/pilot-model/src). It answers with model
// API commands with the system's token: TAXI_JWT_SECRET is the secret shared
// with the engine's auth: jwt; with --test-auth — with the test mode header
// (local debugging with reasonrd dev).
//
//	TAXI_JWT_SECRET=… taxi-integrations --engine http://localhost:8080 --drivers <id>,<id>
//	taxi-integrations --test-auth --drivers <id>   # reasonrd dev --integrations Matching=http://localhost:8090,Payments=http://localhost:8090
package main

import (
	"flag"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"os"
	"strings"
)

func main() {
	listen := flag.String("listen", ":8090", "the service address")
	engine := flag.String("engine", "http://localhost:8080", "the engine API address")
	drivers := flag.String("drivers", "", "the Matching drivers, comma-separated: Driver.Id in order")
	limit := flag.String("payments-limit", "1000", "Payments: larger payments are declined")
	testAuth := flag.Bool("test-auth", false, "answer the engine in test mode (reasonrd dev): without TAXI_JWT_SECRET")
	flag.Parse()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	secret := os.Getenv("TAXI_JWT_SECRET")
	s, err := newService(*engine, secret, strings.Split(*drivers, ","), *limit, log)
	if err == nil && secret == "" && !*testAuth {
		err = fmt.Errorf("set TAXI_JWT_SECRET or --test-auth")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "taxi-integrations:", err)
		os.Exit(2)
	}
	s.TestAuth = *testAuth
	log.Info("the taxi integration service", "listen", *listen, "engine", *engine)
	if err := http.ListenAndServe(*listen, s); err != nil {
		fmt.Fprintln(os.Stderr, "taxi-integrations:", err)
		os.Exit(1)
	}
}

// newService builds the service with the Matching and Payments systems.
func newService(engine, secret string, drivers []string, limit string, log *slog.Logger) (*Service, error) {
	l, ok := new(big.Rat).SetString(limit)
	if !ok {
		return nil, fmt.Errorf("--payments-limit: %q is not a number", limit)
	}
	m := &matching{}
	for _, d := range drivers {
		if d = strings.TrimSpace(d); d != "" {
			m.drivers = append(m.drivers, d)
		}
	}
	p := &payments{limit: l}
	return &Service{
		Engine: engine,
		Secret: []byte(secret),
		Roles:  map[string]string{"Matching": "matching", "Payments": "payments"},
		Handlers: map[string]Handler{
			"Matching/findDriver": m.findDriver,
			"Payments/charge":     p.charge,
		},
		Log: log,
	}, nil
}
