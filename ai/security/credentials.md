# Authority on application-directed paths

Applications may supply their own credentials. An allowed public request can still exercise a privileged identity without revealing its secret. Prevent both disclosure and use of platform keys, certificates and credentials on behalf of applications. Review client defaults as well as explicit options. Keep ambient provider profiles, credential variables and Application Default Credentials out of the engine image and pod. Use distinct synthetic credential canaries to detect both outbound disclosure and which identity actually authenticated.

Apply [tenant Vertex requirements](../../docs/product-intent.md#identity-and-permission) to effective settings after variable resolution. Require the application's service-account JSON. Reject file or URI selection and missing or invalid credentials before preparation. A host fallback could silently charge or authorize work against a shared account.

## Listener authority

[Public routing](network-isolation.md#destinations) grants only external caller rights, even for the installation's own services. At `127.0.0.1:8443`, an extension can attempt transport to the shared engine listener. Preserve mutual TLS, Console API key and authorization checks. Restrict the readiness identity to the local instance snapshot. Never infer authority from loopback.

The authenticated HTTPS probe exercises the actual connector and TLS path. An in-process ping can succeed when that path fails. Probing through management would make a backend outage take a healthy engine out of readiness. Keep this probe independent of the backend.
