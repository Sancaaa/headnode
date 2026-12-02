package agent

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/coder/websocket"

	"headnode/protocol"
)

// 64 KB per frame: big enough that a gigabyte is not a million tiny writes,
// small enough that the agent holds almost nothing in memory.
const downloadChunk = 64 * 1024

var (
	errIsDir      = errors.New("is a directory")
	errNotRegular = errors.New("not a regular file")
)

// runDownload sends one file to the server (protocol.md §4, `download`): a text
// frame with the name and size, then the bytes as binary frames, then a normal
// close. If the file cannot be opened, it closes with the reason instead of
// sending a header, so the server can answer the browser with a proper error.
func runDownload(ctx context.Context, conn *websocket.Conn, rawParams json.RawMessage) error {
	var params protocol.DownloadParams
	if err := json.Unmarshal(rawParams, &params); err != nil {
		conn.Close(websocket.StatusInternalError, "bad session parameters")
		return err
	}
	// As another account (M13, D-73): a helper running as that account reads the file,
	// and the agent passes its bytes on.
	if params.RunAs != "" {
		return runDownloadAs(ctx, conn, params)
	}

	d, err := prepareDownload(params.Path)
	if err != nil {
		conn.Close(websocket.StatusInternalError, closeReason(describe(err)))
		return err
	}
	defer d.close()

	// We only write on this connection. CloseRead reads (and drops) what the
	// server sends, and cancels the context it returns when the connection ends,
	// so a browser that cancelled the download stops the agent at once instead of
	// after the next failed write.
	ctx = conn.CloseRead(ctx)

	header, err := json.Marshal(protocol.DownloadHeader{Name: d.name, Size: d.size})
	if err != nil {
		return err
	}
	if err := conn.Write(ctx, websocket.MessageText, header); err != nil {
		return nil
	}

	out := &frameWriter{ctx: ctx, conn: conn}
	err = d.write(ctx, out)
	switch {
	case err == nil:
		conn.Close(websocket.StatusNormalClosure, "")
		return nil
	case out.failed || ctx.Err() != nil:
		return nil // the other side is gone: nothing more to do
	default:
		// Say it plainly: a normal close would make a cut-off file look complete.
		conn.Close(websocket.StatusInternalError, closeReason(d.failure+describe(err)))
		return err
	}
}

// downloadSource is what a download session is about to send, and how to send it. The same
// description serves the agent's own session and the helper that reads as another
// account (D-73): both only differ in what the bytes are written to, which is why write
// takes an io.Writer and not a WebSocket.
type downloadSource struct {
	name    string // the file's name, or the folder's name plus ".zip"
	size    int64  // how many bytes follow, or -1 when that is not known until the end (a zip)
	failure string // what a read error is introduced with in the close reason
	write   func(ctx context.Context, w io.Writer) error
	close   func()
}

// prepareDownload looks at the path. A folder is sent as a zip archive, built while it
// is sent; anything that is not a folder (or cannot be looked at) takes the single-file
// path, which also reports the errors.
func prepareDownload(p string) (*downloadSource, error) {
	if abs, err := absPath(p); err == nil {
		if info, err := os.Stat(abs); err == nil && info.IsDir() {
			return &downloadSource{
				name: zipName(abs), size: -1, failure: "zip error: ",
				write: func(ctx context.Context, w io.Writer) error { return writeZip(ctx, w, abs) },
				close: func() {},
			}, nil
		}
	}
	file, size, name, err := openForDownload(p)
	if err != nil {
		return nil, err
	}
	return &downloadSource{
		name: name, size: size, failure: "read error: ",
		write: func(ctx context.Context, w io.Writer) error { return copyChunks(ctx, w, file) },
		close: func() { file.Close() },
	}, nil
}

// copyChunks copies a file in chunks of downloadChunk. WriteTo is hidden on purpose:
// os.File would otherwise pick its own, smaller buffer, and a gigabyte would be twice
// as many frames.
func copyChunks(ctx context.Context, w io.Writer, file io.Reader) error {
	buf := make([]byte, downloadChunk)
	_, err := io.CopyBuffer(w, struct{ io.Reader }{file}, buf)
	if err == nil {
		err = ctx.Err()
	}
	return err
}

// openForDownload opens a regular file for reading. Directories and special
// files (devices, pipes) are refused: reading /dev/zero would never end.
func openForDownload(p string) (file *os.File, size int64, name string, err error) {
	abs, err := absPath(p)
	if err != nil {
		return nil, 0, "", err
	}
	file, err = os.Open(abs)
	if err != nil {
		return nil, 0, "", err
	}
	info, err := file.Stat() // of what was opened: a link has been followed
	if err != nil {
		file.Close()
		return nil, 0, "", err
	}
	if info.IsDir() {
		file.Close()
		return nil, 0, "", errIsDir
	}
	if !info.Mode().IsRegular() {
		file.Close()
		return nil, 0, "", errNotRegular
	}
	if isSecretFile(info) {
		file.Close()
		return nil, 0, "", errSecretFile
	}
	return file, info.Size(), filepath.Base(abs), nil
}
