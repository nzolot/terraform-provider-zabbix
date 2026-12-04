package zabbix

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nzolot/go-zabbix-api"
)

// fakeZabbix answers apiinfo.version and answers template.get with the given body.
func fakeZabbix(templateGet func(w http.ResponseWriter)) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		if req.Method == "apiinfo.version" {
			w.Write([]byte(`{"jsonrpc":"2.0","result":"6.0.0","id":1}`))
			return
		}
		templateGet(w)
	}))
}

// templateExists must report a missing template only when the server says so. Every failure has to come
// back as an error, otherwise a lost connection would remove the template link from the state.
func TestTemplateExists(t *testing.T) {
	for name, tc := range map[string]struct {
		reply      func(w http.ResponseWriter)
		wantExists bool
		wantErr    bool
	}{
		"template found": {
			reply: func(w http.ResponseWriter) {
				w.Write([]byte(`{"jsonrpc":"2.0","result":[{"templateid":"10","host":"t"}],"id":1}`))
			},
			wantExists: true,
		},
		"template gone": {
			reply: func(w http.ResponseWriter) { w.Write([]byte(`{"jsonrpc":"2.0","result":[],"id":1}`)) },
		},
		"api error": {
			reply: func(w http.ResponseWriter) {
				w.Write([]byte(`{"jsonrpc":"2.0","error":{"code":-32602,"message":"Invalid params.","data":"No permissions"},"id":1}`))
			},
			wantErr: true,
		},
		"http error": {
			reply:   func(w http.ResponseWriter) { http.Error(w, "boom", http.StatusInternalServerError) },
			wantErr: true,
		},
		"garbage": {
			reply:   func(w http.ResponseWriter) { w.Write([]byte(`<html>not json</html>`)) },
			wantErr: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			srv := fakeZabbix(tc.reply)
			defer srv.Close()
			exists, err := templateExists(zabbix.NewAPI(srv.URL), "10")
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, want error: %v", err, tc.wantErr)
			}
			if exists != tc.wantExists {
				t.Errorf("exists = %v, want %v", exists, tc.wantExists)
			}
		})
	}

	t.Run("server unreachable", func(t *testing.T) {
		srv := fakeZabbix(func(w http.ResponseWriter) {})
		url := srv.URL
		srv.Close()
		exists, err := templateExists(zabbix.NewAPI(url), "10")
		if err == nil || exists {
			t.Errorf("exists = %v, err = %v, want an error and not-exists", exists, err)
		}
	})
}
