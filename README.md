# Taxi: integrations

The integrators' part: the `taxi-integrations` service — driver matching (`Matching.findDriver`) and payments (`Payments.charge`). Integrators read the model ([pilot-model](https://github.com/tycheg/pilot-model)) but do not edit it: `make deps` checks out the version the service is built against (`MODEL` in the Makefile) into `.deps/pilot-model` and puts its modules into the module cache; `PILOT_MODEL=<a checkout>` takes another one. The engine builds the service contract from the model:

```sh
reasonrd openapi --integrations .deps/pilot-model/src
```

The service accepts `POST /requests/{System}/{request}` with the engine's JWT (checked against the engine's `/.well-known/jwks.json`), answers `202` at once and then answers the model with an API command from the system's role: `DriverFound` or `NoDriverFound`, `PaymentCaptured` or `PaymentDeclined`. A repeated request with the same `Idempotency-Key` does not run. The logic is for the example: the drivers come from the `--drivers` flag, and payments larger than `--payments-limit` are declined.

Local debugging is the model on `reasonrd dev` with this service instead of fakes: the named systems go to the service, the rest to fakes, and the service answers in test mode (`--test-auth`):

```sh
reasonrd dev --integrations Matching=http://localhost:8090,Payments=http://localhost:8090 .deps/pilot-model/src &
(cd src && go run . --test-auth --drivers <Driver.Id>)
```

Closer to production is `engine.yaml` (everything in memory, sign-in by JWT, a secret shared with the service):

```sh
export TAXI_JWT_SECRET=$(openssl rand -hex 32) REASONR_MASTER_KEY=$(openssl rand -base64 32)
export REASONR_INTEGRATIONS_KEY="$(openssl ecparam -name prime256v1 -genkey | openssl pkcs8 -topk8 -nocrypt)"
reasonrd --config engine.yaml --model .deps/pilot-model/src &
(cd src && go run . --engine http://localhost:8080 --drivers <Driver.Id>)
```

The test runs the model on `reasonrd` from PATH (or `REASONRD`) with this service in both modes: an order finds a driver, and the ride is paid.

```sh
make check   # gofmt, vet, staticcheck, the tests (make deps first; reasonrd from PATH: make tools)
docker build -t taxi-integrations src
```

A release is a tag `vX.Y.Z`; a new model version is `MODEL` in the Makefile.
