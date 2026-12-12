package downloads

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/TypeTerrors/go_sync/internal/autolan"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/servers"
	"golang.org/x/text/cases"
)

const (
	maxBytes   int64 = 1 << 40
	maxFiles         = 8192
	maxHeader        = 1 << 20
	maxMembers       = 64
)

// A fresh signing key identifies a job, independent of the device that
// forwards it. File names are relative to Name, the top-level directory.
// A single regular file has no child entries.
type manifest struct {
	Key        ed25519.PublicKey
	Origin     string
	Targets    []string
	Generation uint64
	Name       string
	Kind       string
	Total      int64
	Files      []dm.File       `json:",omitempty"`
	Digest     []byte          `json:",omitempty"`
	LAN        *autolan.Origin `json:",omitempty"`
}

func fingerprint(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:16])
}

func validID(s string) bool {
	if len(s) != 32 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil && s == strings.ToLower(s)
}

func (h manifest) eligible(id string) bool {
	return len(h.Targets) == 0 || id == h.Origin || slices.Contains(h.Targets, id)
}

func (h manifest) validate() error {
	if !validID(h.Origin) || len(h.Key) != ed25519.PublicKeySize || h.Generation == 0 || len(h.Targets) > maxMembers {
		return errors.New("invalid download identity")
	}
	for _, id := range h.Targets {
		if !validID(id) {
			return errors.New("invalid selected device")
		}
	}
	if err := servers.PortableName(h.Name); err != nil {
		return err
	}
	if strings.HasPrefix(strings.ToLower(h.Name), ".gosync-local-") {
		return errors.New("file name reserved for private download state")
	}
	switch h.Kind {
	case "File", "Magnet", "HTTP", "HTTPS":
	default:
		return errors.New("unknown input type")
	}
	if h.Total < -1 || h.Total > maxBytes || len(h.Files) > maxFiles || len(h.Kind) > 16 {
		return errors.New("unsupported download size or layout")
	}
	if len(h.Digest) > 0 && (len(h.Digest) != sha256.Size || h.Total < 0) {
		return errors.New("invalid final digest")
	}
	if len(h.Files) == 0 {
		return nil
	}
	var total int64
	seen := map[string]bool{}
	fold := cases.Fold()
	for _, f := range h.Files {
		if !fs.ValidPath(f.Name) || len(f.Name) > 2048 || f.Size < 0 || f.Size > maxBytes-total {
			return errors.New("invalid file in download")
		}
		for _, component := range strings.Split(f.Name, "/") {
			if err := servers.PortableName(component); err != nil {
				return err
			}
		}
		key := fold.String(f.Name)
		if seen[key] {
			return fmt.Errorf("duplicate file %q", f.Name)
		}
		seen[key] = true
		total += f.Size
	}
	for key := range seen {
		for parent := path.Dir(key); parent != "."; parent = path.Dir(parent) {
			if seen[parent] {
				return errors.New("a file and directory share the same name")
			}
		}
	}
	if total != h.Total {
		return errors.New("file lengths do not match total")
	}
	return nil
}

func (h manifest) encode() ([]byte, error) {
	if err := h.validate(); err != nil {
		return nil, err
	}
	data, err := json.Marshal(h)
	if len(data) > maxHeader {
		return nil, errors.New("file list exceeds 1 MiB")
	}
	return data, err
}

func decodeManifest(id string, data, signature []byte) (manifest, error) {
	var h manifest
	if len(data) > maxHeader || json.Unmarshal(data, &h) != nil || fingerprint(h.Key) != id || len(h.Key) != ed25519.PublicKeySize || !ed25519.Verify(h.Key, data, signature) {
		return h, errors.New("invalid signed download description")
	}
	return h, h.validate()
}

// Bind every proof to a specific version, position, length and digest.
// A valid chunk replayed at another offset cannot be accepted.
func proofMessage(generation uint64, index, length int, digest []byte) []byte {
	b := binary.BigEndian.AppendUint64(nil, generation)
	b = binary.BigEndian.AppendUint64(b, uint64(index))
	b = binary.BigEndian.AppendUint64(b, uint64(length))
	return append(b, digest...)
}

func (h manifest) chunkLength(index int) int {
	if index < 0 || index >= int(maxBytes/dm.ChunkSize) {
		return 0
	}
	if h.Total < 0 {
		return dm.ChunkSize
	}
	return int(max(0, min(int64(dm.ChunkSize), h.Total-int64(index)*dm.ChunkSize)))
}
