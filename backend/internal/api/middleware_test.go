package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAllowRoles(t *testing.T) {
	ok := func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }
	h := allowRoles([]string{"admin"}, ok)

	cases := []struct {
		name string
		user *CurrentUser
		want int
	}{
		{"admin allowed", &CurrentUser{Role: "admin"}, http.StatusOK},
		{"handler refused", &CurrentUser{Role: "handler"}, http.StatusForbidden},
		{"user refused", &CurrentUser{Role: "user"}, http.StatusForbidden},
		{"no user in context refused", nil, http.StatusForbidden},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			if c.user != nil {
				r = withUser(r, c.user)
			}
			w := httptest.NewRecorder()
			h(w, r)
			if w.Code != c.want {
				t.Errorf("status = %d, want %d", w.Code, c.want)
			}
		})
	}
}

func TestDecodeJSON(t *testing.T) {
	type body struct {
		Email string `json:"email"`
	}
	cases := []struct {
		name, ct, body string
		wantErr        bool
	}{
		{"valid", "application/json", `{"email":"a@b.co"}`, false},
		{"charset ok", "application/json; charset=utf-8", `{"email":"a@b.co"}`, false},
		{"form content type refused", "application/x-www-form-urlencoded", `{"email":"a@b.co"}`, true},
		{"unknown field (role) refused", "application/json", `{"email":"a@b.co","role":"admin"}`, true},
		{"two objects refused", "application/json", `{"email":"a"}{"email":"b"}`, true},
		{"malformed refused", "application/json", `{"email":`, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/", strings.NewReader(c.body))
			r.Header.Set("Content-Type", c.ct)
			var b body
			err := decodeJSON(httptest.NewRecorder(), r, &b)
			if (err != nil) != c.wantErr {
				t.Errorf("err = %v, wantErr %v", err, c.wantErr)
			}
		})
	}
}

func TestValidEmail(t *testing.T) {
	for e, want := range map[string]bool{
		"a@b.co":             true,
		"first.last@corp.in": true,
		"Name <a@b.co>":      false,
		"no-at-sign":         false,
		"":                   false,
		"a@b.co, c@d.co":     false,
	} {
		if got := validEmail(e); got != want {
			t.Errorf("validEmail(%q) = %v, want %v", e, got, want)
		}
	}
}
