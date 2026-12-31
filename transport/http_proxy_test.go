package transport

import (
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestProxyDialReportsRefusedConnect(t *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "login required", http.StatusProxyAuthRequired)
	}))
	defer proxy.Close()

	proxyURL, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.Dial("tcp", proxyURL.Host)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	c, err := proxyDial(conn, "example.com:80", proxyURL)
	if err == nil {
		t.Fatalf("proxyDial() = %v, nil; want an error when the proxy refuses the CONNECT request", c)
	}
	if !strings.Contains(err.Error(), "407") {
		t.Errorf("proxyDial() error = %q, want it to include the proxy's 407 response", err)
	}
	if _, err := conn.Write([]byte("x")); err == nil {
		t.Error("the connection to the proxy was left open")
	}
}
