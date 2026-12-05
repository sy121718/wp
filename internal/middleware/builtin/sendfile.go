package builtin

import (
	"io"
	"net/http"

	"go_wp/pkg/web"
)

type sfWriterOnly struct{ io.Writer }

type sfUnwrapper interface{ Unwrap() http.ResponseWriter }

func sfZeroCopyTarget(w http.ResponseWriter) io.ReaderFrom {
	for depth := 0; w != nil && depth < 8; depth++ {
		if rf, ok := w.(io.ReaderFrom); ok {
			return rf
		}
		u, ok := w.(sfUnwrapper)
		if !ok {
			return nil
		}
		w = u.Unwrap()
	}
	return nil
}

func sfForward(inner http.ResponseWriter, r io.Reader) (int64, error) {
	if rf := sfZeroCopyTarget(inner); rf != nil {
		return rf.ReadFrom(r)
	}
	return io.Copy(sfWriterOnly{inner}, r)
}

func sfCommitHeader(w http.ResponseWriter) {
	_ = web.Flush(w)
}

type sendfileWriter struct {
	http.ResponseWriter

	zc io.ReaderFrom
}

var (
	_ http.ResponseWriter = (*sendfileWriter)(nil)
	_ io.ReaderFrom       = (*sendfileWriter)(nil)
)

func newSendfileWriter(w http.ResponseWriter) *sendfileWriter {
	return &sendfileWriter{ResponseWriter: w, zc: sfZeroCopyTarget(w)}
}

func (w *sendfileWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *sendfileWriter) ReadFrom(r io.Reader) (int64, error) {
	sfCommitHeader(w.ResponseWriter)
	if w.zc != nil {
		return w.zc.ReadFrom(r)
	}
	return io.Copy(sfWriterOnly{w}, r)
}
