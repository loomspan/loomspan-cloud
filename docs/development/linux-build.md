# Build Full Cloud for local K3s

Run these commands in Bash from the Cloud checkout on the Ubuntu K3s node. On WSL2, keep the checkout in the Linux filesystem, for example under `~/src`. Use the same working tree for editing, building and packaging. A separate Windows checkout will not pick up changes automatically.

This workflow builds from source and imports images directly into one node. It needs network access for source dependencies and base images. It requires neither Docker Desktop nor a registry to publish the resulting images. The build and offline image checks passed on WSL2 amd64. Native Ubuntu and startup with mandatory network protection still need verification.

## Check the tools

Use current Ubuntu packages where available. Reuse working tools. Check these from the same shell that will run the build.

```bash
git --version
python3 --version
java -version
mvn -version
go -C platform version
node --version
npm --version
sudo k3s kubectl get nodes
```

- Use Bash, Python 3.8 or newer, a JDK 21, Maven, Git and the standard Ubuntu build tools (`build-essential`, `ca-certificates` and `curl`). Check that Maven uses the intended JDK. The repository supplies the Gradle wrapper through the JSLT source build.
- Check Git with `GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=probe.test GIT_CONFIG_VALUE_0=ok git config --get probe.test`. Expect `ok`. Upgrade Git if this fails. Git 2.25 ignored the test suite's local repository mapping.
- The build checks the exact Go toolchain in [go.mod](../../platform/go.mod), Node.js in [.node-version](../../platform/.node-version) and npm in [package.json](../../platform/web/package.json). Go can select its toolchain automatically. Use a version manager if system packages differ.
- Install Linux BuildKit with `buildkitd`, `buildctl` and `buildkit-runc` in `/usr/local/bin`, `/usr/bin` or `/opt/loomspan-buildkit/bin`. The helper runs a temporary worker with a private Unix socket and keeps its build cache in `/var/lib/loomspan-buildkit`.

## Build and test

Run as your regular user. The engine build prepares the Framework inputs that the backend build reuses. If you have the Framework Git repository locally, append `--framework-source ../loomspan-framework` to the build command, adjusting the path as needed. Otherwise the build fetches the locked revision.

```bash
bash platform/scripts/build-cloud.sh
```

The [shared source build](../../platform/scripts/build-cloud.sh) is also used for release candidates. Stop if a build fails. The [engine build](../../execution-engine/build-pinned.py) verifies the starter in the packaged JAR. The backend build runs the browser and Go suites and embeds the browser assets. Rebuild after editing the source to avoid packaging stale outputs.

## Load the local images

Use a trusted checkout on a dedicated development node. Run the [image helper](../../platform/scripts/local-images.sh) with administrative access to BuildKit and K3s. It checks the node, packages the local builds using the repository Dockerfiles, imports both images and checks the runtime can resolve their digests. It replaces the two local `:dev` tags. Save the immutable references for the installer.

```bash
mkdir -p "$HOME/.config/loomspan"
(
  set -e
  refs=$(sudo bash platform/scripts/local-images.sh)
  printf '%s\n' "$refs" > "$HOME/.config/loomspan/linux-images.env"
)
cat "$HOME/.config/loomspan/linux-images.env"
```

Expect `backend_image` and `engine_image` values containing `@sha256:`. If packaging fails, stop before using any previously saved file. These images exist only in this node's cache. Repeat the import if K3s removes them.

Return to [local installation](../deployment/local.md#3-install-and-verify-full-cloud) before preflight. The build supplies the installer and workload images. Node protection also requires a trusted matching guard bundle.
