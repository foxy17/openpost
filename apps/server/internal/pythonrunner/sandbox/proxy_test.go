package sandbox

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

type fixedResolver map[string]string

func (r fixedResolver) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	return []net.IPAddr{{IP: net.ParseIP(r[host])}}, nil
}

func connect(t *testing.T, server *httptest.Server, method, target string) (*http.Response, *bufio.Reader, net.Conn) {
	t.Helper()
	conn, err := net.Dial("tcp", server.Listener.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	_, err = fmt.Fprintf(conn, "%s %s HTTP/1.1\r\nHost: example.com\r\n\r\n", method, target)
	require.NoError(t, err)
	reader := bufio.NewReader(conn)
	response, err := http.ReadResponse(reader, &http.Request{Method: method})
	require.NoError(t, err)
	return response, reader, conn
}

func TestProxyRefusesPrivateAddresses(t *testing.T) {
	names := fixedResolver{
		"loopback": "127.0.0.1", "home": "192.168.1.1", "docker": "172.17.0.1", "vpn": "100.64.1.1",
		"metadata": "169.254.169.254", "local6": "fd00::1", "mapped": "::ffff:10.0.0.1",
	}
	server := httptest.NewServer(newProxy(names))
	defer server.Close()
	for name := range names {
		response, _, _ := connect(t, server, http.MethodConnect, name+":443")
		require.Equal(t, http.StatusBadGateway, response.StatusCode, name)
	}
}

func TestProxyOnlyTunnelsHTTPS(t *testing.T) {
	server := httptest.NewServer(newProxy(nil))
	defer server.Close()
	for _, target := range []string{"example.com:80", "example.com:5432"} {
		response, _, _ := connect(t, server, http.MethodConnect, target)
		require.Equal(t, http.StatusForbidden, response.StatusCode, target)
	}
	response, _, _ := connect(t, server, http.MethodGet, "http://example.com/")
	require.Equal(t, http.StatusForbidden, response.StatusCode)
}

func TestProxyCarriesBothDirections(t *testing.T) {
	handler := newProxy(nil)
	handler.dial = func(context.Context, string, string) (net.Conn, error) {
		near, far := net.Pipe()
		go func() {
			data := make([]byte, 4)
			_, _ = io.ReadFull(far, data)
			_, _ = far.Write(append([]byte("got "), data...))
			_ = far.Close()
		}()
		return near, nil
	}
	server := httptest.NewServer(handler)
	defer server.Close()
	response, reader, conn := connect(t, server, http.MethodConnect, "example.com:443")
	require.Equal(t, http.StatusOK, response.StatusCode)
	_, err := io.WriteString(conn, "ping")
	require.NoError(t, err)
	answer, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.Equal(t, "got ping", string(answer))
}
