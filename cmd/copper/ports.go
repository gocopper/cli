package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"strconv"
	"syscall"
	"time"

	"github.com/gocopper/copper/cconfig"
	"github.com/gocopper/copper/cerrors"
)

func (c *RunCmd) checkPorts(startWeb bool) (int, error) {
	var appPort int
	if c.target == "app" {
		config, err := cconfig.NewWithKeyOverrides("config/dev.toml", "")
		if err != nil {
			return 0, err
		}
		var server struct {
			Port int `toml:"port"`
		}
		server.Port = 7501
		if err := config.Load("chttp", &server); err != nil {
			return 0, err
		}
		appPort = server.Port
		if err := checkPort(appPort, "port under [chttp] in config/base.toml"); err != nil {
			return 0, err
		}
	}
	if startWeb {
		port := 3000
		// Read the literal server port in Copper's generated Vite config.
		data, err := os.ReadFile("web/vite.config.ts")
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return 0, cerrors.New(err, "failed to read web/vite.config.ts", nil)
		}
		if match := regexp.MustCompile(`(?s)\bserver\s*:\s*\{[^}]*?\bport\s*:\s*(\d+)`).FindSubmatch(data); match != nil {
			port, _ = strconv.Atoi(string(match[1]))
		}
		if port == appPort {
			return 0, fmt.Errorf("The app and page server both use port %d. Change port under [chttp] in config/base.toml.", port)
		}
		return port, checkPort(port, "port in web/vite.config.ts and the port in host under [vitejs] in config/dev.toml")
	}
	return 0, nil
}

func checkPort(port int, setting string) error {
	// On macOS a wildcard bind can succeed while a loopback address is busy.
	hosts, err := net.LookupHost("localhost")
	if err != nil {
		hosts = []string{"127.0.0.1", "::1"}
	}
	for _, host := range append(hosts, "") {
		listener, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
		if err == nil {
			listener.Close()
			continue
		}
		if host != "" && (errors.Is(err, syscall.EADDRNOTAVAIL) || errors.Is(err, syscall.EAFNOSUPPORT)) {
			continue
		}
		if errors.Is(err, syscall.EADDRINUSE) {
			return fmt.Errorf("Port %d is already in use. Stop the program using it or change %s.", port, setting)
		}
		return cerrors.New(err, fmt.Sprintf("failed to use port %d. Stop any program using it or change %s", port, setting), nil)
	}
	return nil
}

// The app needs Vite on its first request, even before the browser loads JS.
func waitForWeb(ctx context.Context, port int, done <-chan error) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	addr := net.JoinHostPort("localhost", strconv.Itoa(port))
	dialer := net.Dialer{Timeout: 250 * time.Millisecond}
	for {
		conn, err := dialer.DialContext(ctx, "tcp", addr)
		if err == nil {
			return conn.Close()
		}
		select {
		case err := <-done:
			return cerrors.New(err, fmt.Sprintf("page server stopped before listening on port %d", port), nil)
		case <-ctx.Done():
			return cerrors.New(ctx.Err(), fmt.Sprintf("failed to reach the page server on port %d", port), nil)
		case <-time.After(100 * time.Millisecond):
		}
	}
}
