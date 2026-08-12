package fasthttpadaptor

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"sync"
	"testing"

	"github.com/valyala/fasthttp"
)

func TestNewFastHTTPHandler(t *testing.T) {
	t.Parallel()

	h := NewFastHTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Errorf("unexpected method: %q. Expecting GET", r.Method)
		}
		if r.Proto != "HTTP/1.1" {
			t.Errorf("unexpected proto: %q. Expecting HTTP/1.1", r.Proto)
		}
		if r.ProtoMajor != 1 {
			t.Errorf("unexpected protoMajor: %d. Expecting 1", r.ProtoMajor)
		}
		if r.ProtoMinor != 1 {
			t.Errorf("unexpected protoMinor: %d. Expecting 1", r.ProtoMinor)
		}
		if r.RequestURI != "/foo/bar?baz=123" {
			t.Errorf("unexpected requestURI: %q. Expecting /foo/bar?baz=123", r.RequestURI)
		}
		if r.ContentLength != 0 {
			t.Errorf("unexpected contentLength: %d. Expecting 0", r.ContentLength)
		}
		if r.Host != "foobar.com" {
			t.Errorf("unexpected host: %q. Expecting foobar.com", r.Host)
		}
		if r.RemoteAddr != "1.2.3.4:567" {
			t.Errorf("unexpected remoteAddr: %q. Expecting 1.2.3.4:567", r.RemoteAddr)
		}
		if r.Header.Get("User-Agent") != "ua" {
			t.Errorf("unexpected user-agent: %q. Expecting ua", r.Header.Get("User-Agent"))
		}
		if r.URL.Path != "/foo/bar" {
			t.Errorf("unexpected path: %q. Expecting /foo/bar", r.URL.Path)
		}
		if r.URL.Query().Get("baz") != "123" {
			t.Errorf("unexpected query: %q. Expecting 123", r.URL.Query().Get("baz"))
		}

		w.Header().Set("Header1", "value1")
		w.Header().Set("Header2", "value2")
		w.WriteHeader(http.StatusAccepted)
		w.Write([]byte("response"))
	}))

	var ctx fasthttp.RequestCtx
	var req fasthttp.Request
	req.Header.SetMethod("GET")
	req.SetRequestURI("/foo/bar?baz=123")
	req.Header.SetHost("foobar.com")
	req.Header.SetUserAgent("ua")
	ctx.Init(&req, fasthttp.NewConn(), nil)
	ctx.SetRemoteAddrHTML("1.2.3.4:567")

	h(&ctx)

	if ctx.Response.StatusCode() != http.StatusAccepted {
		t.Errorf("unexpected status code: %d. Expecting %d", ctx.Response.StatusCode(), http.StatusAccepted)
		}
	if string(ctx.Response.Header.Peek("Header1")) != "value1" {
		t.Errorf("unexpected Header1: %q. Expecting value1", ctx.Response.Header.Peek("Header1"))
	}
	if string(ctx.Response.Header.Peek("Header2")) != "value2" {
		t.Errorf("unexpected Header2: %q. Expecting value2", ctx.Response.Header.Peek("Header2"))
	}
	if string(ctx.Response.Body()) != "response" {
		t.Errorf("unexpected body: %q. Expecting response", ctx.Response.Body())
	}
}

func TestNewFastHTTPHandlerFunc(t *testing.T) {
	t.Parallel()

	h := NewFastHTTPHandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		w.Write([]byte("response"))
	})

	var ctx fasthttp.RequestCtx
	var req fasthttp.Request
	ctx.Init(&req, fasthttp.NewConn(), nil)

	h(&ctx)

	if ctx.Response.StatusCode() != http.StatusAccepted {
		t.Errorf("unexpected status code: %d. Expecting %d", ctx.Response.StatusCode(), http.StatusAccepted)
	}
	if string(ctx.Response.Body()) != "response" {
		t.Errorf("unexpected body: %q. Expecting response", ctx.Response.Body())
	}
}

func TestNewFastHTTPHandlerPanic(t *testing.T) {
	t.Parallel()

	h := NewFastHTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("test panic")
	}))

	var ctx fasthttp.RequestCtx
	var req fasthttp.Request
	ctx.Init(&req, nil, nil)

	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic")
		}
	}()

	h(&ctx)
}

func TestNewFastHTTPHandlerPanicRace(t *testing.T) {
	t.Parallel()

	h := NewFastHTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Panic") == "true" {
			panic("test panic")
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	}))

	const goroutines = 10
	const iterations = 100
	var wg sync.WaitGroup
	wg.Add(goroutines)

	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				var ctx fasthttp.RequestCtx
				var req fasthttp.Request
				if j%2 == 0 {
					req.Header.Set("Panic", "true")
				}
				ctx.Init(&req, nil, nil)

				func() {
					defer func() {
						recover()
					}()
					h(&ctx)
				}()
			}
		}()
	}
	wg.Wait()
}