//go:build !darwin && !linux

package downloads

import (
	"context"

	pb "github.com/TypeTerrors/go_sync/proto"
)

func (*Manager) visibleFolder(receiving, string) bool { return false }

func (*Manager) browseFolders(context.Context, settingsSnapshot, *pb.PeerFolderQuery) (*pb.PeerFolderPage, error) {
	return nil, errSettingsDenied
}

func (*Manager) changeFolder(context.Context, receiving, string, *pb.PeerFolderChoice) error {
	return errSettingsDenied
}
