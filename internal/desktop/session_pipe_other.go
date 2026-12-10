//go:build !windows

package desktop

import (
	"context"
	"errors"
	"net"
)

func dialNativeSessionPipe(context.Context, string) (net.Conn, error) {
	return nil, errors.New("in-process DIALux sessions require Windows")
}
