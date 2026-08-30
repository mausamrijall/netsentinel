# License Issuance Webhook Guide

A test web service that receives payment provider (e.g. PayPal) webhook POSTs,
verifies the JWT-signed order, and issues a NetSentinel license.

## Flow

1. Customer pays via PayPal.
2. PayPal sends `POST /webhook/paypal` with JSON containing the order:
   company name, plan, node count, expiry, and a JWT-signed `license` token.
3. The webhook verifies the JWT signature (HS256 shared secret or EdDSA).
4. If valid and not expired, a NetSentinel license is signed with the admin
   Ed25519 private key and returned as JSON, plus written to the output dir.

## Build & Run

```bash
# Build
cd cmd/license-webhook && go build -o ../../bin/license-webhook .

# HS256 mode (shared secret)
./bin/license-webhook \
  --addr :8090 \
  --alg HS256 \
  --jwt-secret 'paypal-test-secret' \
  --license-key keys/private.key \
  --output-dir licenses
```

The license private key is the base64 Ed25519 key used by
`internal/license.CreateLicense`. It defaults to `keys/private.key`.

### EdDSA mode

```bash
# Use the same keys/public.key (base64) as the verify key
./bin/license-webhook \
  --addr :8090 \
  --alg EdDSA \
  --verify-key keys/public.key \
  --license-key keys/private.key \
  --output-dir licenses
```

## Test with curl

Generate a JWT signed with the matching secret. Using a tiny Go one-liner is
easiest, or use the `sign-token` helper below. Here is a Python example:

```bash
# Build a signed order token with Python (HS256)
python3 - <<'EOF'
import base64, hashlib, hmac, json, time

def b64(b):
    return base64.urlsafe_b64encode(b).rstrip(b'=')

secret = b"paypal-test-secret"
header = b64(json.dumps({"alg": "HS256", "typ": "JWT"}).encode())
payload = b64(json.dumps({
    "company": "acme-corp",
    "plan": "annual",
    "nodes": 50,
    "expires_at": int(time.time()) + 365*86400,
}).encode())
msg = header + b"." + payload
sig = b64(hmac.new(secret, msg, hashlib.sha256).digest())
print((msg + b"." + sig).decode())
EOF
```

Then send the webhook:

```bash
# Replace <TOKEN> with the generated JWT
curl -s -X POST http://localhost:8090/webhook/paypal \
  -H 'Content-Type: application/json' \
  -d '{
    "company": "acme-corp",
    "plan": "annual",
    "nodes": 50,
    "expires_at": 1817185780,
    "license": "<TOKEN>"
  }'
```

Successful response (HTTP 201):

```json
{
  "company_id": "acme-corp",
  "license_key": "LICENSE-1817174580",
  "max_nodes": 50,
  "expires_at": 1817185780,
  "signature": "3aB9..."
}
```

The license is also written to `licenses/acme-corp-<expires_at>.json`.

## Health check

```bash
curl http://localhost:8090/health
# ok
```

## Error handling

| Status | Meaning                                            |
|--------|----------------------------------------------------|
| 400    | Invalid JSON body                                  |
| 401    | Bad JWT signature, expired order, or field mismatch |
| 405    | Non-POST request                                   |
| 201    | License issued                                     |

## Notes

- This service is for **testing** the payment-to-license flow. Production
  deployments should use PayPal's official webhook verification (HMAC of the
  raw body plus event validation).
- The JWT secret/verify key is the "some private key" used to authenticate
  orders; it is independent of the Ed25519 key that signs the final license.
