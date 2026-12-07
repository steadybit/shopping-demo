{{/*
Whether a component is deployed. `lite: true` leaves out the JVM services
(fashion, hot-deals, ActiveMQ) and orders, whatever their own `enabled` says.
Each helper renders "true" or nothing, for use in `if`.
*/}}
{{- define "shop.fashion.enabled" -}}
{{- if and .Values.bestsellerFashion.enabled (not .Values.lite) }}true{{ end -}}
{{- end -}}

{{- define "shop.hotDeals.enabled" -}}
{{- if and .Values.hotDeals.enabled (not .Values.lite) }}true{{ end -}}
{{- end -}}

{{- define "shop.activemq.enabled" -}}
{{- if and .Values.activemq.enabled (not .Values.lite) }}true{{ end -}}
{{- end -}}

{{- define "shop.orders.enabled" -}}
{{- if and .Values.orders.enabled (not .Values.lite) }}true{{ end -}}
{{- end -}}

{{/* The Go gateway: always in lite mode, else when gateway.implementation is "go". */}}
{{- define "shop.gateway.go" -}}
{{- if or .Values.lite (eq (toString .Values.gateway.implementation) "go") }}true{{ end -}}
{{- end -}}

{{/*
A startup probe for a JVM, which may take minutes to start on a small cluster:
liveness and readiness wait until it succeeds, so a slow start does not end in
a restart loop. Pass a dict with "path" and "port".
*/}}
{{- define "shop.startupProbe" -}}
startupProbe:
  httpGet:
    path: {{ .path }}
    port: {{ .port }}
  periodSeconds: 5
  timeoutSeconds: 3
  # 5s x 60 = up to 5 minutes to start
  failureThreshold: 60
{{- end -}}
