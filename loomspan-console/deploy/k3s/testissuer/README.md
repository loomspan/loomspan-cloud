# HTTPS issuer fixture

This test command generates an ES256 signing key and an HTTPS leaf issued by a
disposable local CA. It publishes the public signing key at
`<issuer>/.well-known/jwks.json` and mints short-lived user bearer tokens for
`owner@example.test` and `nonowner@example.test`. Each token includes the
configured issuer, the `authenticated` audience, expiry, and the top-level
identity claims. The default token lifetime is five minutes and the maximum is
30 minutes. Generate fresh TLS material for each run. The fixture CA and leaf
are valid for 24 hours.

## Local use

From `loomspan-console/` with the module's pinned Go toolchain, build the
command. On Linux, drop `.exe` from the executable name. Use a new directory for
each fixture.

```powershell
go build -o ./build/loomspan-testissuer.exe ./deploy/k3s/testissuer
$issuerTool = './build/loomspan-testissuer.exe'
$issuerState = Join-Path ([IO.Path]::GetTempPath()) ('loomspan-issuer-' + [guid]::NewGuid())
$fixtureIssuer = 'https://localhost:8443/auth/v1'
& $issuerTool init -dir $issuerState -issuer $fixtureIssuer
```

Run `& $issuerTool serve -dir $issuerState -listen 127.0.0.1:8443` in the test
issuer process. Stop it to simulate loss of reachability. Restart it with the
same directory to keep serving the same signing key and certificate. To replace
the signing key, stop the fixture, run `& $issuerTool rotate -dir $issuerState`,
then serve the same issuer again. Existing tokens keep their original key IDs.
Go's fixed key cache determines when those IDs next require a fetch.

Use `$ownerToken = & $issuerTool mint -dir $issuerState -user owner` to capture
the token without displaying it. Use `-user nonowner` to get a separate signed
identity. Pass tokens in an in-process HTTP client's Authorization header and
keep them out of shell tracing, logs, and acceptance evidence.
Use `mint -dir $issuerState -email Owner@Example.com` to override a stock
identity and preserve the exact email spelling in the signed claim.

## Isolated Pod setup

Use an explicitly designated test context and a fresh test namespace, or a
disposable local K3s cluster with its own context. Use the regular Linux
`loomspan-cloud` image. Build the fixture for the node architecture with
`CGO_ENABLED=0` and `GOOS=linux`. Put the fixture binary at
`/usr/local/bin/loomspan-testissuer` in a test-only Linux image with a shell, and
make both images available to the selected node.

1. In the test namespace, run an issuer fixture Pod with a writable `emptyDir`
   mounted at `/fixture` and a shell command that keeps the Pod running. Create
   a ClusterIP Service named `test-issuer` with port and targetPort `8443` and a
   selector that matches only that fixture Pod. Use the Service FQDN in the
   issuer URL. The commands below assume the default cluster domain.

   ```powershell
   $fixtureTool = '/usr/local/bin/loomspan-testissuer'
   $fixtureIssuer = "https://test-issuer.$cloudTestNamespace.svc.cluster.local:8443/auth/v1"
   kubectl --context $cloudTestContext -n $cloudTestNamespace exec pod/$issuerPod -- `
     $fixtureTool init -dir /fixture/state -issuer $fixtureIssuer
   $fixtureCA = kubectl --context $cloudTestContext -n $cloudTestNamespace exec pod/$issuerPod -- `
     cat /fixture/state/ca.pem
   ```

   Keep the TLS leaf and signing private keys inside the fixture Pod. Provide
   only the CA PEM to the isolated backend. Mount it read-only and set
   `SSL_CERT_FILE=/etc/loomspan/test-issuer/ca.pem` on that Linux backend. To
   retain its ordinary roots as well, create a combined PEM with the image's
   `/etc/ssl/certs/ca-certificates.crt` and this fixture CA and select that file
   in `SSL_CERT_FILE`. Leave TLS hostname and certificate verification enabled.

2. Configure the backend startup `issuer` with the same exact URL and mount its
   YAML at `/etc/loomspan/config/cloud.yaml`. Use a dedicated disposable
   PostgreSQL database and its separately mounted password file. Keep
   PostgreSQL TLS configuration separate from issuer trust. The installed
   profile has additional volume and mounted Secret prerequisites described
   in the [installer README](../README.md). A disposable fixture deployment
   can mount these explicit startup inputs directly. If it enforces network
   policy, give the isolated Go Pod egress to cluster DNS, the issuer Pod on
   TCP 8443 and its dedicated PostgreSQL; keep the fixture Service private.

3. With no fixture listener yet running, observe ready Go over a Pod
   port-forward and capture backend Pod UID, container ID and restart count.
   Capture the owner token through an isolated fixture exec. Retry the same
   POST with the same still-valid token after starting the listener. The
   initial Create should return 503, the recovered request 201, and its
   repeat 200 with the same `applicationId` and `namespace`. A distinct
   nonowner token using the same slug should return 201 for a different
   namespace. Recheck Pod identity. Keep the port-forward bound to loopback.

   ```powershell
   $ownerToken = kubectl --context $cloudTestContext -n $cloudTestNamespace exec pod/$issuerPod -- `
     $fixtureTool mint -dir /fixture/state -user owner
   # This exec keeps the listener attached. Run it in the isolated fixture session.
   kubectl --context $cloudTestContext -n $cloudTestNamespace exec pod/$issuerPod -- `
     $fixtureTool serve -dir /fixture/state -listen 0.0.0.0:8443
   ```

   Send a JSON body like `{"slug":"sales"}` to
   `POST /api/cloud/v1/applications` with `Content-Type: application/json` and
   `Authorization: Bearer <captured fixture token>`. Stop the fixture listener
   to take the issuer offline again. The component tests cover 9:59 and the
   exact ten-minute boundary without waiting in a live Pod.

4. Stop the fixture listener and port-forward, discard the in-memory tokens,
   and remove only the resources created for this isolated run. If using a
   disposable cluster, remove that cluster and its fixture-only images and
   storage.
