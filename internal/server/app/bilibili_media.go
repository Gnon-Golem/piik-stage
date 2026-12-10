package app

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Only the provider may nominate a CDN resource. Seal its URL to the member
// and film generation so a Range request never accepts a client-chosen target.
var mediaSeal = func() cipher.AEAD {
	key := make([]byte, 32)
	rand.Read(key)
	b, _ := aes.NewCipher(key)
	g, err := cipher.NewGCMWithRandomNonce(b)
	if err != nil {
		panic(err)
	}
	return g
}()

func cdnURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.User == nil && u.Port() == "" && (strings.HasSuffix(u.Hostname(), ".bilivideo.com") || strings.HasSuffix(u.Hostname(), ".bilivideo.cn"))
}
func mediaCookieName(ticket string) string {
	digest := sha256.Sum256([]byte(ticket))
	return "piik_media_" + base64.RawURLEncoding.EncodeToString(digest[:9])
}
func mediaPath(raw string, backups []string, ticket, gen string) string {
	var urls []string
	length := 0
	for _, candidate := range append([]string{raw}, backups...) {
		if !cdnURL(candidate) || slices.Contains(urls, candidate) || length+len(candidate) > 5200 {
			continue
		}
		urls = append(urls, candidate)
		length += len(candidate) + 1
		if len(urls) == 4 {
			break
		}
	}
	if len(urls) == 0 {
		return ""
	}
	sealed := mediaSeal.Seal(nil, nil, []byte(strings.Join(urls, "\n")), []byte(ticket+"/"+gen))
	return "/api/stage/bilibili/media?" + url.Values{"c": {mediaCookieName(ticket)}, "g": {gen}, "v": {base64.RawURLEncoding.EncodeToString(sealed)}}.Encode()
}

var mediaClient = &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: 12 * time.Second, IdleConnTimeout: 60 * time.Second}, CheckRedirect: func(req *http.Request, via []*http.Request) error {
	u := req.URL
	if len(via) <= 3 && (cdnURL(u.String()) || (u.Scheme == "https" && u.User == nil && u.Port() == "" && strings.HasSuffix(u.Hostname(), ".nexitech.cn"))) {
		return nil
	}
	return http.ErrUseLastResponse
}}

func (s *Server) handleBiliMedia(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if !allowMethod(w, r, http.MethodGet) {
		return
	}
	q := r.URL.Query()
	cookie, err := r.Cookie(q.Get("c"))
	if err != nil || cookie.Name != mediaCookieName(cookie.Value) {
		w.WriteHeader(403)
		return
	}
	ticket, gen := cookie.Value, q.Get("g")
	sig := s.signaling.Load()
	if sig == nil {
		w.WriteHeader(503)
		return
	}
	if _, _, ok := sig.CurrentWatchSource(ticket, gen); !ok {
		w.WriteHeader(403)
		return
	}
	data, err := base64.RawURLEncoding.DecodeString(q.Get("v"))
	if err != nil || len(data) < mediaSeal.Overhead() || len(data) > 16384 {
		w.WriteHeader(400)
		return
	}
	raw, err := mediaSeal.Open(nil, nil, data, []byte(ticket+"/"+gen))
	if err != nil {
		w.WriteHeader(403)
		return
	}
	var resp *http.Response
	for _, candidate := range strings.Split(string(raw), "\n") {
		req, e := biliRequest(r.Context(), candidate)
		if e != nil {
			continue
		}
		if v := r.Header.Get("Range"); v != "" {
			req.Header.Set("Range", v)
		}
		res, e := mediaClient.Do(req)
		if e != nil {
			if r.Context().Err() != nil {
				return
			}
			continue
		}
		if res.StatusCode == 200 || res.StatusCode == 206 || res.StatusCode == 416 {
			resp = res
			break
		}
		res.Body.Close()
	}
	if resp == nil {
		w.WriteHeader(502)
		return
	}
	defer resp.Body.Close()
	for _, k := range []string{"Content-Type", "Content-Range", "Content-Length", "Accept-Ranges"} {
		if v := resp.Header.Get(k); v != "" {
			w.Header().Set(k, v)
		}
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, resp.Body)
}

type biliTrack struct {
	BackupURL                    []string
	ID, Bandwidth, Width, Height int
	BaseURL, Codecs, MimeType    string
	SegmentBase                  struct{ Initialization, IndexRange string }
}
type dashRepresentation struct {
	ID        int    `xml:"id,attr"`
	Bandwidth int    `xml:"bandwidth,attr"`
	Width     int    `xml:"width,attr,omitempty"`
	Height    int    `xml:"height,attr,omitempty"`
	MimeType  string `xml:"mimeType,attr"`
	Codecs    string `xml:"codecs,attr"`
	BaseURL   string
	Segment   struct {
		IndexRange string `xml:"indexRange,attr"`
		Init       struct {
			Range string `xml:"range,attr"`
		} `xml:"Initialization"`
	} `xml:"SegmentBase"`
}
type adaptation struct {
	Type   string               `xml:"contentType,attr"`
	Tracks []dashRepresentation `xml:"Representation"`
}
type manifest struct {
	XMLName  xml.Name     `xml:"MPD"`
	XMLNS    string       `xml:"xmlns,attr"`
	Type     string       `xml:"type,attr"`
	Profiles string       `xml:"profiles,attr"`
	Duration string       `xml:"mediaPresentationDuration,attr"`
	Buffer   string       `xml:"minBufferTime,attr"`
	Groups   []adaptation `xml:"Period>AdaptationSet"`
}

func biliPlayback(ctx context.Context, raw, cred, ticket, gen string, dash bool) (map[string]string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host != "www.bilibili.com" {
		return nil, errors.New("invalid source")
	}
	id := path.Base(u.Path)
	if !biliID.MatchString(id) {
		return nil, errors.New("invalid media")
	}
	endpoint := "/pgc/player/web/playurl"
	q := url.Values{"qn": {"80"}, "fnval": {"1"}}
	if strings.HasPrefix(id, "ep") {
		q.Set("ep_id", id[2:])
	} else if strings.HasPrefix(id, "BV") {
		var v biliView
		if err := biliLookup(ctx, "/x/web-interface/view", url.Values{"bvid": {id}}, cred, &v); err != nil {
			return nil, err
		}
		page, _ := strconv.Atoi(u.Query().Get("p"))
		if page < 1 || page > len(v.Pages) {
			return nil, errors.New("invalid part")
		}
		q.Set("bvid", id)
		q.Set("cid", strconv.FormatInt(v.Pages[page-1].CID, 10))
		endpoint = "/x/player/playurl"
	} else {
		return nil, errors.New("episode required")
	}
	if dash {
		q.Set("fnval", "16")
	}
	var media struct {
		Dash struct {
			Duration     int
			Audio, Video []biliTrack
		}
		DURL []struct {
			URL    string
			Backup []string `json:"backup_url"`
		}
		Preview int  `json:"is_preview"`
		IsDRM   bool `json:"is_drm"`
	}
	if err := biliLookup(ctx, endpoint, q, cred, &media); err != nil {
		return nil, err
	}
	if media.IsDRM || media.Preview != 0 {
		return nil, errors.New("protected media")
	}
	if len(media.DURL) == 1 {
		if p := mediaPath(media.DURL[0].URL, media.DURL[0].Backup, ticket, gen); p != "" {
			return map[string]string{"url": p}, nil
		}
	}
	m := manifest{XMLNS: "urn:mpeg:dash:schema:mpd:2011", Type: "static", Profiles: "urn:mpeg:dash:profile:isoff-on-demand:2011", Duration: fmt.Sprintf("PT%dS", media.Dash.Duration), Buffer: "PT1.5S"}
	for _, kind := range []string{"video", "audio"} {
		tracks := media.Dash.Video
		if kind == "audio" {
			tracks = media.Dash.Audio
		}
		group := adaptation{Type: kind}
		for _, t := range tracks {
			p := mediaPath(t.BaseURL, t.BackupURL, ticket, gen)
			if p == "" || t.SegmentBase.IndexRange == "" {
				continue
			}
			if kind == "video" && !strings.HasPrefix(t.Codecs, "avc") {
				continue
			}
			r := dashRepresentation{ID: t.ID, Bandwidth: t.Bandwidth, Width: t.Width, Height: t.Height, MimeType: t.MimeType, Codecs: t.Codecs, BaseURL: p}
			r.Segment.IndexRange = t.SegmentBase.IndexRange
			r.Segment.Init.Range = t.SegmentBase.Initialization
			group.Tracks = append(group.Tracks, r)
		}
		if len(group.Tracks) > 0 {
			m.Groups = append(m.Groups, group)
		}
	}
	if m.Duration == "PT0S" || len(m.Groups) == 0 || m.Groups[0].Type != "video" {
		return nil, errors.New("no playable tracks")
	}
	b, err := xml.Marshal(m)
	return map[string]string{"manifest": string(b)}, err
}
