// Command devserver serves the same page and the same Go API over plain HTTP on 127.0.0.1, so headless
// Chrome can test the real front end without opening any window. It is a test tool, not part of the
// shipped app. Dialogs are fakes: "save" writes into -save-dir, "open link" only records the URL.
package main

import (
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/reeper316099/ResistanceScope/go/core"
	"github.com/reeper316099/ResistanceScope/go/embeddata"
	"github.com/reeper316099/ResistanceScope/go/frontend"
	"github.com/reeper316099/ResistanceScope/go/shell"
)

type fakeDialogs struct {
	dir    string
	mu     sync.Mutex
	opened []string
}

func (f *fakeDialogs) SaveFile(name, _ string) (string, error) {
	return filepath.Join(f.dir, name), nil
}
func (f *fakeDialogs) OpenURL(u string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opened = append(f.opened, u)
	return nil
}

func main() {
	addr := flag.String("addr", "127.0.0.1:0", "listen address (loopback only)")
	dataDir := flag.String("data", "", "data folder to serve (default: the embedded data)")
	saveDir := flag.String("save-dir", os.TempDir(), "where fake 'save' dialogs write")
	flag.Parse()

	host, _, err := net.SplitHostPort(*addr)
	if err != nil || (host != "127.0.0.1" && host != "localhost" && host != "::1") {
		log.Fatal("devserver only listens on loopback")
	}
	var data fs.FS = embeddata.Data()
	if *dataDir != "" {
		data = os.DirFS(*dataDir)
	}
	dialogs := &fakeDialogs{dir: *saveDir}
	api, err := shell.NewApi(core.NewStore(data), dialogs, "devserver", os.Getenv("RS_METRICS") == "1")
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/", shell.APIHandler(api))
	mux.HandleFunc("/test/opened", func(w http.ResponseWriter, r *http.Request) {
		dialogs.mu.Lock()
		defer dialogs.mu.Unlock()
		fmt.Fprintln(w, len(dialogs.opened), dialogs.opened)
	})
	mux.Handle("/", shell.AssetHandler(frontend.Web()))

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("RS_DEVSERVER http://%s\n", ln.Addr())
	log.Fatal(http.Serve(ln, mux))
}
