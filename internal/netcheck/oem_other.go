//go:build !windows

package netcheck

func decodeOEM(b []byte) string {
	return string(b)
}
