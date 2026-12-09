// Command qrtx-kaneo-proxy sits in front of Kaneo. It checks the signed
// header Google's Identity-Aware Proxy adds (X-Goog-IAP-JWT-Assertion), and
// for a request that carries no Kaneo key of its own it adds one shared
// service key, so a person needs only Google sign-in. See docs/kaneo-sso.md.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"google.golang.org/api/idtoken"
)

// settings are the proxy's flags, checked before anything listens.
type settings struct {
	listen, audience, health string
	upstream                 *url.URL
	allow                    *allowlist
	key                      func() (string, error)
}

// parseSettings reads the flags and refuses a missing one by name. A message
// never holds the key or the allowlist (Q13).
func parseSettings(args []string, getenv func(string) string, out io.Writer) (*settings, error) {
	fs := flag.NewFlagSet("qrtx-kaneo-proxy", flag.ContinueOnError)
	fs.SetOutput(out)
	listen := fs.String("listen", ":8080", "address to listen on")
	upstream := fs.String("upstream", "", "Kaneo URL to forward to (for example http://127.0.0.1:1337)")
	audience := fs.String("audience", "", "expected IAP audience, copied from the IAP console")
	allowFile := fs.String("allow-file", "", "file of allowed emails and @domains, one per line")
	keyFile := fs.String("key-file", "", "file holding the shared Kaneo key (read on each request)")
	keyEnv := fs.String("key-env", "", "name of the environment variable holding the shared Kaneo key")
	health := fs.String("health-path", "/healthz", "path answered without an assertion")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	s := &settings{listen: *listen, audience: *audience, health: *health}
	if *audience == "" {
		return nil, errors.New("--audience is required")
	}
	if *upstream == "" {
		return nil, errors.New("--upstream is required")
	}
	u, err := url.Parse(*upstream)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("--upstream must be an http or https URL")
	}
	s.upstream = u
	if !strings.HasPrefix(*health, "/") {
		return nil, errors.New("--health-path must start with /")
	}
	if *allowFile == "" {
		return nil, errors.New("--allow-file is required")
	}
	text, err := os.ReadFile(*allowFile)
	if err != nil {
		return nil, fmt.Errorf("--allow-file cannot be read: %w", pathless(err))
	}
	if s.allow = parseAllowlist(string(text)); s.allow.empty() {
		return nil, errors.New("--allow-file holds no email or @domain")
	}
	switch {
	case (*keyFile == "") == (*keyEnv == ""):
		return nil, errors.New("give exactly one of --key-file and --key-env")
	case *keyFile != "":
		file := *keyFile
		s.key = func() (string, error) {
			b, err := os.ReadFile(file)
			return strings.TrimSpace(string(b)), err
		}
	default:
		name := *keyEnv
		s.key = func() (string, error) { return strings.TrimSpace(getenv(name)), nil }
	}
	if k, err := s.key(); err != nil || k == "" {
		return nil, errors.New("the shared key source is empty or unreadable (--key-file or --key-env)")
	}
	return s, nil
}

// pathless drops the path from a file error, which names a secret mount.
func pathless(err error) error {
	var pe *os.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}

func main() {
	s, err := parseSettings(os.Args[1:], os.Getenv, os.Stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, "qrtx-kaneo-proxy:", err)
		os.Exit(2)
	}
	v, err := idtoken.NewValidator(context.Background(), idtoken.WithHTTPClient(&http.Client{Timeout: 10 * time.Second}))
	if err != nil {
		fmt.Fprintln(os.Stderr, "qrtx-kaneo-proxy: cannot start the token validator")
		os.Exit(1)
	}
	logger := log.New(os.Stderr, "", log.LstdFlags|log.LUTC)
	srv := &http.Server{
		Addr:              s.listen,
		Handler:           newProxy(v, s.audience, s.allow, s.key, s.health, s.upstream, logger),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	done := make(chan struct{})
	go func() {
		stop := make(chan os.Signal, 1)
		signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
		<-stop
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
		close(done)
	}()
	logger.Printf("listening on %s", s.listen)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintln(os.Stderr, "qrtx-kaneo-proxy:", err)
		os.Exit(1)
	}
	<-done
}
