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
	"time"
)

// Adapted from SyncTV v1.0.19's public Bilibili view/playurl resolver.
// Only metadata comes through Piik. Browser media requests go to the provider.
var biliVideoID = regexp.MustCompile(`^BV[0-9A-Za-z]{10}$`)
var biliMetadataSlots = make(chan struct{}, 4)

var biliClient = &http.Client{
	Timeout:       5 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

type biliEnvelope[T any] struct {
	Code int `json:"code"`
	Data T   `json:"data"`
}

func biliLookup[T any](ctx context.Context, path string, query url.Values, out *biliEnvelope[T]) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.bilibili.com"+path+"?"+query.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Referer", "https://www.bilibili.com/")
	resp, err := biliClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("provider HTTP %d", resp.StatusCode)
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(out); err != nil {
		return err
	}
	if out.Code != 0 {
		return errors.New("provider declined lookup")
	}
	return nil
}

func (s *Server) handleBiliSource(w http.ResponseWriter, r *http.Request) {
	noStoreJSON(w)
	if !allowMethod(w, r, http.MethodPost) {
		return
	}
	if !s.allowedRequestOrigin(r) || !s.roomCreationAuthorized(r) {
		sendJSON(w, 403, errorBody{"Site access required"})
		return
	}
	q := r.URL.Query()
	id := q.Get("bvid")
	page, err := strconv.Atoi(q.Get("p"))
	if !biliVideoID.MatchString(id) || err != nil || page < 1 || page > 10000 {
		sendJSON(w, 400, errorBody{"Invalid Bilibili video"})
		return
	}
	select {
	case biliMetadataSlots <- struct{}{}:
		defer func() { <-biliMetadataSlots }()
	default:
		sendJSON(w, 429, errorBody{"Provider busy"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 7*time.Second)
	defer cancel()
	var detail biliEnvelope[struct {
		Pages []struct {
			CID int64 `json:"cid"`
		} `json:"pages"`
	}]
	query := url.Values{"bvid": {id}}
	if err := biliLookup(ctx, "/x/web-interface/view", query, &detail); err != nil || page > len(detail.Data.Pages) {
		sendJSON(w, 502, errorBody{"Provider metadata unavailable"})
		return
	}
	query.Set("cid", strconv.FormatInt(detail.Data.Pages[page-1].CID, 10))
	query.Set("qn", "32")
	query.Set("fnval", "1")
	query.Set("platform", "html5")
	var media biliEnvelope[struct {
		DURL []struct {
			URL string `json:"url"`
		} `json:"durl"`
	}]
	if err := biliLookup(ctx, "/x/player/playurl", query, &media); err == nil && len(media.Data.DURL) == 1 {
		u, err := url.Parse(media.Data.DURL[0].URL)
		if err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil {
			sendJSON(w, 200, map[string]string{"url": u.String()})
			return
		}
	}
	sendJSON(w, 502, errorBody{"Single-file playback unavailable"})
}
