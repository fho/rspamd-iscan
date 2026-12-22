package rspamc

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fho/rspamd-iscan/internal/log"
)

func TestDeliverToHeaderIsSent(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Deliver-To")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	clt := New(log.SlogTestLogger(t), srv.URL, "secret", "alice@example.com")
	msg := func() io.Reader { return strings.NewReader("mail") }

	calls := map[string]func() error{
		"check": func() error { _, err := clt.Check(context.Background(), msg()); return err },
		"ham":   func() error { return clt.Ham(context.Background(), msg()) },
		"spam":  func() error { return clt.Spam(context.Background(), msg()) },
	}
	for name, call := range calls {
		got = ""
		if err := call(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got != "alice@example.com" {
			t.Fatalf("%s: expected Deliver-To %q, got %q", name, "alice@example.com", got)
		}
	}
}
