package webdav

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/webdav/webdavtest"
)

func TestClient(t *testing.T) {
	srv := webdavtest.New("me", "pa55-w0rd")
	defer srv.Close()
	u, _ := url.Parse(srv.URL + "/dav/linker")
	c := &Client{Base: u, Username: "me", Password: "pa55-w0rd"}
	ctx := context.Background()
	// The parent folder is missing: making ours fails until it exists.
	if err := c.Mkdir(ctx); err == nil {
		t.Fatal("made a folder whose parent is missing")
	}
	parent, _ := url.Parse(srv.URL + "/dav")
	if err := (&Client{Base: parent, Username: "me", Password: "pa55-w0rd"}).Mkdir(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.Mkdir(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.Mkdir(ctx); err != nil {
		t.Fatalf("again: %v", err)
	}
	if err := c.Put(ctx, "a b.json", []byte("one")); err != nil {
		t.Fatal(err)
	}
	if err := c.Put(ctx, "c.json", []byte("three")); err != nil {
		t.Fatal(err)
	}
	files, err := c.List(ctx)
	if err != nil || len(files) != 2 || files[0].Name != "a b.json" || files[0].Size != 3 || files[1].Modified.IsZero() {
		t.Fatalf("list: %+v %v", files, err)
	}
	if b, err := c.Get(ctx, "a b.json"); err != nil || string(b) != "one" {
		t.Fatalf("get: %q %v", b, err)
	}
	if err := c.Delete(ctx, "a b.json"); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(ctx, "a b.json"); err != nil {
		t.Fatalf("delete twice: %v", err)
	}
	if _, err := c.Get(ctx, "a b.json"); !NotFound(err) {
		t.Fatalf("get gone: %v", err)
	}
	// A wrong password is told as such, and no error carries the password
	// or the address.
	bad := &Client{Base: u, Username: "me", Password: "wrong-secret"}
	_, err = bad.List(ctx)
	if !Unauthorized(err) {
		t.Fatalf("wrong password: %v", err)
	}
	for _, e := range []error{err, bad.Put(ctx, "x", nil)} {
		if strings.Contains(e.Error(), "wrong-secret") || strings.Contains(e.Error(), srv.URL) {
			t.Fatalf("error text: %v", e)
		}
	}
	// An unreachable server: the error may name host and port, never the
	// folder's path (which often holds the user name) or the password.
	gone, _ := url.Parse("http://127.0.0.1:1/dav/alice")
	if err := (&Client{Base: gone, Password: "pw-in-error?"}).Mkdir(ctx); err == nil || strings.Contains(err.Error(), "alice") || strings.Contains(err.Error(), "pw-in-error") {
		t.Fatalf("unreachable: %v", err)
	}
	for _, r := range srv.Requests {
		if strings.Contains(r.Path, "pa55") {
			t.Fatalf("password in a path: %+v", r)
		}
	}
}
