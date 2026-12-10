package app

import (
	"bufio"
	"compress/flate"
	"compress/zlib"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
)

// Expose timed text only. Provider row IDs, author hashes and timestamps stay upstream.
type filmComment struct {
	Time  float64 `json:"time"`
	Mode  int     `json:"mode"`
	Color int     `json:"color"`
	Text  string  `json:"text"`
}

func readFilmComments(input io.Reader) ([]filmComment, error) {
	var list struct {
		Rows []struct {
			Params string `xml:"p,attr"`
			Text   string `xml:",chardata"`
		} `xml:"d"`
	}
	if err := xml.NewDecoder(io.LimitReader(input, 8<<20)).Decode(&list); err != nil {
		return nil, err
	}
	out := make([]filmComment, 0, len(list.Rows))
	for _, row := range list.Rows {
		fields := strings.SplitN(row.Params, ",", 5)
		if len(fields) < 4 || row.Text == "" {
			continue
		}
		at, e := strconv.ParseFloat(fields[0], 64)
		mode, m := strconv.Atoi(fields[1])
		color, c := strconv.Atoi(fields[3])
		if e != nil || m != nil || c != nil || mode < 1 || mode > 6 || at < 0 || math.IsNaN(at) || math.IsInf(at, 0) || color < 0 || color > 0xffffff {
			continue
		}
		out = append(out, filmComment{at, mode, color, row.Text})
	}
	slices.SortStableFunc(out, func(a, b filmComment) int {
		if a.Time < b.Time {
			return -1
		}
		if a.Time > b.Time {
			return 1
		}
		return 0
	})
	return out, nil
}
func biliCommentCID(ctx context.Context, raw, credential string) (int64, error) {
	u, e := url.Parse(raw)
	if e != nil || u.Host != "www.bilibili.com" {
		return 0, errors.New("invalid source")
	}
	id := path.Base(u.Path)
	if !biliID.MatchString(id) {
		return 0, errors.New("invalid media")
	}
	if strings.HasPrefix(id, "BV") {
		var v biliView
		if e = biliLookup(ctx, "/x/web-interface/view", url.Values{"bvid": {id}}, credential, &v); e != nil {
			return 0, e
		}
		p, _ := strconv.Atoi(u.Query().Get("p"))
		if p >= 1 && p <= len(v.Pages) {
			return v.Pages[p-1].CID, nil
		}
	} else if strings.HasPrefix(id, "ep") {
		var v struct{ Episodes []struct{ ID, CID int64 } }
		if e = biliLookup(ctx, "/pgc/view/web/season", url.Values{"ep_id": {id[2:]}}, credential, &v); e != nil {
			return 0, e
		}
		for _, ep := range v.Episodes {
			if strconv.FormatInt(ep.ID, 10) == id[2:] {
				return ep.CID, nil
			}
		}
	}
	return 0, errors.New("unknown part")
}
func biliComments(ctx context.Context, raw, credential string) ([]filmComment, error) {
	cid, err := biliCommentCID(ctx, raw, credential)
	if err != nil {
		return nil, err
	}
	req, err := biliRequest(ctx, "https://api.bilibili.com/x/v1/dm/list.so?oid="+strconv.FormatInt(cid, 10))
	if err != nil {
		return nil, err
	}
	resp, err := biliClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, errors.New("comments unavailable")
	}
	if resp.Header.Get("Content-Encoding") != "deflate" {
		return readFilmComments(resp.Body)
	}
	buf := bufio.NewReader(resp.Body)
	prefix, _ := buf.Peek(2)
	var reader io.ReadCloser
	if len(prefix) == 2 && prefix[0]&15 == 8 && (int(prefix[0])*256+int(prefix[1]))%31 == 0 {
		reader, err = zlib.NewReader(buf)
		if err != nil {
			return nil, err
		}
	} else {
		reader = flate.NewReader(buf)
	}
	defer reader.Close()
	return readFilmComments(reader)
}
