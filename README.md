# hakcertstream
Basic implementation of certstream to print new subdomains and domains

## Usage

Literally just run it.

```
hakcertstream
```

### Flags

- `-url` CertStream WebSocket URL (default `wss://certstream.calidog.io`)

Example using a custom CertStream server:

```
hakcertstream -url wss://certstream.example.com
```
