package apphost

import (
	"io/fs"
	stdhttp "net/http"
	"strings"

	"github.com/go-kratos/kratos/v3/transport/http"
)

// RegisterStatic serves the embedded client and keeps unknown RPC routes out of the SPA fallback.
func RegisterStatic(srv *http.Server, sub fs.FS) {
	fileSrv := stdhttp.FileServer(stdhttp.FS(sub))
	srv.HandlePrefix("/", stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, req *stdhttp.Request) {
		if strings.HasPrefix(req.URL.Path, "/v1/") || strings.HasPrefix(req.URL.Path, "/rpc/") || (req.Method != "GET" && req.Method != "HEAD") {
			stdhttp.NotFound(w, req)
			return
		}
		clean := strings.TrimPrefix(req.URL.Path, "/")
		if clean == "" {
			clean = "index.html"
		}
		if _, err := fs.Stat(sub, clean); err != nil {
			req.URL.Path = "/"
		}
		fileSrv.ServeHTTP(w, req)
	}))
}
