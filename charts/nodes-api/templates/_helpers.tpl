{{- define "nodes-api.name" -}}nodes-api{{- end }}

{{- define "nodes-api.labels" -}}
app.kubernetes.io/name: {{ include "nodes-api.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Values.image.tag | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ .Chart.Name }}-{{ .Chart.Version }}
{{- end }}

{{- define "nodes-api.selectorLabels" -}}
app.kubernetes.io/name: {{ include "nodes-api.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}
