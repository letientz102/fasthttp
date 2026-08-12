package fasthttpadaptor

import (
	"io"
	"net"
	"net/http"
	"net/url"
	"sync"

	"github.com/valyala/fasthttp"
)

// NewFastHTTPHandler wraps net/http handler into fasthttp RequestHandler.
//
// h.ServeHTTP is called with a mock http.ResponseWriter.
//
// NewFastHTTPHandler doesn't support the following features:
//
//   - Conn State notifications
//   - Hijacking
//   - HTTP/2.0
//   - Response Controller
//
// Use https://github.com/valyala/fasthttp/tree/master/reuseport instead of NewFastHTTPHandler
// if you need these features.
func NewFastHTTPHandler(h http.Handler) fasthttp.RequestHandler {
	return func(ctx *fasthttp.RequestCtx) {
		var r http.Request

		body := ctx.PostBody()
		r.Method = string(ctx.Method())
		r.Proto = "HTTP/1.1"
		r.ProtoMajor = 1
		r.ProtoMinor = 1
		r.RequestURI = string(ctx.RequestURI())
		r.ContentLength = int64(len(body))
		r.Host = string(ctx.Host())
		r.RemoteAddr = ctx.RemoteAddr().String()

		hdr := make(http.Header)
		ctx.Request.Header.VisitAll(func(k, v []byte) {
			sk := string(k)
			sv := string(v)
			switch sk {
			case "Transfer-Encoding":
				r.TransferEncoding = append(r.TransferEncoding, sv)
			default:
				hdr.Add(sk, sv)
			}
		})
		r.Header = hdr
		r.Body = &netHTTPBody{body}
		r.URL, _ = url.ParseRequestURI(r.RequestURI)

		w := acquireNetHTTPResponseWriter(ctx)
		completed := false
		defer func() {
			if r := recover(); r != nil {
				releaseNetHTTPResponseWriter(w)
				panic(r)
			} else if !completed {
				releaseNetHTTPResponseWriter(w)
			}
		}()
		h.ServeHTTP(w, &r)
		completed = true
		releaseNetHTTPResponseWriter(w)
	}
}

// NewFastHTTPHandlerFunc wraps net/http handler func into fasthttp RequestHandler.
//
// h is called with a mock http.ResponseWriter.
//
// NewFastHTTPHandlerFunc doesn't support the following features:
//
//   - Conn State notifications
//   - Hijacking
//   - HTTP/2.0
//   - Response Controller
//
// Use https://github.com/valyala/fasthttp/tree/master/reuseport instead of NewFastHTTPHandlerFunc
// if you need these features.
func NewFastHTTPHandlerFunc(h http.HandlerFunc) fasthttp.RequestHandler {
	return NewFastHTTPHandler(h)
}

type netHTTPBody struct {
	b []byte
}

func (r *netHTTPBody) Read(p []byte) (int, error) {
	if len(r.b) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.b)
	r.b = r.b[n:]
	return n, nil
}

func (r *netHTTPBody) Close() error {
	r.b = nil
	return nil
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
	if w.statusCode != http.StatusOK {
		w.ctx.Response.SetStatusCode(w.statusCode)
	}
	return w.ctx.Write(p)
}

var netHTTPResponseWriterPool sync.Pool

func acquireNetHTTPResponseWriter(ctx *fasthttp.RequestCtx) *netHTTPResponseWriter {
	v := netHTTPResponseWriterPool.Get()
	if v == nil {
		return &netHTTPResponseWriter{}
	}
	w := v.(*netHTTPResponseWriter)
	w.ctx = ctx
	return w
}

func releaseNetHTTPResponseWriter(w *netHTTPResponseWriter) {
	w.statusCode = 0
	w.ctx = nil
	for k := range w.h {
		delete(w.h, k)
	}
	netHTTPResponseWriterPool.Put(w)
}
