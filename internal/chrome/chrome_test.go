package chrome

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func launch(t *testing.T) *Browser {
	t.Helper()
	if _, err := Find(); err != nil {
		t.Skip(err)
	}
	b, err := Launch(Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Close)
	return b
}

func TestPageLifecycle(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<title>` + r.URL.Path + `</title><button onclick="document.title='clicked'" style="position:absolute;left:0;top:0;width:100px;height:50px">go</button>`))
	}))
	defer srv.Close()

	b := launch(t)
	ctx, err := b.NewContext()
	if err != nil {
		t.Fatal(err)
	}
	p, err := ctx.NewPage()
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/one", "/two"} {
		if err := p.Goto(srv.URL + path); err != nil {
			t.Fatal(err)
		}
	}
	entries, current, err := p.History()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 || current != 2 || entries[1].Title != "/one" {
		t.Fatalf("history = %+v at %d", entries, current)
	}
	if err := p.Click(20, 20); err != nil {
		t.Fatal(err)
	}
	var title string
	if err := p.Eval("Promise.resolve(document.title)", &title); err != nil || title != "clicked" {
		t.Fatalf("title = %q, err = %v", title, err)
	}
	if err := p.Eval("nope.nope", nil); err == nil {
		t.Fatal("a script error should be returned")
	}
	if err := p.Goto("http://127.0.0.1:1/"); err == nil {
		t.Fatal("an unreachable page should be an error")
	}
}

func TestCloseRemovesProfile(t *testing.T) {
	b := launch(t)
	dir := b.Profile()
	b.Close()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("profile %s is still there", dir)
	}
	if err := b.Call("Browser.getVersion", nil, nil); err == nil {
		t.Fatal("calls after Close should fail")
	}
}
