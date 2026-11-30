package source

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/go-resty/resty/v2"
)

func OpenHTTP(ctx context.Context, address string) (io.ReadCloser, error) {
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("invalid HTTP URL %q", address)
	}

	transport := &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		DialContext:         (&net.Dialer{Timeout: 20 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout: 20 * time.Second, ResponseHeaderTimeout: 30 * time.Second,
		IdleConnTimeout: 30 * time.Second, DisableCompression: true,
	}
	client := resty.New().SetTransport(transport).SetRetryCount(2).SetRetryWaitTime(time.Second)
	response, err := client.R().SetContext(ctx).SetHeader("Accept-Encoding", "identity").
		SetHeader("User-Agent", "sabd-coursework/1.0").SetDoNotParseResponse(true).Get(address)
	if err != nil {
		if response != nil && response.RawBody() != nil {
			_ = response.RawBody().Close()
		}

		transport.CloseIdleConnections()
		return nil, err
	}

	if response.StatusCode() != http.StatusOK {
		_ = response.RawBody().Close()
		transport.CloseIdleConnections()
		return nil, fmt.Errorf("GET %s: HTTP %d", address, response.StatusCode())
	}

	return &httpBody{ReadCloser: response.RawBody(), transport: transport}, nil
}

type httpBody struct {
	io.ReadCloser
	transport *http.Transport
}

func (b *httpBody) Close() error {
	err := b.ReadCloser.Close()
	b.transport.CloseIdleConnections()
	return err
}
