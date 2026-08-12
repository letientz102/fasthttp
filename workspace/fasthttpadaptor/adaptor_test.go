package fasthttpadaptor

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"

	"github.com/valyala/fasthttp"
)

func TestNewFastHTTPHandler(t *testing.T) {
	t.Parallel()

	h := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("unexpected method: %q. Expecting %q", r.Method, http.MethodPost)
		}
		if r.Proto != "HTTP/1.1" {
			t.Errorf("unexpected proto: %q. Expecting %q", r.Proto, "HTTP/1.1")
		}
		if r.ProtoMajor != 1 {
			t.Errorf("unexpected proto major: %d. Expecting 1", r.ProtoMajor)
		}
		if r.ProtoMinor != 1 {
			t.Errorf("unexpected proto minor: %d. Expecting 1", r.ProtoMinor)
		}
		if r.RequestURI != "/foo/bar?baz=123" {
			t.Errorf("unexpected requestURI: %q. Expecting %q", r.RequestURI, "/foo/bar?baz=123")
		}
		if r.ContentLength != 5 {
			t.Errorf("unexpected content-length: %d. Expecting 5", r.ContentLength)
		}
		if r.Host != "foobar.com" {
			t.Errorf("unexpected host: %q. Expecting %q", r.Host, "foobar.com")
		}
		if r.RemoteAddr != "1.2.3.4:567" {
			t.Errorf("unexpected remoteAddr: %q. Expecting %q", r.RemoteAddr, "1.2.3.4:567")
		}
		if r.Header.Get("User-Agent") != "ua" {
			t.Errorf("unexpected user-agent: %q. Expecting %q", r.Header.Get("User-Agent"), "ua")
		}
		if r.Header.Get("Custom-Header") != "value" {
			t.Errorf("unexpected custom-header: %q. Expecting %q", r.Header.Get("Custom-Header"), "value")
		}

		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("unexpected error when reading body: %s", err)
		}
		if string(body) != "abcde" {
			t.Errorf("unexpected body: %q. Expecting %q", body, "abcde")
		}

		w.Header().Set("Header1", "value1")
		w.Header().Set("Header2", "value2")
		w.WriteHeader(http.StatusAccepted)
		w.Write([]byte("response"))
	}

	fh := NewFastHTTPHandler(http.HandlerFunc(h))

	var ctx fasthttp.RequestCtx
	var conn mockConn
	conn.remoteAddr = &net.TCPAddr{
		IP:   net.IPv4(1, 2, 3, 4),
		Port: 567,
	}
	ctx.Init2(&conn, nil, nil)

	ctx.Request.Header.SetMethod(http.MethodPost)
	ctx.Request.SetRequestURI("/foo/bar?baz=123")
	ctx.Request.Header.SetHost("foobar.com")
	ctx.Request.Header.SetUserAgent("ua")
	ctx.Request.Header.Set("Custom-Header", "value")
	ctx.Request.SetBodyString("abcde")

	fh(&ctx)

	if ctx.Response.StatusCode() != http.StatusAccepted {
		t.Errorf("unexpected status code: %d. Expecting %d", ctx.Response.StatusCode(), http.StatusAccepted)
	}
	if string(ctx.Response.Header.Peek("Header1")) != "value1" {
		t.Errorf("unexpected Header1: %q. Expecting %q", ctx.Response.Header.Peek("Header1"), "value1")
	}
	if string(ctx.Response.Header.Peek("Header2")) != "value2" {
		t.Errorf("unexpected Header2: %q. Expecting %q", ctx.Response.Header.Peek("Header2"), "value2")
	}
	if string(ctx.Response.Body()) != "response" {
		t.Errorf("unexpected body: %q. Expecting %q", ctx.Response.Body(), "response")
	}
}

type mockConn struct {
	net.Conn
	remoteAddr net.Addr
}

func (c *mockConn) RemoteAddr() net.Addr {
	return c.remoteAddr
}

func TestFastHTTPHandlerPanic(t *testing.T) {
	t.Parallel()

	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Foo", "Bar")
		w.WriteHeader(http.StatusAccepted)
		panic("test panic")
	})
	fastHandler := NewFastHTTPHandler(h)

	ctx := &fasthttp.RequestCtx{}
	ctx.Request.SetRequestURI("/foo")

	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("expected panic, got nil")
		}
		if r != "test panic" {
			t.Fatalf("expected panic 'test panic', got %v", r)
		}

		normalHandler := NewFastHTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Baz", "Qux")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("ok"))
		}))

		ctx2 := &fasthttp.RequestCtx{}
		ctx2.Request.SetRequestURI("/bar")
		normalHandler(ctx2)

		if string(ctx2.Response.Header.Peek("Foo")) != "" {
			t.Fatalf("unexpected header Foo: %s", ctx2.Response.Header.Peek("Foo"))
		}
		if string(ctx2.Response.Header.Peek("Baz")) != "Qux" {
			t.Fatalf("expected header Baz: Qux, got %s", ctx2.Response.Header.Peek("Baz"))
		}
		if ctx2.Response.StatusCode() != http.StatusOK {
			t.Fatalf("expected status 200, got %d", ctx2.Response.StatusCode())
		}
		if string(ctx2.Response.Body()) != "ok" {
			t.Fatalf("expected body 'ok', got %s", ctx2.Response.Body())
		}
	}()

	fastHandler(ctx)
}

func TestFastHTTPHandlerPanicConcurrency(t *testing.T) {
	t.Parallel()

	panicHandler := NewFastHTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Panic-Header", "yes")
		panic("concurrency panic")
	}))

	normalHandler := NewFastHTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Normal-Header", "yes")
		w.WriteHeader(http.StatusOK)
			w.Write([]byte("ok"))
	}))

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			defer func() {
				_ = recover()
			}()
			ctx := &fasthttp.RequestCtx{}
			panicHandler(ctx)
		}()
		go func() {
			defer wg.Done()
			ctx := &fasthttp.RequestCtx{}
			normalHandler(ctx)
			if string(ctx.Response.Header.Peek("Panic-Header")) != "" {
				t.Errorf("leaked panic header found in normal response")
			}
		}()
	}
	wg.Wait()
}
