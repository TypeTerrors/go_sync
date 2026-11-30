package sessions

import (
	"context"
	"fmt"

	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// The engine sees its familiar transport interface, but every data request is
// confined to the separate session service and a selected participant's token.
type sessionClient struct {
	pb.FileSyncServiceClient
	peer   pb.TransferSessionServiceClient
	access *pb.SessionAccess
	origin string
}

func (c *sessionClient) scoped(ctx context.Context) context.Context {
	return metadata.AppendToOutgoingContext(ctx, "x-gosync-session", c.access.Id, "x-gosync-member", c.access.Member, "x-gosync-capability", c.access.Capability)
}
func (c *sessionClient) ListFiles(context.Context, *pb.Empty, ...grpc.CallOption) (*pb.FileList, error) {
	return nil, status.Error(codes.Unimplemented, "session peers require streaming manifests")
}
func (c *sessionClient) ExchangeManifest(ctx context.Context, opts ...grpc.CallOption) (pb.FileSyncService_ExchangeManifestClient, error) {
	stream, err := c.peer.ExchangeManifest(c.scoped(ctx), opts...)
	if err != nil {
		return nil, err
	}
	return &manifestClient{BidiStreamingClient: stream, origin: c.origin}, nil
}

type manifestClient struct {
	grpc.BidiStreamingClient[pb.ManifestBatch, pb.ManifestBatch]
	origin string
}

func (c *manifestClient) Recv() (*pb.ManifestBatch, error) {
	batch, err := c.BidiStreamingClient.Recv()
	if err != nil {
		return nil, err
	}
	for _, entry := range batch.Files {
		if entry == nil || entry.Origin != c.origin {
			return nil, fmt.Errorf("session manifest contains a non-source revision")
		}
		for id := range entry.Version {
			if id != c.origin {
				return nil, fmt.Errorf("session manifest contains a non-source version")
			}
		}
	}
	return batch, nil
}
func (c *sessionClient) ReadFile(ctx context.Context, req *pb.FileEntry, opts ...grpc.CallOption) (pb.FileSyncService_ReadFileClient, error) {
	return c.peer.ReadFile(c.scoped(ctx), req, opts...)
}
func (c *sessionClient) ReadDelta(ctx context.Context, opts ...grpc.CallOption) (pb.FileSyncService_ReadDeltaClient, error) {
	return c.peer.ReadDelta(c.scoped(ctx), opts...)
}
func (c *sessionClient) ReadRollingDelta(ctx context.Context, opts ...grpc.CallOption) (pb.FileSyncService_ReadRollingDeltaClient, error) {
	return c.peer.ReadRollingDelta(c.scoped(ctx), opts...)
}
func (c *sessionClient) ReadAppend(ctx context.Context, req *pb.AppendRequest, opts ...grpc.CallOption) (pb.FileSyncService_ReadAppendClient, error) {
	return c.peer.ReadAppend(c.scoped(ctx), req, opts...)
}
