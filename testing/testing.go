package mulyotest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mulyo-go/framework/auth"
	"gorm.io/gorm"
)

// TestClient provides a fluent HTTP test helper inspired by Laravel's Feature Tests.
type TestClient struct {
	t       testing.TB
	handler http.Handler
	headers map[string]string
	cookies []*http.Cookie
}

// Response wraps httptest.ResponseRecorder with fluent assertion methods.
type Response struct {
	t   testing.TB
	Rec *httptest.ResponseRecorder
}

// New creates a TestClient for the given http.Handler (e.g. *gin.Engine or *app.App).
func New(t testing.TB, handler http.Handler) *TestClient {
	return &TestClient{
		t:       t,
		handler: handler,
		headers: make(map[string]string),
	}
}

// WithHeader sets a persistent header for subsequent requests on this client.
func (tc *TestClient) WithHeader(key, value string) *TestClient {
	tc.headers[key] = value
	return tc
}

// WithCookie attaches a cookie for subsequent requests on this client.
func (tc *TestClient) WithCookie(c *http.Cookie) *TestClient {
	if c != nil {
		tc.cookies = append(tc.cookies, c)
	}
	return tc
}

// ActingAs issues a Bearer token for user and attaches Authorization header to subsequent requests.
func (tc *TestClient) ActingAs(user auth.UserInfo) *TestClient {
	tok, err := auth.IssueToken(user, time.Hour)
	if err != nil {
		tc.t.Fatalf("ActingAs failed to issue token: %v", err)
	}
	return tc.WithHeader("Authorization", "Bearer "+tok)
}

func (tc *TestClient) do(req *http.Request) *Response {
	for k, v := range tc.headers {
		req.Header.Set(k, v)
	}
	for _, c := range tc.cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	tc.handler.ServeHTTP(rec, req)
	return &Response{t: tc.t, Rec: rec}
}

func (tc *TestClient) Get(path string) *Response {
	return tc.do(httptest.NewRequest(http.MethodGet, path, nil))
}

func (tc *TestClient) PostForm(path string, form url.Values) *Response {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return tc.do(req)
}

func (tc *TestClient) PostJSON(path string, body interface{}) *Response {
	b, err := json.Marshal(body)
	if err != nil {
		tc.t.Fatalf("PostJSON marshal failed: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	return tc.do(req)
}

func (r *Response) AssertStatus(expected int) *Response {
	r.t.Helper()
	if r.Rec.Code != expected {
		r.t.Fatalf("expected status %d, got %d; body: %s", expected, r.Rec.Code, r.Rec.Body.String())
	}
	return r
}

func (r *Response) AssertOK() *Response {
	return r.AssertStatus(http.StatusOK)
}

func (r *Response) AssertSee(substr string) *Response {
	r.t.Helper()
	if !strings.Contains(r.Rec.Body.String(), substr) {
		r.t.Fatalf("expected body to contain %q, got: %s", substr, r.Rec.Body.String())
	}
	return r
}

func (r *Response) AssertHeader(key, expected string) *Response {
	r.t.Helper()
	if got := r.Rec.Header().Get(key); got != expected {
		r.t.Fatalf("expected header %s=%q, got %q", key, expected, got)
	}
	return r
}

func (r *Response) AssertJSON(key string, expected interface{}) *Response {
	r.t.Helper()
	var m map[string]interface{}
	if err := json.Unmarshal(r.Rec.Body.Bytes(), &m); err != nil {
		r.t.Fatalf("expected valid JSON body, got error: %v (%s)", err, r.Rec.Body.String())
	}
	got, exists := m[key]
	if !exists {
		r.t.Fatalf("expected JSON key %q to exist in %s", key, r.Rec.Body.String())
	}
	if fmt.Sprintf("%v", got) != fmt.Sprintf("%v", expected) {
		r.t.Fatalf("expected JSON[%q]=%v, got %v", key, expected, got)
	}
	return r
}

// RefreshDatabase wraps a test body in a database transaction that rolls back when done.
func RefreshDatabase(t testing.TB, db *gorm.DB, fn func(tx *gorm.DB)) {
	t.Helper()
	tx := db.Begin()
	if tx.Error != nil {
		t.Fatalf("failed to begin transaction: %v", tx.Error)
	}
	defer func() {
		_ = tx.Rollback().Error
	}()
	fn(tx)
}
