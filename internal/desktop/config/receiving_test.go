package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/TypeTerrors/gonfig"
	"gopkg.in/yaml.v3"
)

func TestIncomingFolderEditPreservesJSONConfigurationAndHistory(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.json")
	original := []byte(`{"sync-folder":"/existing","state-dir":"./history","receive-mode":"manual","tls-ca":"${LITERAL}","port":50051,"insecure":false}`)
	if err := os.WriteFile(path, original, 0640); err != nil {
		t.Fatal(err)
	}
	// A private umask can remove the group bit during creation. Set the
	// intended starting mode explicitly before checking that it survives.
	if err := os.Chmod(path, 0640); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(dir, `Incoming ${literal} "quotes"`)
	if err := SetReceiveFolder(path, folder); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	var before, after map[string]any
	json.Unmarshal(original, &before)
	if err := json.Unmarshal(data, &after); err != nil {
		t.Fatal(err)
	}
	if after["receive-folder"] != folder {
		t.Fatal(after)
	}
	delete(after, "receive-folder")
	if !reflect.DeepEqual(before, after) {
		t.Fatal("other settings changed", before, after)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0640 {
		t.Fatal("configuration permissions changed", info.Mode())
	}
	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Fatal("editing config must not create receive folder or history", err)
	}
}

func TestIncomingFolderEditPreservesYAMLPlaceholdersAndLiteralChosenPath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	original := "# existing secure profile\nsync-folder: ./Shared\nstate-dir: ./history\nreceive-mode: off # deliberate policy\ntls-ca: ${GOSYNC_TEST_CA:-./ca.pem}\nreceive-folder: ./old # old location\n"
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(dir, "Incoming ${UNSET_GOSYNC_LITERAL} & \"quoted\"")
	if err := SetReceiveFolder(path, folder); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	for _, preserved := range []string{"# existing secure profile", "# deliberate policy", "# old location", "${GOSYNC_TEST_CA:-./ca.pem}"} {
		if !strings.Contains(string(data), preserved) {
			t.Fatalf("lost YAML content %q: %s", preserved, data)
		}
	}
	loaded, err := gonfig.Load[map[string]any](gonfig.WithConfigFile(path), gonfig.WithStrict())
	if err != nil || loaded["receive-folder"] != folder || loaded["receive-mode"] != "off" || loaded["state-dir"] != "./history" || loaded["tls-ca"] != "./ca.pem" {
		t.Fatal("edited YAML changed semantics or interpolated selected path", loaded, err)
	}
	var before, after map[string]any
	yaml.Unmarshal([]byte(original), &before)
	yaml.Unmarshal(data, &after)
	delete(before, "receive-folder")
	delete(after, "receive-folder")
	if !reflect.DeepEqual(before, after) {
		t.Fatal("other YAML settings changed", before, after)
	}
}

func TestIncomingFolderEditRefusesAmbiguousOrReadOnlyConfig(t *testing.T) {
	for _, tc := range []struct{ name, value string }{
		{"bad.json", "{"},
		{"duplicate.json", `{"state-dir":"one","state-dir":"two"}`},
		{"bad.yaml", "[]"},
		{"multiple.yaml", "port: 5\n---\nport: 6\n"},
		{"duplicate.yaml", "state-dir: one\nstate-dir: two\n"},
		{"shared.yaml", "receive-folder: &shared ./old\nsync-folder: *shared\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tc.name)
			os.WriteFile(path, []byte(tc.value), 0600)
			if err := SetReceiveFolder(path, filepath.Join(t.TempDir(), "Incoming")); err == nil {
				t.Fatal("ambiguous configuration was rewritten")
			}
			data, _ := os.ReadFile(path)
			if string(data) != tc.value {
				t.Fatal("failed change modified configuration")
			}
		})
	}
	path := filepath.Join(t.TempDir(), "readonly.json")
	os.WriteFile(path, []byte(`{"state-dir":"./history"}`), 0400)
	if err := SetReceiveFolder(path, "/Incoming"); err == nil {
		t.Fatal("read-only configuration rewritten")
	}
}

func TestIncomingFolderEditPreservesSelectedConfigSymlink(t *testing.T) {
	dir := t.TempDir()
	path, link := filepath.Join(dir, "profile.json"), filepath.Join(dir, "selected.json")
	os.WriteFile(path, []byte(`{"state-dir":"./history"}`), 0600)
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if err := SetReceiveFolder(link, filepath.Join(dir, "Incoming")); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Lstat(link); info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("selected configuration link was replaced")
	}
}
