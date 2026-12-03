# Pilot: integrations

The integrators' part: the `fareline-integrations` service — address search (`Geocoder.suggest`) on [Photon](https://github.com/komoot/photon) and routes (`Routing.route`) on [OSRM](https://project-osrm.org), both on OpenStreetMap data of the Austin metro area. Integrators read the model ([pilot-model](https://github.com/tycheg/pilot-model)) but do not edit it: `make deps` checks out the version the service is built against (`MODEL` in the Makefile) into `.deps/pilot-model` and puts its modules into the module cache; `PILOT_MODEL=<a checkout>` takes another one. The engine builds the service contract from the model:

```sh
reasonrd openapi --integrations .deps/pilot-model/src
```

The service answers the engine's external queries at once: `POST /queries/{System}/{query}` with the engine's JWT (checked against the engine's `/.well-known/jwks.json`), the arguments and the answer in JSON. It also takes the engine's requests (`POST /requests/{System}/{request}`, answered with a model API command from the system's role); the systems with requests come at T3 (Matching) and T4 (Payments).

| System | Query | Backend |
|---|---|---|
| `Geocoder` | `suggest(text)`: up to five places, near `--near` (Austin's center) | Photon `/api` |
| `Routing` | `route(from, to)`: meters and seconds by road | OSRM `/route/v1/driving` |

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

The tests run the service against stubs of Photon and OSRM, and the model on `reasonrd` from PATH (or `REASONRD`) with this service in both modes: an operator books a ride, and its addresses, route and fare come from the map.

```sh
make check   # gofmt, vet, staticcheck, the tests (make deps first; reasonrd from PATH: make tools)
docker build -t fareline-integrations src
```

A release is a tag `vX.Y.Z`; a new model version is `MODEL` in the Makefile.
