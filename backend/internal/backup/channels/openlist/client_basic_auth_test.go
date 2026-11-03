package openlist

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"ant-chrome/backend/internal/backup/channels"
)

// basicAuthWebDAV mimics 坚果云: Basic auth only, and PUT fails until the parent folder is created with MKCOL.
type basicAuthWebDAV struct {
	mu    sync.Mutex
	dirs  map[string]bool
	files map[string][]byte
	mkcol []string
}

func (s *basicAuthWebDAV) handle(w http.ResponseWriter, r *http.Request) {
	user, pass, ok := r.BasicAuth()
	if !ok || user != "me@example.com" || pass != "app-password" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	resource := strings.Trim(strings.TrimPrefix(r.URL.Path, "/dav"), "/")
	s.mu.Lock()
	defer s.mu.Unlock()
	switch r.Method {
	case "MKCOL":
		parent := filepath.Dir(resource)
		if parent == "." {
			parent = ""
		}
		if !s.dirs[parent] {
			w.WriteHeader(http.StatusConflict)
			return
		}
		s.dirs[resource] = true
		s.mkcol = append(s.mkcol, resource)
		w.WriteHeader(http.StatusCreated)
	case http.MethodPut:
		if !s.dirs[strings.TrimSuffix(filepath.Dir(resource), ".")] {
			w.WriteHeader(http.StatusConflict)
			return
		}
		data, _ := io.ReadAll(r.Body)
		s.files[resource] = data
		w.WriteHeader(http.StatusCreated)
	case "PROPFIND":
		if !s.dirs[resource] && s.files[resource] == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.WriteHeader(http.StatusMultiStatus)
		var body strings.Builder
		body.WriteString(`<?xml version="1.0"?><d:multistatus xmlns:d="DAV:">`)
		writeEntry := func(name string, dir bool, size int) {
			href := "/dav/" + name
			kind := ""
			if dir {
				href += "/"
				kind = "<d:collection/>"
			}
			body.WriteString(`<d:response><d:href>` + href + `</d:href><d:propstat><d:prop><d:resourcetype>` + kind + `</d:resourcetype><d:getcontentlength>` + strconv.Itoa(size) + `</d:getcontentlength></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`)
		}
		if data, isFile := s.files[resource]; isFile {
			writeEntry(resource, false, len(data))
		} else {
			writeEntry(resource, true, 0)
			if r.Header.Get("Depth") == "1" {
				for name, data := range s.files {
					if filepath.Dir(name) == resource {
						writeEntry(name, false, len(data))
					}
				}
			}
		}
		body.WriteString(`</d:multistatus>`)
		_, _ = io.WriteString(w, body.String())
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func TestBasicAuthClientCreatesMissingFoldersAndUploads(t *testing.T) {
	store := &basicAuthWebDAV{dirs: map[string]bool{"": true, "我的坚果云": true}, files: map[string][]byte{}}
	server := httptest.NewServer(http.HandlerFunc(store.handle))
	defer server.Close()

	client, err := NewClient(Config{
		BaseURL:                  server.URL + "/dav/",
		RemotePath:               "我的坚果云/ant-browser-backups/daily",
		Username:                 "me@example.com",
		Password:                 "app-password",
		ChannelID:                channels.Nutstore,
		CreateMissingDirectories: true,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if client.ID() != channels.Nutstore {
		t.Fatalf("ID = %q, want nutstore", client.ID())
	}
	ctx := context.Background()
	if err := client.Test(ctx); err != nil {
		t.Fatalf("Test: %v", err)
	}
	want := []string{"我的坚果云/ant-browser-backups", "我的坚果云/ant-browser-backups/daily"}
	if strings.Join(store.mkcol, "|") != strings.Join(want, "|") {
		t.Fatalf("MKCOL calls = %v, want %v", store.mkcol, want)
	}

	local := filepath.Join(t.TempDir(), "ant-chrome-backup.zip")
	if err := os.WriteFile(local, []byte("backup-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := client.Upload(ctx, local, "ant-chrome-backup.zip")
	if err != nil {
		t.Fatalf("Upload: %v", err)
	}
	if file.Size != int64(len("backup-bytes")) {
		t.Fatalf("uploaded size = %d", file.Size)
	}
	items, err := client.List(ctx)
	if err != nil || len(items) != 1 || items[0].Name != "ant-chrome-backup.zip" {
		t.Fatalf("List = %#v, %v", items, err)
	}
}

func TestBasicAuthClientRejectsWrongPasswordAndMissingFolderWithoutCreate(t *testing.T) {
	store := &basicAuthWebDAV{dirs: map[string]bool{"": true}, files: map[string][]byte{}}
	server := httptest.NewServer(http.HandlerFunc(store.handle))
	defer server.Close()

	wrong, _ := NewClient(Config{BaseURL: server.URL + "/dav/", RemotePath: "x", Username: "me@example.com", Password: "login-password"})
	if err := wrong.Test(context.Background()); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("wrong password error = %v, want 401", err)
	}
	noCreate, _ := NewClient(Config{BaseURL: server.URL + "/dav/", RemotePath: "missing", Username: "me@example.com", Password: "app-password"})
	if err := noCreate.Test(context.Background()); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("missing folder error = %v", err)
	}
	if len(store.mkcol) != 0 {
		t.Fatalf("MKCOL must not run without CreateMissingDirectories: %v", store.mkcol)
	}
	if _, err := NewClient(Config{BaseURL: server.URL + "/dav/", Username: "me@example.com"}); err == nil {
		t.Fatal("username without password accepted")
	}
}
