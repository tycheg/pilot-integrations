// Command fareline-integrations is the Fareline integration service by the
// engine contract (reasonrd openapi --integrations ../.deps/pilot-model/src):
// address search (Geocoder.suggest) on Photon and routes (Routing.route)
// on OSRM, both on the OpenStreetMap extract of the metro area. Requests
// the engine sends are answered with model API commands with the system's
// token: FARELINE_JWT_SECRET is the secret shared with the engine's auth:
// jwt; with --test-auth — with the test mode header (reasonrd dev).
//
//	fareline-integrations --photon http://localhost:2322 --osrm http://localhost:5000
//	reasonrd dev --integrations Geocoder=http://localhost:8090,Routing=http://localhost:8090 src
package main

import (
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

func main() {
	listen := flag.String("listen", ":8090", "the service address")
	engine := flag.String("engine", "http://localhost:8080", "the engine API address")
	photon := flag.String("photon", "http://localhost:2322", "Photon, the address search")
	osrm := flag.String("osrm", "http://localhost:5000", "OSRM, the routes")
	near := flag.String("near", "30.2672,-97.7431", "lat,lon: the address search prefers places near it; empty — anywhere")
	testAuth := flag.Bool("test-auth", false, "answer the engine in test mode (reasonrd dev): without FARELINE_JWT_SECRET")
	flag.Parse()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	secret := os.Getenv("FARELINE_JWT_SECRET")
	s, err := newService(*engine, secret, *photon, *osrm, *near, log)
	if err == nil && secret == "" && !*testAuth {
		err = fmt.Errorf("set FARELINE_JWT_SECRET or --test-auth")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "fareline-integrations:", err)
		os.Exit(2)
	}
	s.TestAuth = *testAuth
	log.Info("the Fareline integration service", "listen", *listen, "engine", *engine, "photon", *photon, "osrm", *osrm)
	if err := http.ListenAndServe(*listen, s); err != nil {
		fmt.Fprintln(os.Stderr, "fareline-integrations:", err)
		os.Exit(1)
	}
}

// newService builds the service with the Geocoder and Routing systems.
func newService(engine, secret, photon, osrm, near string, log *slog.Logger) (*Service, error) {
	client := &http.Client{Timeout: 1500 * time.Millisecond} // the engine waits 2 s for an external query
	g := &geocoder{url: photon, limit: 5, client: client}
	if near != "" {
		lat, lon, ok := strings.Cut(near, ",")
		la, err1 := strconv.ParseFloat(strings.TrimSpace(lat), 64)
		lo, err2 := strconv.ParseFloat(strings.TrimSpace(lon), 64)
		if !ok || err1 != nil || err2 != nil {
			return nil, fmt.Errorf("--near: %q is not lat,lon", near)
		}
		g.near = &Place{Lat: la, Lon: lo}
	}
	r := &router{url: osrm, client: client}
	return &Service{
		Engine: engine,
		Secret: []byte(secret),
		Roles:  map[string]string{"Geocoder": "geocoder", "Routing": "routing"},
		Queries: map[string]QueryHandler{
			"Geocoder/suggest": g.suggest,
			"Routing/route":    r.route,
		},
		Log: log,
	}, nil
}
