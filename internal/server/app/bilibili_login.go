package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
)

var qrKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// Bilibili's confirmation stays in its mobile app. Only request the playback
// cookie; discard account-management and refresh cookies.
func biliQR(w http.ResponseWriter, r *http.Request, key string) {
	endpoint := "https://passport.bilibili.com/x/passport-login/web/qrcode/generate"
	if key != "" {
		if !qrKeyPattern.MatchString(key) {
			sendJSON(w, 400, errorBody{"Invalid QR key"})
			return
		}
		endpoint = "https://passport.bilibili.com/x/passport-login/web/qrcode/poll?qrcode_key=" + url.QueryEscape(key)
	}
	req, err := biliRequest(r.Context(), endpoint)
	if err != nil {
		sendJSON(w, 502, errorBody{"Login unavailable"})
		return
	}
	resp, err := biliClient.Do(req)
	if err != nil {
		sendJSON(w, 502, errorBody{"Login unavailable"})
		return
	}
	defer resp.Body.Close()
	var env struct {
		Code int
		Data struct {
			Code int
			URL  string
			Key  string `json:"qrcode_key"`
		}
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&env) != nil || env.Code != 0 {
		sendJSON(w, 502, errorBody{"Login unavailable"})
		return
	}
	if key == "" {
		u, err := url.Parse(env.Data.URL)
		if err != nil || u.Scheme != "https" || (u.Host != "passport.bilibili.com" && u.Host != "account.bilibili.com") || !qrKeyPattern.MatchString(env.Data.Key) {
			sendJSON(w, 502, errorBody{"Invalid QR response"})
			return
		}
		sendJSON(w, 200, map[string]string{"url": env.Data.URL, "key": env.Data.Key})
		return
	}
	if env.Data.Code == 0 {
		for _, cookie := range resp.Cookies() {
			if cookie.Name == "SESSDATA" && cookie.Value != "" {
				sendJSON(w, 200, map[string]string{"status": "ok", "credential": cookie.Value})
				return
			}
		}
	}
	status := "expired"
	switch env.Data.Code {
	case 86101:
		status = "waiting"
	case 86090:
		status = "scanned"
	}
	sendJSON(w, 200, map[string]string{"status": status})
}
