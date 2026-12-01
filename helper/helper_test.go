package helper

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestEscapeColumnPreventsSQLi(t *testing.T) {
	valid := map[string]string{
		"name":         "`name`",
		"users.email":  "`users`.`email`",
		"t1.created_at": "`t1`.`created_at`",
	}
	for in, want := range valid {
		if got := escapeColumn(in); got != want {
			t.Errorf("escapeColumn(%q) = %q, want %q", in, got, want)
		}
	}

	malicious := []string{
		"",
		"id` OR 1=1 --",
		"users.id; DROP TABLE users",
		"1invalid",
		"col name",
		"a..b",
	}
	for _, in := range malicious {
		if got := escapeColumn(in); got != "" {
			t.Errorf("escapeColumn(%q) = %q, want empty string", in, got)
		}
	}
}

func TestNormalizeComparisonOperator(t *testing.T) {
	if got := normalizeComparisonOperator(">="); got != ">=" {
		t.Fatalf("expected >=, got %q", got)
	}
	if got := normalizeComparisonOperator("= 1 OR 1=1 --"); got != "=" {
		t.Fatalf("expected fallback =, got %q", got)
	}
}

func TestResponsePaginatedZeroPerPage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	ResponsePaginated(c, "ok", []string{"a"}, 0, 0, 25)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"total_pages":3`) {
		t.Fatalf("expected total_pages:3 with default perPage=10, got %s", w.Body.String())
	}
}

func TestResponseRedirectBackBlocksOpenRedirect(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name     string
		referer  string
		expected string
	}{
		{"External host blocked", "https://evil.example.com/phish", "/home"},
		{"Protocol-relative blocked", "//evil.example.com/phish", "/home"},
		{"Same host allowed", "http://localhost:8080/dashboard", "http://localhost:8080/dashboard"},
		{"Relative path allowed", "/products?page=2", "/products?page=2"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			req := httptest.NewRequest(http.MethodPost, "http://localhost:8080/submit", nil)
			req.Header.Set("Referer", tc.referer)
			c.Request = req

			ResponseRedirectBack(c, "/home", "", "")
			if loc := w.Header().Get("Location"); loc != tc.expected {
				t.Fatalf("Location = %q, want %q", loc, tc.expected)
			}
		})
	}
}

func TestValidateStructNoPanicOnInvalidInput(t *testing.T) {
	if errs := ValidateStruct(nil); len(errs) == 0 {
		t.Fatal("expected error for nil input")
	}
	if errs := ValidateStruct("not-a-struct"); len(errs) == 0 {
		t.Fatal("expected error for non-struct input")
	}
}

func TestSanitizeHTML(t *testing.T) {
	got := SanitizeHTML(`<b>Hello</b> <script>alert(1)</script><img src=x onerror=alert(1)`)
	if strings.Contains(got, "<script") || strings.Contains(got, "onerror") {
		t.Fatalf("expected XSS payload stripped, got %q", got)
	}
	if got != "Hello" {
		t.Fatalf("expected %q, got %q", "Hello", got)
	}
}

func TestStringHelpers(t *testing.T) {
	if got := StrKebab("UserProfile"); got != "user-profile" {
		t.Fatalf("StrKebab(UserProfile) = %q, want user-profile", got)
	}
	if got := StrSnake("UserProfile"); got != "user_profile" {
		t.Fatalf("StrSnake(UserProfile) = %q, want user_profile", got)
	}
	if got := StrLimit("Halo 🌍 Dunia", 6, "..."); got != "Halo 🌍..." {
		t.Fatalf("StrLimit UTF-8 = %q, want %q", got, "Halo 🌍...")
	}
	if got := StrLimit("abc", -5, "..."); got != "" {
		t.Fatalf("StrLimit negative = %q, want empty", got)
	}
	if got := StrRandom(-1); got != "" {
		t.Fatalf("StrRandom(-1) = %q, want empty", got)
	}
	if got := StrTitle("hello world"); got != "Hello World" {
		t.Fatalf("StrTitle = %q, want Hello World", got)
	}
}
