package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type SessionManager struct {
	cookieName string
	ttl        time.Duration
	secure     bool
}

var Session *SessionManager

func InitSession() {
	name := Env("SESSION_COOKIE_NAME", "mulyo_session")
	ttlStr := Env("SESSION_TTL_SECONDS", "3600")
	ttlSeconds := parseInt(ttlStr, 3600)
	secure := strings.ToLower(Env("SESSION_COOKIE_SECURE", "false")) == "true"
	Session = &SessionManager{
		cookieName: name,
		ttl:        time.Duration(ttlSeconds) * time.Second,
		secure:     secure,
	}
}

func (s *SessionManager) CookieName() string {
	return s.cookieName
}

func (s *SessionManager) setCookie(w http.ResponseWriter, id string, maxAge int) {
	if w == nil {
		return
	}
	existing := w.Header().Values("Set-Cookie")
	if len(existing) > 0 {
		prefix := s.cookieName + "="
		filtered := make([]string, 0, len(existing))
		for _, v := range existing {
			if !strings.HasPrefix(v, prefix) {
				filtered = append(filtered, v)
			}
		}
		w.Header().Del("Set-Cookie")
		for _, v := range filtered {
			w.Header().Add("Set-Cookie", v)
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name:     s.cookieName,
		Value:    id,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   s.secure,
		SameSite: http.SameSiteStrictMode,
	})
}

func (s *SessionManager) resolveID(w http.ResponseWriter, r *http.Request) string {
	if r != nil {
		if cookie, err := r.Cookie(s.cookieName); err == nil && cookie.Value != "" {
			return cookie.Value
		}
	}
	id := newSessionID()
	s.setCookie(w, id, int(s.ttl.Seconds()))
	return id
}

func (s *SessionManager) loadByID(id string) map[string]interface{} {
	if SessionCache == nil || id == "" {
		return map[string]interface{}{}
	}
	key := "session:" + id
	v, ok := SessionCache.Get(key)
	if !ok {
		return map[string]interface{}{}
	}
	data, ok := v.(string)
	if !ok {
		return map[string]interface{}{}
	}
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(data), &m); err != nil {
		return map[string]interface{}{}
	}
	return m
}

func (s *SessionManager) saveByID(id string, data map[string]interface{}) {
	if SessionCache == nil || id == "" {
		return
	}
	b, err := json.Marshal(data)
	if err != nil {
		return
	}
	key := "session:" + id
	_ = SessionCache.Set(key, string(b), s.ttl)
}

func (s *SessionManager) deleteByID(id string) {
	if SessionCache == nil || id == "" {
		return
	}
	_ = SessionCache.Delete("session:" + id)
}

func (s *SessionManager) Get(r *http.Request, w http.ResponseWriter) map[string]interface{} {
	id := s.resolveID(w, r)
	return s.loadByID(id)
}

func (s *SessionManager) Save(r *http.Request, w http.ResponseWriter, data map[string]interface{}) {
	id := s.resolveID(w, r)
	s.saveByID(id, data)
}

func newSessionID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func parseInt(s string, def int) int {
	n := 0
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return def
		}
		n = n*10 + int(ch-'0')
	}
	if n == 0 {
		return def
	}
	return n
}

// GinSession membungkus SessionManager agar bisa dipakai dengan *gin.Context
type GinSession struct {
	mgr  *SessionManager
	id   string
	data map[string]interface{}
	w    http.ResponseWriter
	r    *http.Request
}

// StartSession mengembalikan session wrapper untuk Gin dengan ID konsisten sepanjang request.
func StartSession(ctx *gin.Context) *GinSession {
	if Session == nil {
		return &GinSession{data: map[string]interface{}{}}
	}
	// Jika sudah pernah dipanggil di request ini, reuse instance yang sama
	if existing, ok := ctx.Get("_mulyo_session"); ok {
		if gs, ok := existing.(*GinSession); ok && gs != nil {
			return gs
		}
	}
	id := Session.resolveID(ctx.Writer, ctx.Request)
	data := Session.loadByID(id)
	gs := &GinSession{
		mgr:  Session,
		id:   id,
		data: data,
		w:    ctx.Writer,
		r:    ctx.Request,
	}
	ctx.Set("_mulyo_session", gs)
	return gs
}

func (s *GinSession) ID() string {
	return s.id
}

func (s *GinSession) Get(key string) interface{} {
	if s.data == nil {
		return nil
	}
	return s.data[key]
}

func (s *GinSession) Set(key string, value interface{}) {
	if s.data == nil {
		s.data = make(map[string]interface{})
	}
	s.data[key] = value
	if s.mgr != nil {
		s.mgr.saveByID(s.id, s.data)
	}
}

// Regenerate mengganti session ID (mencegah session fixation saat login).
func (s *GinSession) Regenerate() {
	if s.mgr == nil {
		return
	}
	oldID := s.id
	newID := newSessionID()
	s.id = newID
	s.mgr.deleteByID(oldID)
	s.mgr.setCookie(s.w, newID, int(s.mgr.ttl.Seconds()))
	if s.data != nil {
		s.mgr.saveByID(s.id, s.data)
	}
}

func (s *GinSession) Destroy() {
	s.data = make(map[string]interface{})
	if s.mgr != nil {
		s.mgr.deleteByID(s.id)
		s.mgr.setCookie(s.w, "", -1)
	}
}

func (s *GinSession) GetAll() map[string]interface{} {
	if s.data == nil {
		return map[string]interface{}{}
	}
	return s.data
}

// --- Flash Messages ---

// SetFlash menyimpan flash message (one-time, auto-hapus setelah dibaca)
func (s *GinSession) SetFlash(key string, value interface{}) {
	s.Set("flash:"+key, value)
}

// GetFlash mengambil dan menghapus flash message
func (s *GinSession) GetFlash(key string) interface{} {
	if s.data == nil {
		return nil
	}
	val := s.data["flash:"+key]
	if val != nil {
		delete(s.data, "flash:"+key)
		if s.mgr != nil {
			s.mgr.saveByID(s.id, s.data)
		}
	}
	return val
}

// GetFlashes mengambil semua flash messages sekaligus (untuk template)
func (s *GinSession) GetFlashes() map[string]interface{} {
	result := make(map[string]interface{})
	if s.data == nil {
		return result
	}
	keysToDelete := []string{}
	for k, v := range s.data {
		if len(k) > 6 && k[:6] == "flash:" {
			result[k[6:]] = v
			keysToDelete = append(keysToDelete, k)
		}
	}
	for _, k := range keysToDelete {
		delete(s.data, k)
	}
	if len(keysToDelete) > 0 && s.mgr != nil {
		s.mgr.saveByID(s.id, s.data)
	}
	return result
}

// FlashSuccess convenience method
func (s *GinSession) FlashSuccess(msg string) {
	s.SetFlash("success", msg)
}

// FlashError convenience method
func (s *GinSession) FlashError(msg string) {
	s.SetFlash("error", msg)
}

// FlashWarning convenience method
func (s *GinSession) FlashWarning(msg string) {
	s.SetFlash("warning", msg)
}

// FlashInfo convenience method
func (s *GinSession) FlashInfo(msg string) {
	s.SetFlash("info", msg)
}
