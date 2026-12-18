# Enabling a Full Cloud extension

Review and test each client before enablement and revisit changes to its dependencies or lifecycle. Trace [untrusted choices](trust-model.md) through resolved configuration, factories, constructors, SDK defaults, hooks and pools. Even a connectivity check or eager pool fill can turn validation into a request on a customer's behalf.

Require zero customer-directed connection attempts during initialization, validation, publication and restoration, including for public targets and invalid settings. Defer dialing to explicit invocation. Publication and restore can prepare clients before readiness, without a caller invoking anything. Observe attempts independently of network denial.

At invocation, verify the actual destination inherits [central isolation](network-isolation.md#cloud-out-4) without embedding Cloud policy in Framework or the extension. Exercise the client's protocols and provider behavior separately from general Internet qualification. Check [credential selection](credentials.md) throughout, including implicit authentication and responses that influence subsequent requests.
