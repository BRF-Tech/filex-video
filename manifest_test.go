package filexvideo

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/brf-tech/filex/backend/pkg/pluginkit/plugintest"

	"github.com/brf-tech/filex-video/internal/plan"
)

// filex-app.json is the only file an administrator reviews. These tests hold
// it to what filex refuses at install (as far as plugintest knows it) and to
// what this app does: the kinds it opens are the kinds internal/plan knows,
// it reads the file it is handed and streams it, its interface may play
// those streams, and the module describes exactly that manifest.

func readManifestFile(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("filex-app.json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestManifest_ParsesStrictly(t *testing.T) {
	m, err := ParseManifest(readManifestFile(t))
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "video" || m.Version == "" || m.Wasm == nil || m.UI == nil {
		t.Fatalf("manifest %+v", m)
	}
	if _, err := ParseManifest([]byte(`{"name":"x","version":"1.0.0","permisions":[]}`)); err == nil {
		t.Fatal("a misspelt field is refused, as filex refuses it")
	}
	if _, err := ParseManifest(append(readManifestFile(t), []byte(`{}`)...)); err == nil {
		t.Fatal("trailing data is refused")
	}
}

// manifest.embed.json is filex-app.json without its `wasm` block, member for
// member, in the same order (go generate writes it; CI compares the bytes).
func TestManifest_EmbedIsFresh(t *testing.T) {
	full := readManifestFile(t)
	embedded, err := os.ReadFile("manifest.embed.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(embedded, ManifestJSON()) {
		t.Fatal("the module embeds another manifest.embed.json than the one on disk")
	}
	var a, b map[string]any
	if err := json.Unmarshal(full, &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(embedded, &b); err != nil {
		t.Fatal(err)
	}
	delete(a, "wasm")
	if !reflect.DeepEqual(a, b) {
		t.Fatal("manifest.embed.json is not filex-app.json without its wasm block: run go generate ./...")
	}
	if !slices.Equal(topKeys(t, embedded), slices.DeleteFunc(topKeys(t, full), func(k string) bool { return k == "wasm" })) {
		t.Fatal("manifest.embed.json has the members in another order: run go generate ./...")
	}
}

func topKeys(t *testing.T, b []byte) []string {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(b))
	if _, err := dec.Token(); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, tok.(string))
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			t.Fatal(err)
		}
	}
	return keys
}

// What `describe` answers is the manifest the administrator approved: filex
// refuses the module otherwise (name, version, permissions, and the
// interface it describes).
func TestManifest_DescribeIsTheManifest(t *testing.T) {
	onDisk, err := ParseManifest(readManifestFile(t))
	if err != nil {
		t.Fatal(err)
	}
	onDisk.Wasm = nil
	a, _ := json.Marshal(onDisk)
	b, _ := json.Marshal(Manifest())
	if !bytes.Equal(a, b) {
		t.Fatalf("describe answers another manifest:\n%s\n%s", b, a)
	}
}

// What plugintest knows of filex's install checks: the streaming media ones
// (ui.media_stream without media:stream is refused) and a viewer's (an
// interface, kinds by extension or type, no engine kinds).
func TestManifest_WhatFilexChecks(t *testing.T) {
	m := Manifest()
	for _, f := range plugintest.InspectManifest(m).Errors() {
		t.Errorf("filex would refuse it: %s", f)
	}
	for _, f := range plugintest.InspectManifestLanguages(m, plugintest.LangOpts{}).Errors() {
		t.Errorf("a text is missing a language: %s", f)
	}
	if !slices.Equal(m.Languages, []string{"en", "tr"}) {
		t.Fatalf("languages %v", m.Languages)
	}
	if m.Filex != ">=0.63.0" {
		t.Fatalf("filex %q: streaming media (media:stream, ui.media_stream) came in 0.63.0, and filex before it refuses both", m.Filex)
	}
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(m.Version) {
		t.Fatalf("version %q is not MAJOR.MINOR.PATCH", m.Version)
	}
	// The probe runs inside a page call: its own clock (30 s) must fit in
	// the call's.
	if m.Limits.MemoryPages < 256 || m.Limits.MemoryPages > 4096 || m.Limits.CallTimeoutS < 45 || m.Limits.CallTimeoutS > 60 {
		t.Fatalf("limits %+v", m.Limits)
	}
}

// Two permissions: reading the file it is handed, and streaming it. Nothing
// written, no network, no state, no settings; the interface's grants are
// derived by filex and never listed.
func TestManifest_TheNarrowestGrant(t *testing.T) {
	m := Manifest()
	if !slices.Equal(m.Permissions, []string{"files:read", "media:stream"}) {
		t.Fatalf("permissions %v, want files:read and media:stream", m.Permissions)
	}
	for k, reason := range m.PermissionReasons {
		switch k {
		case "files:read", "media:stream", "ui", "ui:media-stream":
		default:
			t.Fatalf("a reason for %q, which the app does not ask for", k)
		}
		if reason["en"] == "" || reason["tr"] == "" {
			t.Fatalf("the reason for %q is not in both languages", k)
		}
	}
	// The review says the server's processor or graphics card does the
	// work: an administrator approves that knowingly.
	why := m.PermissionReasons["media:stream"]
	if !strings.Contains(why["en"], "processor") || !strings.Contains(why["en"], "graphics card") ||
		!strings.Contains(why["tr"], "işlemci") || !strings.Contains(why["tr"], "ekran kartı") {
		t.Fatalf("the media:stream reason does not say what it uses: %v", why)
	}
	if m.UI == nil || !m.UI.MediaStream {
		t.Fatal("the interface plays streams: ui.media_stream")
	}
	if m.UI.PackageFetch || m.UI.Download || m.UI.FramePackage || m.UI.ConnectBlob || m.UI.Print || len(m.UI.CSP) > 0 || len(m.UI.External) > 0 {
		t.Fatalf("the interface asks for more than its own files and its streams: %+v", m.UI)
	}
	if len(m.Actions) > 0 || len(m.Settings) > 0 || len(m.PublicPages) > 0 || len(m.NewDocuments) > 0 {
		t.Fatal("the app has no actions, settings, public pages or new documents")
	}
}

func sorted(s []string) []string {
	out := slices.Clone(s)
	slices.Sort(out)
	return out
}

// One viewer, for the kinds internal/plan knows, opening the page.
func TestManifest_TheKinds(t *testing.T) {
	m := Manifest()
	if len(m.Views) != 1 {
		t.Fatalf("views %+v", m.Views)
	}
	v := m.Views[0]
	if v.ID != "player" || v.Placement != "viewer" || v.UI != "index.html" || v.Applies.Kind != "file" || len(v.Applies.Mime) > 0 {
		t.Fatalf("view %+v", v)
	}
	if _, err := os.Stat(filepath.Join("ui", v.UI)); err != nil {
		t.Fatalf("the view opens %s, which ui/ does not have", v.UI)
	}
	if !slices.Equal(sorted(v.Applies.Ext), sorted(plan.Extensions())) {
		t.Fatalf("the viewer opens %v, internal/plan knows %v", v.Applies.Ext, plan.Extensions())
	}
	for _, e := range v.Applies.Ext {
		if e != strings.ToLower(e) || strings.HasPrefix(e, ".") {
			t.Fatalf("%q: an extension is lower-case, without its dot", e)
		}
	}
	// TypeScript sources are .ts, Go modules .mod: a viewer that claimed
	// either would open source code in a video player.
	for _, e := range []string{"ts", "mod"} {
		if slices.Contains(v.Applies.Ext, e) {
			t.Fatalf(".%s is not claimed", e)
		}
	}
}

// The module and the interface are downloaded from this repository's GitHub
// release of the tag being installed, and pinned by their hashes.
func TestManifest_Downloads(t *testing.T) {
	m, err := ParseManifest(readManifestFile(t))
	if err != nil {
		t.Fatal(err)
	}
	const release = "https://github.com/BRF-Tech/filex-video/releases/download/{tag}/"
	hex := regexp.MustCompile(`^[0-9a-f]{64}$`)
	if m.Wasm.URL != release+"plugin.wasm" || !hex.MatchString(m.Wasm.SHA256) {
		t.Fatalf("wasm %+v", m.Wasm)
	}
	if m.UI.Bundle.URL != release+"ui.zip" || !hex.MatchString(m.UI.Bundle.SHA256) {
		t.Fatalf("ui.bundle %+v", m.UI.Bundle)
	}
	if m.Homepage != "https://github.com/BRF-Tech/filex-video" {
		t.Fatalf("homepage %q", m.Homepage)
	}
}
