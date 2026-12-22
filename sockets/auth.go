package sockets

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

func hmacSHA256Hex(secret, message string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(message))
	return hex.EncodeToString(mac.Sum(nil))
}

// verifyChannelAuth checks a subscribe auth string "{key}:{signature}".
// Private:  HMAC(secret, "socket_id:channel")
// Presence: HMAC(secret, "socket_id:channel:channel_data")
func verifyChannelAuth(app App, socketID, channel, channelData, auth string) bool {
	key, sig, ok := strings.Cut(auth, ":")
	if !ok || key != app.Key {
		return false
	}
	message := socketID + ":" + channel
	if channelData != "" {
		message += ":" + channelData
	}
	expected := hmacSHA256Hex(app.Secret, message)
	return hmac.Equal([]byte(sig), []byte(expected))
}

// verifySigninAuth checks pusher:signin auth:
// HMAC(secret, "socket_id::user::{user_data}")
func verifySigninAuth(app App, socketID, userData, auth string) bool {
	key, sig, ok := strings.Cut(auth, ":")
	if !ok || key != app.Key {
		return false
	}
	expected := hmacSHA256Hex(app.Secret, socketID+"::user::"+userData)
	return hmac.Equal([]byte(sig), []byte(expected))
}

// verifyRESTAuth validates Pusher's signed-query REST authentication.
// The signature covers "METHOD\nPATH\nsorted_query" where sorted_query
// excludes auth_signature itself. POST bodies are bound via body_md5.
func verifyRESTAuth(app App, r *http.Request, body []byte) error {
	q := r.URL.Query()
	if q.Get("auth_key") != app.Key {
		return fmt.Errorf("invalid auth_key")
	}
	if q.Get("auth_version") != "1.0" {
		return fmt.Errorf("invalid auth_version")
	}
	ts, err := strconv.ParseInt(q.Get("auth_timestamp"), 10, 64)
	if err != nil {
		return fmt.Errorf("invalid auth_timestamp")
	}
	if diff := time.Now().Unix() - ts; diff > 600 || diff < -600 {
		return fmt.Errorf("auth_timestamp out of range")
	}
	if r.Method == http.MethodPost && len(body) > 0 {
		sum := md5.Sum(body)
		if q.Get("body_md5") != hex.EncodeToString(sum[:]) {
			return fmt.Errorf("invalid body_md5")
		}
	}
	sig := q.Get("auth_signature")
	if sig == "" {
		return fmt.Errorf("missing auth_signature")
	}
	expected := hmacSHA256Hex(app.Secret, restStringToSign(r.Method, r.URL.Path, q))
	if !hmac.Equal([]byte(sig), []byte(expected)) {
		return fmt.Errorf("invalid auth_signature")
	}
	return nil
}

func restStringToSign(method, path string, q url.Values) string {
	keys := make([]string, 0, len(q))
	for k := range q {
		if k == "auth_signature" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+q.Get(k))
	}
	return method + "\n" + path + "\n" + strings.Join(parts, "&")
}

// originAllowed reports whether a browser Origin may connect to the app.
// Non-browser clients send no Origin and are allowed (the app key plus
// channel auth are the security boundary there, as with Pusher).
func originAllowed(app App, origin string) bool {
	if origin == "" || len(app.AllowedOrigins) == 0 {
		return true
	}
	host := origin
	if u, err := url.Parse(origin); err == nil && u.Host != "" {
		host = u.Host
	}
	for _, allowed := range app.AllowedOrigins {
		allowed = strings.TrimSpace(allowed)
		if allowed == "*" || allowed == origin || allowed == host {
			return true
		}
		if u, err := url.Parse(allowed); err == nil && u.Host == host && u.Host != "" {
			return true
		}
		// Wildcard subdomain: *.example.com
		if strings.HasPrefix(allowed, "*.") && strings.HasSuffix(host, allowed[1:]) {
			return true
		}
	}
	return false
}
