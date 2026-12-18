package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseArgs(t *testing.T) {
	cases := []struct {
		args                []string
		port, host, vport   string
		console, tray, quit bool
		autostart           bool
		positional          int
	}{
		{nil, "8098", "localhost", "8088", false, false, false, false, 0},
		{[]string{"9000"}, "9000", "localhost", "8088", false, false, false, false, 1},
		{[]string{"9000", "10.0.0.5", "8090"}, "9000", "10.0.0.5", "8090", false, false, false, false, 3},
		{[]string{"--console"}, "8098", "localhost", "8088", true, false, false, false, 0},
		{[]string{"-console", "9001"}, "9001", "localhost", "8088", true, false, false, false, 1},
		{[]string{"/console"}, "8098", "localhost", "8088", true, false, false, false, 0},
		{[]string{"--tray", "--autostart"}, "8098", "localhost", "8088", false, true, false, true, 0},
		{[]string{"--quit"}, "8098", "localhost", "8088", false, false, true, false, 0},
	}
	for _, c := range cases {
		o := parseArgs(c.args)
		if o.port != c.port || o.vmixHost != c.host || o.vmixPort != c.vport ||
			o.console != c.console || o.tray != c.tray || o.quit != c.quit ||
			o.autostart != c.autostart || len(o.positional) != c.positional {
			t.Errorf("parseArgs(%v) = %+v", c.args, o)
		}
	}
}

// fakeVmix answers the XML API and SnapshotInput like vMix does: it writes a
// JPEG-ish file to the path given in Value.
func fakeVmix(t *testing.T) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("Function") == "SnapshotInput" {
			p := r.URL.Query().Get("Value")
			data := append([]byte{0xFF, 0xD8, 0xFF}, bytes.Repeat([]byte("x"), 500)...)
			data = append(data, []byte(r.URL.Query().Get("Input"))...)
			if err := os.WriteFile(p, data, 0644); err != nil {
				t.Errorf("fake vMix write: %v", err)
			}
			return
		}
		fmt.Fprint(w, `<vmix><version>27</version><inputs>
<input key="aaaa-1111" number="1" type="Colour" title="Black" state="Paused" duration="0"/>
<input key="bbbb-2222" number="2" type="VideoList" title="Clips" state="Paused" duration="0"><list><item selected="true">C:\nope\a.mp4</item><item>C:\nope\b.mp4</item></list></input>
<input key="cccc-3333" number="3" type="Audio" title="Mic" state="Paused" duration="0"/>
</inputs></vmix>`)
	}))
}

func TestServerRoutes(t *testing.T) {
	vm := fakeVmix(t)
	defer vm.Close()

	dir := t.TempDir()
	thumbDir = filepath.Join(dir, "thumbnails")
	snapDir = filepath.Join(dir, "snapshots")
	os.MkdirAll(thumbDir, 0755)
	os.MkdirAll(snapDir, 0755)
	serverPort = "8098"
	vmixBase = vm.URL
	vmixURL = vmixBase + "/api/"

	srv := httptest.NewServer(newMux())
	defer srv.Close()

	get := func(path string) (int, string, []byte) {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, resp.Header.Get("Content-Type"), b
	}

	if code, ct, b := get("/"); code != 200 || !strings.HasPrefix(ct, "text/html") || !strings.Contains(string(b), "v"+VERSION) {
		t.Fatalf("index: %d %s", code, ct)
	}

	var st map[string]interface{}
	_, _, b := get("/settings")
	json.Unmarshal(b, &st)
	if st["port"] != "8098" || st["version"] != VERSION || st["vmixUrl"] != vmixURL {
		t.Fatalf("settings: %s", b)
	}

	if code, _, _ := get("/key/aaaa-1111.jpg"); code != 404 {
		t.Fatalf("key before regen: %d", code)
	}

	var rg map[string]interface{}
	_, _, b = get("/regen")
	json.Unmarshal(b, &rg)
	if rg["generated"] != float64(2) || rg["errors"] != float64(0) {
		t.Fatalf("regen: %s", b)
	}

	for _, p := range []string{"/key/aaaa-1111.jpg", "/key/bbbb-2222.jpg", "/1.jpg", "/2.jpg"} {
		code, ct, body := get(p)
		if code != 200 || ct != "image/jpeg" || len(body) < 100 {
			t.Errorf("%s: %d %s %d bytes", p, code, ct, len(body))
		}
	}
	if code, _, _ := get("/3.jpg"); code != 404 {
		t.Errorf("audio input must be skipped")
	}

	var items struct {
		Key   string `json:"key"`
		Items []struct {
			Index    int    `json:"index"`
			Name     string `json:"name"`
			Selected bool   `json:"selected"`
			Exists   bool   `json:"exists"`
			Thumb    string `json:"thumb"`
		} `json:"items"`
	}
	_, _, b = get("/key/bbbb-2222/items.json")
	if err := json.Unmarshal(b, &items); err != nil || len(items.Items) != 2 ||
		items.Items[0].Name != "a.mp4" || !items.Items[0].Selected || items.Items[0].Exists ||
		items.Items[1].Thumb != "/key/bbbb-2222/item/2.jpg" {
		t.Fatalf("items.json: %s", b)
	}

	var th []map[string]interface{}
	_, _, b = get("/thumbnails")
	json.Unmarshal(b, &th)
	if len(th) != 2 {
		t.Fatalf("thumbnails: %d entries", len(th))
	}

	if _, _, b := get("/clear"); !strings.Contains(string(b), "cleared") {
		t.Fatalf("clear: %s", b)
	}
	if code, _, _ := get("/key/aaaa-1111.jpg"); code != 404 {
		t.Fatalf("key after clear: %d", code)
	}
}
