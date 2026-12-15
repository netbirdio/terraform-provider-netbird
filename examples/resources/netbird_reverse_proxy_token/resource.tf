resource "netbird_reverse_proxy_token" "example" {
  name       = "proxy-eu1"
  expires_in = 7776000 # 90 days

  # Revoking a token disconnects the proxies that use it, so issue the new
  # one first and hand it to the proxy before the old one goes.
  lifecycle {
    create_before_destroy = true
  }
}
