# Use official Golang image as builder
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
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -a -o inventory-service-mock main.go
RUN make licenses-report

# Use minimal image for deployment
FROM alpine:3.24

# The base image is only republished now and then, so pick up security fixes already in the Alpine repository.
RUN apk upgrade --no-cache

WORKDIR /app

# Copy the binary from builder
COPY --from=builder /app/inventory-service-mock .
RUN chgrp -R 0 /app/inventory-service-mock && chmod -R g=u /app/inventory-service-mock

# Expose the application port
EXPOSE 8084

# Run the application
CMD ["./inventory-service-mock"]
