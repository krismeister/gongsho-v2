// Package app is the guest HTTP adapter (docs/02 §3). Exactly one JSON
// request envelope on stdin, one bounded response envelope on stdout.
package app

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// MaxBodyBytes bounds request/response bodies (docs/02 §7: 1 MiB each).
const MaxBodyBytes = 1 << 20

// MaxEnvelopeBytes caps the total encoded envelope (2 MiB).
const MaxEnvelopeBytes = 2 << 20

// RequestEnvelope is the host-supplied invocation (stdin).
type RequestEnvelope struct {
	Method         string              `json:"method"`
	Path           string              `json:"path"`
	Query          string              `json:"query"`
	Headers        map[string][]string `json:"headers"`
	BodyB64        string              `json:"body_b64"`
	RequestID      string              `json:"request_id"`
	DeadlineUnixMs int64               `json:"deadline_unix_ms"`
}

// ResponseEnvelope is the guest response (stdout).
type ResponseEnvelope struct {
	Status  int                 `json:"status"`
	Headers map[string][]string `json:"headers"`
	BodyB64 string              `json:"body_b64"`
}

// Run reads one envelope, serves it with h, and emits one envelope.
// It is main() for the guest command module.
func Run(h http.Handler) error {
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, MaxEnvelopeBytes+1))
	if err != nil {
		return err
	}
	if len(raw) > MaxEnvelopeBytes {
		return writeEnvelope(413, nil, []byte("envelope too large"))
	}
	var in RequestEnvelope
	if err := json.Unmarshal(raw, &in); err != nil {
		return writeEnvelope(400, nil, []byte("bad envelope: "+err.Error()))
	}
	body := []byte{}
	if in.BodyB64 != "" {
		b, err := base64.StdEncoding.DecodeString(in.BodyB64)
		if err != nil || len(b) > MaxBodyBytes {
			return writeEnvelope(400, nil, []byte("bad body"))
		}
		body = b
	}
	u := &url.URL{Path: in.Path, RawQuery: in.Query}
	req, err := http.NewRequest(in.Method, u.String(), strings.NewReader(string(body)))
	if err != nil {
		return writeEnvelope(400, nil, []byte("bad request"))
	}
	for k, vs := range in.Headers {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	req.Header.Set("X-Request-ID", in.RequestID)
	rec := &recorder{headers: http.Header{}}
	h.ServeHTTP(rec, req)
	status := rec.status
	if status == 0 {
		status = 200
	}
	if status < 200 || status > 599 {
		status = 500
	}
	return writeEnvelope(status, rec.headers, rec.body)
}

func writeEnvelope(status int, hdr http.Header, body []byte) error {
	if len(body) > MaxBodyBytes {
		status, body = 500, []byte("response too large")
		hdr = nil
	}
	out := ResponseEnvelope{
		Status:  status,
		Headers: map[string][]string(hdr),
		BodyB64: base64.StdEncoding.EncodeToString(body),
	}
	if out.Headers == nil {
		out.Headers = map[string][]string{}
	}
	enc, _ := json.Marshal(out)
	enc = append(enc, '\n')
	_, err := os.Stdout.Write(enc)
	return err
}

// JSON writes a JSON response with status.
func JSON(w http.ResponseWriter, status int, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		Fail(w, 500, "INTERNAL", "encode error")
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, err = w.Write(b)
	return err
}

// Fail writes a bounded JSON error.
func Fail(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"code": code, "message": message})
}

type recorder struct {
	headers http.Header
	body    []byte
	status  int
}

func (r *recorder) Header() http.Header { return r.headers }
func (r *recorder) Write(b []byte) (int, error) {
	if len(r.body)+len(b) > MaxBodyBytes {
		return 0, io.ErrShortWrite
	}
	r.body = append(r.body, b...)
	return len(b), nil
}
func (r *recorder) WriteHeader(s int) { r.status = s }
