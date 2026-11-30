package config

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// SetReceiveFolder changes only the selected configuration's incoming directory.
// It does not resolve environment variables, change receiving/security mode, or
// create folders/history. The caller checks service/state ownership first.
func SetReceiveFolder(path, folder string) error {
	if !filepath.IsAbs(folder) || !utf8.ValidString(folder) || strings.ContainsRune(folder, 0) {
		return fmt.Errorf("choose an absolute local incoming folder")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0200 == 0 {
		return fmt.Errorf("configuration is not a writable regular file")
	}
	original, err := os.ReadFile(resolved)
	if err != nil {
		return err
	}
	var updated []byte
	switch strings.ToLower(filepath.Ext(path)) {
	case ".yaml", ".yml":
		updated, err = receivingYAML(original, folder)
	case ".json":
		updated, err = receivingJSON(original, folder)
	default:
		return fmt.Errorf("choose a YAML or JSON configuration")
	}
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(resolved), ".gosync-config-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err = f.Chmod(info.Mode().Perm()); err == nil {
		_, err = f.Write(updated)
	}
	if err == nil {
		err = f.Sync()
	}
	if err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	// Refuse an observed external edit rather than replacing its newer values.
	current, err := os.ReadFile(resolved)
	if err != nil {
		return err
	}
	if !bytes.Equal(current, original) {
		return fmt.Errorf("configuration changed while choosing the incoming folder; try again")
	}
	if err = os.Rename(f.Name(), resolved); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(resolved))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func receivingJSON(data []byte, folder string) ([]byte, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return nil, fmt.Errorf("configuration must contain a JSON object")
	}
	values := map[string]json.RawMessage{}
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		name, ok := key.(string)
		if !ok || values[name] != nil {
			return nil, fmt.Errorf("configuration has an invalid or duplicate setting")
		}
		var value json.RawMessage
		if err = decoder.Decode(&value); err != nil {
			return nil, err
		}
		values[name] = value
	}
	if _, err = decoder.Token(); err != nil {
		return nil, err
	}
	if _, err = decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("configuration has trailing JSON data")
	}
	values["receive-folder"], err = json.Marshal(folder)
	if err != nil {
		return nil, err
	}
	result, err := json.MarshalIndent(values, "", "  ")
	return append(result, '\n'), err
}

func receivingYAML(data []byte, folder string) ([]byte, error) {
	var doc yaml.Node
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&doc); err != nil {
		return nil, err
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("configuration must contain a YAML mapping")
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("configuration must contain one YAML document")
	}
	root := doc.Content[0]
	seen := map[string]bool{}
	var selected *yaml.Node
	for i := 0; i < len(root.Content); i += 2 {
		key := root.Content[i]
		if key.Kind != yaml.ScalarNode || key.Tag != "!!str" || seen[key.Value] {
			return nil, fmt.Errorf("configuration has an invalid or duplicate setting")
		}
		seen[key.Value] = true
		if key.Value == "receive-folder" {
			selected = root.Content[i+1]
		}
	}
	if selected == nil {
		selected = &yaml.Node{}
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "receive-folder"}, selected)
	}
	var referencesSelected func(*yaml.Node) bool
	referencesSelected = func(node *yaml.Node) bool {
		if node.Kind == yaml.AliasNode && node.Alias == selected {
			return true
		}
		for _, child := range node.Content {
			if referencesSelected(child) {
				return true
			}
		}
		return false
	}
	if referencesSelected(&doc) {
		return nil, fmt.Errorf("incoming folder shares a YAML anchor with another setting; edit that configuration explicitly")
	}
	// gonfig expands ${...} in the YAML source before parsing it. Encode literal
	// dollar signs in this one new path as YAML escapes; leave every other node
	// and environment placeholder untouched.
	token := make([]byte, 16)
	if _, err := rand.Read(token); err != nil {
		return nil, err
	}
	marker := "gosync-path-" + hex.EncodeToString(token)
	selected.Kind, selected.Tag, selected.Value, selected.Style = yaml.ScalarNode, "!!str", marker, yaml.DoubleQuotedStyle
	selected.Content, selected.Alias = nil, nil
	var out bytes.Buffer
	encoder := yaml.NewEncoder(&out)
	encoder.SetIndent(2)
	if err := encoder.Encode(&doc); err != nil {
		return nil, err
	}
	if err := encoder.Close(); err != nil {
		return nil, err
	}
	needle := []byte(strconv.Quote(marker))
	if bytes.Count(out.Bytes(), needle) != 1 {
		return nil, fmt.Errorf("cannot encode incoming folder without changing other settings")
	}
	literal := strings.ReplaceAll(strconv.Quote(folder), "$", `\x24`)
	return bytes.Replace(out.Bytes(), needle, []byte(literal), 1), nil
}
