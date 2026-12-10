//go:build windows

package desktop

import (
	"context"
	"net"

	"github.com/Microsoft/go-winio"
)

func dialNativeSessionPipe(ctx context.Context, path string) (net.Conn, error) {
	return winio.DialPipeContext(ctx, path)
}
