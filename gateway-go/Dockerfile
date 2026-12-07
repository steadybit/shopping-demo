# Build context: the repository root, for the shopping UI next to the gateway.
#   docker build -f gateway-go/Dockerfile .

# The UI, built once on the build platform: it is the same for every architecture.
FROM --platform=$BUILDPLATFORM node:22-alpine AS ui
WORKDIR /ui
COPY shopping-ui/package.json shopping-ui/package-lock.json ./
# The npm of CI (build.yml), which writes the lock file: the npm of the node
# image may refuse it.
RUN npm install -g npm@12 --no-audit --no-fund && npm ci --no-audit --no-fund
COPY shopping-ui/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27 AS builder
ARG TARGETOS
ARG TARGETARCH

WORKDIR /app
COPY gateway-go/go.mod gateway-go/go.sum ./
RUN go mod download
COPY gateway-go/ ./
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o gateway .
RUN make licenses-report

FROM alpine:3.25

# The base image is only republished now and then, so pick up security fixes already in the Alpine repository.
RUN apk upgrade --no-cache

WORKDIR /app
COPY --from=builder /app/gateway .
COPY --from=builder /app/licenses /licenses
COPY --from=ui /ui/build ./static
RUN chgrp -R 0 /app && chmod -R g=u /app

EXPOSE 8080
CMD ["./gateway"]
