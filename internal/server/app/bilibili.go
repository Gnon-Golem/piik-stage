package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The provider API uses "data" for submissions and "result" for PGC.
var biliID = regexp.MustCompile(`^(BV[0-9A-Za-z]{10}|(?:ss|ep)[1-9][0-9]{0,14})$`)
var biliMetadataSlots = make(chan struct{}, 8)
var biliClient = &http.Client{Timeout: 10 * time.Second, CheckRedirect: noBiliRedirect}

func noBiliRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
func biliRequest(ctx context.Context, raw string) (*http.Request, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err == nil {
		r.Header.Set("Referer", "https://www.bilibili.com/")
		r.Header.Set("User-Agent", "Mozilla/5.0")
	}
	return r, err
}
func biliLookup(ctx context.Context, path string, q url.Values, credential string, out any) error {
	r, err := biliRequest(ctx, "https://api.bilibili.com"+path+"?"+q.Encode())
	if err != nil {
		return err
	}
	if credential != "" {
		c := http.Cookie{Name: "SESSDATA", Value: credential}
		if c.Valid() != nil {
			return errors.New("invalid account")
		}
		r.AddCookie(&c)
	}
	resp, err := biliClient.Do(r)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("provider HTTP %d", resp.StatusCode)
	}
	var env struct {
		Code         int
		Data, Result json.RawMessage
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&env); err != nil {
		return err
	}
	if env.Code != 0 {
		return fmt.Errorf("provider code %d", env.Code)
	}
	if len(env.Result) > 0 && env.Result[0] == '{' {
		return json.Unmarshal(env.Result, out)
	}
	return json.Unmarshal(env.Data, out)
}

type biliEpisode struct {
	URL      string `json:"url"`
	Title    string `json:"title"`
	Duration int    `json:"duration"`
}
type biliCatalog struct {
	Title    string        `json:"title"`
	Cover    string        `json:"cover"`
	Episodes []biliEpisode `json:"episodes"`
}
type biliView struct {
	Title, Pic string
	Pages      []struct {
		Part     string
		CID      int64
		Duration int
	}
}

func catalog(ctx context.Context, id, credential string) (biliCatalog, error) {
	var c biliCatalog
	if strings.HasPrefix(id, "BV") {
		var v biliView
		if err := biliLookup(ctx, "/x/web-interface/view", url.Values{"bvid": {id}}, credential, &v); err != nil {
			return c, err
		}
		c.Title, c.Cover = v.Title, v.Pic
		for i, p := range v.Pages {
			title := p.Part
			if len(v.Pages) == 1 {
				title = v.Title
			}
			c.Episodes = append(c.Episodes, biliEpisode{fmt.Sprintf("https://www.bilibili.com/video/%s?p=%d", id, i+1), title, p.Duration})
		}
	} else {
		key := "season_id"
		if strings.HasPrefix(id, "ep") {
			key = "ep_id"
		}
		var v struct {
			Title, Cover string
			Episodes     []struct {
				ID        int64
				Title     string
				LongTitle string `json:"long_title"`
				Duration  int
			}
		}
		if err := biliLookup(ctx, "/pgc/view/web/season", url.Values{key: {id[2:]}}, credential, &v); err != nil {
			return c, err
		}
		c.Title, c.Cover = v.Title, v.Cover
		for _, e := range v.Episodes {
			title := e.Title
			if e.LongTitle != "" {
				title += " · " + e.LongTitle
			}
			c.Episodes = append(c.Episodes, biliEpisode{"https://www.bilibili.com/bangumi/play/ep" + strconv.FormatInt(e.ID, 10), title, e.Duration / 1000})
		}
	}
	if len(c.Episodes) == 0 {
		return c, errors.New("no episodes")
	}
	if strings.HasPrefix(c.Cover, "http://") {
		c.Cover = "https://" + c.Cover[7:]
	}
	return c, nil
}
func (s *Server) handleBiliSource(w http.ResponseWriter, r *http.Request) {
	noStoreJSON(w)
	if !allowMethod(w, r, http.MethodPost) {
		return
	}
	if !s.allowedRequestOrigin(r) || (r.URL.Path != "/api/stage/bilibili" && r.URL.Path != "/api/stage/bilibili/comments" && !s.roomCreationAuthorized(r)) {
		sendJSON(w, 403, errorBody{"Site access required"})
		return
	}
	var body struct {
		Credential string
		Key        string
		ID         string
		Ticket     string
		Generation string
		Dash       bool
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body) != nil || len(body.Credential) > 512 {
		sendJSON(w, 400, errorBody{"Invalid request"})
		return
	}
	select {
	case biliMetadataSlots <- struct{}{}:
		defer func() { <-biliMetadataSlots }()
	default:
		sendJSON(w, 429, errorBody{"Provider busy"})
		return
	}
	if r.URL.Path == "/api/stage/bilibili/qr" {
		biliQR(w, r, body.Key)
		return
	}
	if r.URL.Path == "/api/stage/bilibili/account" {
		var account struct {
			IsLogin bool
		}
		if body.Credential == "" || biliLookup(r.Context(), "/x/web-interface/nav", nil, body.Credential, &account) != nil || !account.IsLogin {
			sendJSON(w, 401, errorBody{"Account unavailable"})
			return
		}
		sendJSON(w, 200, map[string]bool{"connected": true})
		return
	}
	if r.URL.Path == "/api/stage/bilibili/catalog" {
		if !biliID.MatchString(body.ID) {
			sendJSON(w, 400, errorBody{"Invalid video ID"})
			return
		}
		c, err := catalog(r.Context(), body.ID, body.Credential)
		if err != nil {
			sendJSON(w, 502, errorBody{"Catalog unavailable"})
			return
		}
		sendJSON(w, 200, c)
		return
	}
	sig := s.signaling.Load()
	if sig == nil {
		sendJSON(w, 503, errorBody{"Room unavailable"})
		return
	}
	raw, shared, ok := sig.CurrentWatchSource(body.Ticket, body.Generation)
	if !ok {
		sendJSON(w, 403, errorBody{"Room access required"})
		return
	}
	if shared != "" {
		body.Credential = shared
	}
	if r.URL.Path == "/api/stage/bilibili/comments" {
		comments, err := biliComments(r.Context(), raw, body.Credential)
		if err != nil {
			sendJSON(w, 502, errorBody{"Comments unavailable"})
			return
		}
		sendJSON(w, 200, comments)
		return
	}
	playback, err := biliPlayback(r.Context(), raw, body.Credential, body.Ticket, body.Generation, body.Dash)
	if err != nil {
		sendJSON(w, 502, errorBody{"Playback unavailable"})
		return
	}
	http.SetCookie(w, &http.Cookie{Name: mediaCookieName(body.Ticket), Value: body.Ticket, Path: "/api/stage/bilibili/media", HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: strings.HasPrefix(r.Header.Get("Origin"), "https://")})
	sendJSON(w, 200, playback)
}
