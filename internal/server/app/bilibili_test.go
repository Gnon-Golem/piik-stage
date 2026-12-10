package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TNTcraftHIM/Piik/internal/server/config"
)

type biliAccountFixture struct{}

func (biliAccountFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	body := `{"code":0,"data":{"isLogin":true,"uname":"private account name","mid":1234567,"face":"https://example.test/avatar"}}`
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestBiliAccountResponseContainsOnlyConnectionResult(t *testing.T) {
	old := biliClient
	biliClient = &http.Client{Transport: biliAccountFixture{}}
	t.Cleanup(func() { biliClient = old })
	const origin = "https://piik.test"
	s := &Server{config: config.Config{AllowedOrigins: map[string]struct{}{origin: {}}}, siteAccess: &siteAccessGate{}}
	req := httptest.NewRequest(http.MethodPost, "/api/stage/bilibili/account", strings.NewReader(`{"credential":"unit-test-only"}`))
	req.Header.Set("Origin", origin)
	rec := httptest.NewRecorder()
	s.handleBiliSource(rec, req)
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"connected":true}` {
		t.Fatal("account response must carry only connection status")
	}
}

func TestFilmCommentsUseVideoTimeAndDiscardAuthorMetadata(t *testing.T) {
	comments, err := readFilmComments(strings.NewReader(`<i><d p="10.1,1,25,16777215,123456,0,authorHash,id">late</d><d p="1.2,4,25,255,111111,0,authorHash,id">早 &amp; 好</d><d p="1.5,8,25,255">code</d></i>`))
	if err != nil || len(comments) != 2 || comments[0].Time != 1.2 || comments[0].Text != "早 & 好" || comments[1].Color != 0xffffff {
		t.Fatal("incorrect timed comments")
	}
}
