# Pilot: integrations

The integrators' part: the `fareline-integrations` service — address search (`Geocoder.suggest`) on [Photon](https://github.com/komoot/photon) and routes (`Routing.route`) on [OSRM](https://project-osrm.org), both on OpenStreetMap data of the Austin metro area; riders' cards and the payments of card rides (`Stripe`) on the [Stripe API](https://docs.stripe.com/api). Integrators read the model ([pilot-model](https://github.com/tycheg/pilot-model)) but do not edit it: `make deps` checks out the version the service is built against (`MODEL` in the Makefile) into `.deps/pilot-model` and puts its modules into the module cache; `PILOT_MODEL=<a checkout>` takes another one. The engine builds the service contract from the model:

```sh
reasonrd openapi --integrations .deps/pilot-model/src
```

The service answers the engine's external queries at once: `POST /queries/{System}/{query}` with the engine's JWT (checked against the engine's `/.well-known/jwks.json`), the arguments and the answer in JSON. It also takes the engine's requests (`POST /requests/{System}/{request}`, answered with a model API command from the system's role), and Stripe's events (`POST /stripe/webhook`, signed with `STRIPE_WEBHOOK_SECRET`).

| System | Query | Backend |
|---|---|---|
| `Geocoder` | `suggest(text)`: up to five places, near `--near` (Austin's center) | Photon `/api` |
| `Routing` | `route(from, to)`: meters and seconds by road | OSRM `/route/v1/driving` |

| System | Request | Stripe | Answer |
|---|---|---|---|
| `Stripe` | `attachCard`: a card the card form made | a customer for the rider's first card, `POST /v1/payment_methods/{pm}/attach` | `Card.CardAttached` (brand, last digits, expiry) or `CardDeclined` |
| | `authorize`: hold a ride's fare | `POST /v1/payment_intents` confirmed off session with a manual capture | `Payment.Authorized` or `Declined` |
| | `capture`: the ride is completed | `POST /v1/payment_intents/{id}/capture` | `Payment.Captured` or `CaptureFailed` |
| | `cancel`: the ride is cancelled | `POST /v1/payment_intents/{id}/cancel` | — |
| | `refund`: the office gives an amount back | `POST /v1/refunds` | `Payment.Refunded` |

Stripe's card errors are the model's declines; a fault of Stripe or the network is left to the model's timeouts (two minutes for a card or a hold). The engine's request key is Stripe's `Idempotency-Key`, so a repeated request charges nothing twice. A hold Stripe releases by itself (`payment_intent.canceled`, an authorization older than seven days) is the payment's decline. `STRIPE_SECRET_KEY` is an account's secret key (`sk_test_…` in test mode, where the card form offers Stripe's test cards); `--stripe http://localhost:12111 --stripe-mock` runs on [stripe-mock](https://github.com/stripe/stripe-mock), which checks the requests against Stripe's specification and answers fixed objects.

The map: `make map` downloads the metro area's extract (BBBike) and prepares the OSRM graph in `data/`; `docker compose up -d` starts OSRM, Photon (its US index downloads on the first start) and the service.

```sh
make map && docker compose up -d
reasonrd dev --integrations Geocoder=http://localhost:8090,Routing=http://localhost:8090 .deps/pilot-model/src
```

Without Docker, the service runs against any Photon and OSRM:

```sh
(cd src && go run . --test-auth --photon http://localhost:2322 --osrm http://localhost:5000)
```

Closer to production is `engine.yaml` (everything in memory, sign-in by JWT, a secret shared with the service):

```sh
export FARELINE_JWT_SECRET=$(openssl rand -hex 32) REASONR_MASTER_KEY=$(openssl rand -base64 32)
export REASONR_INTEGRATIONS_KEY="$(openssl ecparam -name prime256v1 -genkey | openssl pkcs8 -topk8 -nocrypt)"
reasonrd --config engine.yaml --model .deps/pilot-model/src &
(cd src && go run . --engine http://localhost:8080)
```

The tests run the service against stubs of Photon, OSRM and the Stripe API, and the model on `reasonrd` from PATH (or `REASONRD`) with this service: an operator books a ride, and its addresses, route and fare come from the map; a rider saves a card, books by card, Stripe holds the fare, and cancelling releases it. `STRIPE_MOCK=http://localhost:12111` runs the card ride on stripe-mock, `STRIPE_SECRET_KEY=sk_test_…` on an account's test mode.

```sh
make check   # gofmt, vet, staticcheck, the tests (make deps first; reasonrd from PATH: make tools)
docker build -t fareline-integrations src
```

A release is a tag `vX.Y.Z`; a new model version is `MODEL` in the Makefile.
