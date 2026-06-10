# BUILD

FROM docker.io/golang:1.26-alpine AS builder

WORKDIR /app

ENV CGO_ENABLED=0

COPY go.mod *.go ./

RUN go build -ldflags="-s -w" -o yamlscheck .

# RUN

FROM docker.io/alpine:3.24

RUN apk add --no-cache check-jsonschema yq

COPY --from=builder /app/yamlscheck /bin/yamlscheck

USER nobody

ENTRYPOINT ["/bin/yamlscheck"]
