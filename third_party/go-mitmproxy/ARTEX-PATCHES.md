# Local changes to go-mitmproxy v1.9.5

Upstream: https://github.com/lqqyt2423/go-mitmproxy (MIT, see `LICENSE`).

ARTEX vendors this module to add a single security hook to `proxy.Options`:

- `DialContext func(ctx context.Context, network, addr string) (net.Conn, error)`
  is used by `Proxy.getUpstreamConn` for direct upstream connections. It lets
  the caller resolve a hostname once, validate every IP against its SSRF policy,
  and dial the validated IP literal, preventing DNS-rebinding TOCTOU between
  policy check and connection.
- `getUpstreamConn` passes `sslInsecure=false` to `helper.GetProxyConn` so TLS
  certificates for an HTTPS upstream proxy are always verified, independently
  of the target MITM certificate setting (`SslInsecure`).
