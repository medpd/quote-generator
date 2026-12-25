package web

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestEmbeddedAssetHashesAndURLs(t *testing.T) {
	check := func(name string, data []byte, hash, etag, url, path string) {
		t.Helper()
		sum := sha256.Sum256(data)
		wantHash := hex.EncodeToString(sum[:])[:12]
		if len(hash) != 12 {
			t.Errorf("%s hash len = %d, want 12 (%q)", name, len(hash), hash)
		}
		if hash != wantHash {
			t.Errorf("%s hash = %q, want %q", name, hash, wantHash)
		}
		if wantETag := `"` + wantHash + `"`; etag != wantETag {
			t.Errorf("%s etag = %q, want %q", name, etag, wantETag)
		}
		if wantURL := path + "?v=" + wantHash; url != wantURL {
			t.Errorf("%s url = %q, want %q", name, url, wantURL)
		}
	}

	check("AppCSS", AppCSS, AppCSSHash(), AppCSSETag(), AppCSSURL(), "/static/app.css")
	check("FaviconSVG", FaviconSVG, FaviconHash(), FaviconETag(), FaviconURL(), "/favicon.ico")
}
