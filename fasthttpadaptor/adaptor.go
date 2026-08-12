package fasthttpadaptor

import (
	"bytes"
	"net/http"
	"net/url"
	"sync"
	"unsafe"

	"github.com/valyala/fasthttp"
)

// NewFastHTTPHandler wraps net/http handler into fasthttp RequestHandler.
//
// Redirects are not supported.
func NewFastHTTPHandler(h http.Handler) fasthttp.RequestHandler {
	return func(ctx *fasthttp.RequestCtx) {
		var r http.Request

		body := ctx.PostBody()
		r.Method = b2s(ctx.Method())
		r.Proto = "HTTP/1.1"
		r.ProtoMajor = 1
		r.ProtoMinor = 1
		r.RequestURI = b2s(ctx.RequestURI())
		r.ContentLength = int64(len(body))
		r.Header = make(http.Header)
		ctx.Request.Header.VisitAll(func(k, v []byte) {
			sk := b2s(k)
			sv := b2s(v)
			switch sk {
			case "Transfer-Encoding":
				r.TransferEncoding = append(r.TransferEncoding, sv)
			default:
				r.Header.Set(sk, sv)
			}
		})
		r.RemoteAddr = ctx.RemoteAddr().String()
		r.Host = b2s(ctx.Host())
		r.TLS = ctx.TLSConnectionState()
		r.Body = gridReader{bytes.NewReader(body)}
		r.URL, _ = url.ParseRequestURI(r.RequestURI)

		w := acquireNetHTTPResponseWriter(ctx)

		completed := false
		defer func() {
			if !completed {
				return
			}
			releaseNetHTTPResponseWriter(w)
		}()

		h.ServeHTTP(w, &r)
		completed = true
	}
}

// NewFastHTTPHandlerFunc wraps net/http handler func into fasthttp RequestHandler.
//
// Redirects are not supported.
func NewFastHTTPHandlerFunc(h http.HandlerFunc) fasthttp.RequestHandler {
	return NewFastHTTPHandler(h)
}

type netHTTPResponseWriter struct {
	statusCode int
	h          http.Header
	ctx        *fasthttp.RequestCtx
}

func (w *netHTTPResponseWriter) Header() http.Header {
	if w.h == nil {
		w.h = make(http.Header)
	}
	return w.h
}

func (w *netHTTPResponseWriter) WriteHeader(statusCode int) {
	w.statusCode = statusCode
}

func (w *netHTTPResponseWriter) Write(p []byte) (int, error) {
	if w.statusCode == 0 {
		w.statusCode = http.StatusOK
	}
	if w.statusCode == http.StatusNotModified {
		return 0, nil
	}
	w.ctx.Response.SetStatusCode(w.statusCode)
	if w.h != nil {
		w.ctx.Response.Header.SetCanonical(strContentType, nil)
		for k, vv := range w.h {
			for _, v := range vv {
				w.ctx.Response.Header.Add(k, v)
			}
		}
	}
	return w.ctx.Write(p)
}

var strContentType = []byte("Content-Type")

func (w *netHTTPResponseWriter) StatusCode() int {
	if w.statusCode == 0 {
		return http.StatusOK
	}
	return w.statusCode
}

type gridReader struct {
	*bytes.Reader
}

func (gridReader) Close() error {
	return nil
}

var netHTTPResponseWriterPool sync.Pool

func acquireNetHTTPResponseWriter(ctx *fasthttp.RequestCtx) *netHTTPResponseWriter {
	v := netHTTPResponseWriterPool.Get()
	if v == nil {
		v = &netHTTPResponseWriter{}
	}
	w := v.(*netHTTPResponseWriter)
	w.ctx = ctx
	return w
}

func releaseNetHTTPResponseWriter(w *netHTTPResponseWriter) {
	w.statusCode = 0
	w.h = nil
	w.ctx = nil
	netHTTPResponseWriterPool.Put(w)
}

func b2s(b []byte) string {
	return *(*string)(unsafe.Pointer(&b))
}