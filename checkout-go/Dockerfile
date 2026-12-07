FROM --platform=$BUILDPLATFORM golang:1.27 AS builder
ARG BUILDPLATFORM
ARG TARGETPLATFORM
ARG TARGETOS
ARG TARGETARCH
ARG TARGETVARIANT

WORKDIR /app

# Copy the Go modules manifest files
COPY go.mod go.sum ./
RUN go mod download

# Copy the source code
COPY . .

# Build the application with static linking
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -a -o checkout .
RUN make licenses-report

# Use minimal image for deployment
FROM alpine:3.25

# The base image is only republished now and then, so pick up security fixes already in the Alpine repository.
RUN apk upgrade --no-cache

WORKDIR /app

# Copy the binary from builder
COPY --from=builder /app/checkout .
RUN chgrp -R 0 /app/checkout && chmod -R g=u /app/checkout

# Expose the application port
EXPOSE 8085

# Run the application
CMD ["./checkout"]