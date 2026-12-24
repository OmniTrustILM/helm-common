{{- define "consumer.trusted.certificates.override" -}}
metadata:
  labels:
    app: {{ .Chart.Name }}
data:
  ca.crt: {{ .Values.trusted.certificates | b64enc }}
{{- end -}}

{{- define "consumer.util.base" -}}
kept: base
replaced: base
{{- end -}}

{{- define "consumer.util.override" -}}
replaced: override
added: {{ .Release.Name }}
{{- end -}}
