"""Run the production Phase 1 REST route in a single disposable Docker/K3s node."""

import argparse
import base64
import hashlib
import http.client
import io
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import socket
import ssl
import subprocess
import tempfile
import time
from zipfile import ZIP_DEFLATED, ZipFile, ZipInfo

MODULE = Path(__file__).resolve().parents[3]
REPO = MODULE.parent
MANIFESTS = MODULE / "deploy/k3s/manifests"
SAMPLE = MODULE / "internal/cloudbackend/testdata/staging"
HOST = "phase1-cloud.test"
ENGINE_DNS = "execution-engine.loomspan-engine.svc"
MANAGEMENT = "loomspan-management"
ENGINE = "loomspan-engine"
ENTRY = "/api/cloud/v1/applications"
TRACE_ROOT = "/var/lib/loomspan/engine-traces"
DATA_ROOT = "/srv/loomspan-phase1"
DB = "loomspan_test_phase1"
DB_SERVICE = "10.43.21.7"
ISSUER_SERVICE = "10.43.21.8"
ISSUER = f"https://{ISSUER_SERVICE}:8443/auth/v1"
K3S = "rancher/k3s:v1.34.13-k3s1"
TRAEFIK = "traefik:v3.8.0"
POSTGRES = "postgres:17-alpine"
JAVA = "eclipse-temurin:21-jre"
IMAGES = {
    K3S: "fb940fd33b04fe6894e5c09ca1d976e25a5eb378e2ee49144401d660dd1d306f",
    TRAEFIK: "00c9734983e74ae35a1fc18eaee9e9da13f3dde95c4e45b3b8c3b60e0dbd2d17",
    POSTGRES: "f9cf3e1f0066f0eb0c48707d864f0ac5941e9ff454a072077d97a4d278d07d73",
    JAVA: "18bb4a91a3dea3f03ee31d3755af34dfb40f904fc77ab56cdc2f092e32fff9c2",
}


def run(*args, data=None, env=None, quiet=False, timeout=180):
    result = subprocess.run(
        args, input=data, text=True, encoding="utf-8", errors="replace", env=env,
        stdout=subprocess.PIPE, stderr=subprocess.PIPE, cwd=MODULE, timeout=timeout,
    )
    if result.returncode:
        detail = "" if quiet else f"\n{result.stderr.strip()}"
        raise RuntimeError(f"{args[0]} command failed ({result.returncode}): {args[1:]}{detail}")
    return result.stdout


def digest(data):
    return hashlib.sha256(data).hexdigest()


def emit(event, **fields):
    print(json.dumps({"event": event, **fields}), flush=True)


def wait_until(condition, description, seconds=90):
    deadline = time.monotonic() + seconds
    last = None
    while time.monotonic() < deadline:
        try:
            if value := condition():
                return value
        except (RuntimeError, OSError, http.client.HTTPException) as error:
            last = error
        time.sleep(0.4)
    raise RuntimeError(f"Timed out waiting for {description}. Last error: {last}")


def object_spec(api, kind, name, namespace=None, **fields):
    metadata = {"name": name}
    if namespace is not None:
        metadata["namespace"] = namespace
    return {"apiVersion": api, "kind": kind, "metadata": metadata, **fields}


class Fixture:
    def __init__(self, args, directory):
        self.args = args
        self.dir = directory
        self.scope = "loomspan-phase1-" + secrets.token_hex(6)
        self.cloud_image = self.scope + "-cloud:verify"
        self.engine_image = self.scope + "-engine:verify"
        self.pause_image = self.scope + "-pause:verify"
        self.owned_images = []
        self.port = None
        self.owned_network = False
        self.owned_node = False
        self.stage = "preflight"
        self.policy = None

    def docker(self, *args, **options):
        return run("docker", "--context", self.args.context, *args, **options)

    def kube(self, *args, **options):
        return self.docker("exec", "-i", self.scope, "kubectl", "--context", "default", *args, **options)

    def apply(self, *objects, quiet=False):
        manifest = objects[0] if len(objects) == 1 and isinstance(objects[0], str) else json.dumps(
            {"apiVersion": "v1", "kind": "List", "items": objects})
        self.kube("apply", "--server-side", "-f", "-", data=manifest, quiet=quiet)

    def secret(self, namespace, name, data, kind="Opaque"):
        self.apply(object_spec("v1", "Secret", name, namespace, type=kind,
                              data={key: base64.b64encode(value).decode() for key, value in data.items()}), quiet=True)

    def cert_secret(self, namespace, name, leaf, kind="Opaque"):
        data = {key: (self.dir / path).read_bytes() for key, path in {
            "tls.crt": f"{leaf}.pem", "tls.key": f"{leaf}.key"}.items()}
        if kind == "Opaque":
            data["ca.crt"] = (self.dir / "fixture-ca.pem").read_bytes()
        self.secret(namespace, name, data, kind)

    def preflight(self):
        endpoint = run("docker", "context", "inspect", self.args.context, "--format", "{{.Endpoints.docker.Host}}").strip()
        assert endpoint.startswith(("unix:///", "npipe:////./pipe/")), "fixture Docker daemon must be local"
        for image, expected in IMAGES.items():
            refs = json.loads(self.docker("image", "inspect", "--format", "{{json .RepoDigests}}", image))
            assert any(ref.endswith("@sha256:" + expected) for ref in (refs or [])), f"unexpected {image} digest"
        for path, expected in [
            (self.args.crds, "bd5d1fe7fd51d2c16c03fb102b13c83f6e0286d76ab5d0d6d097445c4133a483"),
            (self.args.rbac, "01e592c73d42c225351fe41b40162fc77ec5239773e7d7be81d40bba08f65f27"),
        ]:
            assert digest(path.read_bytes()) == expected, f"unexpected digest for {path.name}"
        fixture_pkg = Path("ai/loomspan/cloud/engine/fixture")
        classes = sorted((self.args.engine_jar.parent / "test-classes" / fixture_pkg).glob("Milestone*.class"))
        names = {path.name for path in classes}
        assert {"MilestoneInvocationEvidence.class", "MilestoneExecutorConfiguration.class"}.issubset(names)
        version = run("go", "run", "./internal/buildtool", "framework-inputs", "version").strip()
        run("go", "run", "./internal/buildtool", "framework-inputs", "verify")
        assert re.fullmatch(r"[\w.\-]+", version), f"unexpected pinned version {version!r}"
        framework_commit = json.loads((MODULE / "framework-inputs.lock").read_text(encoding="utf-8"))["commit"]
        jar = self.args.engine_jar.read_bytes()
        with ZipFile(io.BytesIO(jar)) as archive:
            starter = archive.read(f"BOOT-INF/lib/loomspan-spring-boot-starter-{version}.jar")
            jslt_file = next(name for name in archive.namelist() if name.startswith("BOOT-INF/lib/jslt-"))
            jslt = archive.read(jslt_file)
        provenance = json.loads((self.args.engine_jar.parent / "pinned-framework.json").read_text(encoding="utf-8-sig"))
        assert provenance == {"frameworkCommit": framework_commit, "frameworkVersion": version,
                              "starterSha256": digest(starter), "wrapperSha256": digest(jar)}, "wrapper pin provenance differs"
        engine_context = self.dir / "engine-image"
        cloud_context = self.dir / "cloud-image"
        for context in (engine_context, cloud_context):
            context.mkdir()
        (engine_context / "engine.jar").write_bytes(jar)
        shutil.copyfile(REPO / "execution-engine/src/main/docker/snapshot-readiness.sh", engine_context / "snapshot-readiness.sh")
        readiness = engine_context / "snapshot-readiness.sh"
        readiness.write_bytes(readiness.read_bytes().replace(b"\r\n", b"\n"))
        destination = engine_context / "fixture-classes" / fixture_pkg
        destination.mkdir(parents=True)
        for path in classes:
            shutil.copyfile(path, destination / path.name)
        env = os.environ | {"GOOS": "linux", "GOARCH": "amd64", "CGO_ENABLED": "0"}
        linker = "-X github.com/loomspan/loomspan-cloud/platform/internal/release.productVersion=" + version
        run("go", "build", "-trimpath", "-ldflags", linker, "-o", cloud_context / "loomspan-cloud", "./cmd/loomspan-cloud", env=env)
        run("go", "build", "-trimpath", "-o", cloud_context / "loomspan-testissuer", "./deploy/k3s/testissuer", env=env)
        emit("inputs", scope=self.scope, frameworkCommit=framework_commit, version=version, images=IMAGES,
             wrapperSha256=digest(jar), starterSha256=digest(starter), jsltSha256=digest(jslt),
             fixtureClasses={path.name: digest(path.read_bytes()) for path in classes},
             cloudSha256=digest((cloud_context / "loomspan-cloud").read_bytes()))
        return version, engine_context, cloud_context

    def build_images(self, engine_context, cloud_context):
        self.stage = "fixture image assembly"
        pause_context = self.dir / "pause-image"
        pause_context.mkdir()
        for image, context, dockerfile in [
            (self.cloud_image, cloud_context, f"""
FROM {POSTGRES}
COPY --chmod=0755 loomspan-cloud loomspan-testissuer /usr/local/bin/
USER 10001:10001
ENTRYPOINT ["/usr/local/bin/loomspan-cloud"]
"""),
            (self.engine_image, engine_context, f"""
FROM {JAVA}
WORKDIR /app
COPY engine.jar /app/engine.jar
COPY fixture-classes /app/fixture-classes
COPY --chmod=0555 snapshot-readiness.sh /app/snapshot-readiness.sh
USER 10001:10001
ENTRYPOINT ["java", "-Dloader.path=/app/fixture-classes", "-cp", "/app/engine.jar", "org.springframework.boot.loader.launch.PropertiesLauncher"]
"""),
            (self.pause_image, pause_context, f"""
FROM {POSTGRES}
ENTRYPOINT ["/bin/sleep", "infinity"]
"""),
        ]:
            self.docker("build", "--platform", "linux/amd64", "--pull=false", "--network", "none",
                        "-t", image, "-f", "-", context, data=dockerfile)
            self.owned_images.append(image)

    def start_node(self):
        self.stage = "disposable K3s startup"
        self.docker("network", "create", "--driver", "bridge", "--label", f"loomspan.fixture={self.scope}", self.scope)
        self.owned_network = True
        self.docker("run", "-d", "--pull=never", "--name", self.scope, "--label", f"loomspan.fixture={self.scope}",
                    "--network", self.scope, "--privileged", "-p", "127.0.0.1::30443", K3S, "server",
                    "--disable=traefik,servicelb,coredns,metrics-server,local-storage", "--snapshotter=overlayfs",
                    "--disable-default-registry-endpoint", f"--pause-image=docker.io/library/{self.pause_image}")
        self.owned_node = True
        binding = self.docker("port", self.scope, "30443/tcp").strip()
        assert re.fullmatch(r"127\.0\.0\.1:\d+", binding), f"expected loopback-only ingress, got {binding}"
        self.port = int(binding.rsplit(":", 1)[1])
        nodes = wait_until(lambda: json.loads(self.kube("get", "nodes", "-o", "json"))["items"], "K3s node")
        assert len(nodes) == 1, "expected a single disposable node"
        assert nodes[0]["status"]["nodeInfo"]["kubeletVersion"] == "v1.34.13+k3s1"
        docker = ["docker", "--context", self.args.context]
        with subprocess.Popen([*docker, "image", "save", TRAEFIK, POSTGRES, self.cloud_image,
                               self.engine_image, self.pause_image], stdout=subprocess.PIPE, cwd=MODULE) as archive:
            try:
                result = subprocess.run([*docker, "exec", "-i", self.scope, "ctr", "-n", "k8s.io", "images",
                                         "import", "--snapshotter", "overlayfs", "-"],
                                        stdin=archive.stdout, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE,
                                        cwd=MODULE, timeout=240)
            finally:
                archive.stdout.close()
            if result.returncode:
                raise RuntimeError("Could not import cached fixture images: " + result.stderr.decode(errors="replace"))
            assert archive.wait(timeout=30) == 0, "failed to export cached fixture images"
        self.kube("wait", "--for=condition=Ready", "node", "--all", "--timeout=120s")
        emit("node", name=nodes[0]["metadata"]["name"], uid=nodes[0]["metadata"]["uid"], loopbackPort=self.port)

    def make_certs(self):
        def openssl(*args):
            run(self.args.openssl, *args, quiet=True)

        path = self.dir
        openssl("req", "-new", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-256", "-x509",
                "-noenc", "-days", "1", "-subj", "/CN=Phase 1 fixture CA", "-out", path / "fixture-ca.pem",
                "-keyout", path / "fixture-ca.key", "-addext", "basicConstraints=critical,CA:TRUE",
                "-addext", "keyUsage=critical,keyCertSign,cRLSign")
        for leaf, san, purpose in [
            ("ingress", f"DNS:{HOST}", "serverAuth"),
            ("engine", f"DNS:{ENGINE_DNS}", "serverAuth"),
            ("management", "URI:spiffe://loomspan-cloud/management/backend", "clientAuth"),
            ("readiness", "URI:spiffe://loomspan-cloud/engine/readiness", "clientAuth"),
        ]:
            extension = path / f"{leaf}.ext"
            extension.write_text(f"subjectAltName={san}\nextendedKeyUsage={purpose}\nkeyUsage=digitalSignature\n", encoding="ascii")
            openssl("req", "-new", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-256", "-noenc",
                    "-subj", f"/CN=Phase 1 fixture {leaf}", "-out", path / f"{leaf}.csr", "-keyout", path / f"{leaf}.key")
            openssl("x509", "-req", "-in", path / f"{leaf}.csr", "-CA", path / "fixture-ca.pem",
                    "-CAkey", path / "fixture-ca.key", "-CAcreateserial", "-out", path / f"{leaf}.pem",
                    "-days", "1", "-extfile", extension)

    def deploy(self, version):
        self.stage = "fixture TLS, ingress and workloads"
        self.make_certs()
        for manifest in (MANIFESTS / "namespaces.yaml", MANIFESTS / "identity.yaml", self.args.crds, self.args.rbac):
            self.apply(manifest.read_text(encoding="utf-8"))
        self.kube("wait", "--for=condition=Established", "crd/ingressroutes.traefik.io", "--timeout=90s")
        self.deploy_traefik()
        self.cert_secret(MANAGEMENT, "phase1-ingress", "ingress", "kubernetes.io/tls")
        self.cert_secret(MANAGEMENT, "loomspan-management-client-tls", "management")
        self.cert_secret(ENGINE, "loomspan-engine-server-tls", "engine")
        self.cert_secret(ENGINE, "loomspan-engine-readiness-tls", "readiness")
        console_key = secrets.token_hex(32).encode()
        for namespace in (MANAGEMENT, ENGINE):
            self.secret(namespace, "loomspan-console-api-key", {"api-key": console_key})
        self.secret(MANAGEMENT, "phase1-postgres", {"password": secrets.token_hex(32).encode()})
        self.secret(MANAGEMENT, "loomspan-variable-encryption-key", {"key": base64.b64encode(secrets.token_bytes(32))})
        self.deploy_dependencies()
        self.deploy_storage()
        self.write_mission_config(15 if getattr(self.args, "mission_timeout_rollout", False) else 60, 60)
        self.deploy_product()
        self.wait_for_product()
        self.kube("-n", "default", "rollout", "status", "deploy/phase1-traefik", "--timeout=120s")
        linux_version = self.kube("-n", MANAGEMENT, "exec", "deploy/loomspan-cloud", "--",
                                  "/usr/local/bin/loomspan-cloud", "--version").strip()
        assert linux_version == version, linux_version
        backend = self.pod(MANAGEMENT, "loomspan-cloud")
        engine = self.pod(ENGINE, "execution-engine")
        emit("workloads", cloudVersion=linux_version, backendPod=backend["metadata"]["name"],
             backendUid=backend["metadata"]["uid"], enginePod=engine["metadata"]["name"], engineUid=engine["metadata"]["uid"],
             projections={
                 MANAGEMENT: ["phase1-postgres/password", "loomspan-management-client-tls/{tls.crt,tls.key,ca.crt}",
                              "loomspan-console-api-key/api-key"],
                 ENGINE: ["loomspan-engine-server-tls/{tls.crt,tls.key,ca.crt}",
                          "loomspan-engine-readiness-tls/{tls.crt,tls.key,ca.crt}", "loomspan-console-api-key/api-key"],
             })

    def wait_for_product(self):
        for namespace, name in [(ENGINE, "execution-engine"), (MANAGEMENT, "loomspan-cloud")]:
            self.kube("-n", namespace, "rollout", "status", f"deploy/{name}", "--timeout=120s")

    def deploy_traefik(self):
        labels = {"app": "phase1-traefik"}
        self.apply(object_spec("v1", "ServiceAccount", "traefik-ingress-controller", "default"), object_spec(
            "apps/v1", "Deployment", "phase1-traefik", "default",
            spec={"selector": {"matchLabels": labels}, "template": {
                "metadata": {"labels": labels}, "spec": {
                    "serviceAccountName": "traefik-ingress-controller",
                    "containers": [{"name": "traefik", "image": TRAEFIK, "imagePullPolicy": "Never",
                                    "args": ["--providers.kubernetescrd=true", "--entrypoints.websecure.address=:8443",
                                             "--entrypoints.websecure.transport.respondingtimeouts.readtimeout=40s",
                                             "--entrypoints.websecure.transport.respondingtimeouts.writetimeout=40s",
                                             "--api.insecure=true", "--accesslog=true", "--accesslog.format=json"],
                                    "ports": [{"name": "websecure", "containerPort": 8443}]}],
                }}},
        ), object_spec("v1", "Service", "phase1-traefik", "default",
                       spec={"type": "NodePort", "selector": labels,
                             "ports": [{"name": "websecure", "port": 443, "targetPort": "websecure", "nodePort": 30443}]}))

    def deploy_dependencies(self):
        labels = lambda name: {"app": name}
        for name, address, port in [("phase1-postgres", DB_SERVICE, 5432), ("phase1-issuer", ISSUER_SERVICE, 8443)]:
            self.apply(object_spec("v1", "Service", name, MANAGEMENT,
                                   spec={"clusterIP": address, "selector": labels(name), "ports": [{"port": port}]}))
        postgres = object_spec("v1", "Pod", "phase1-postgres", MANAGEMENT,
                               spec={"containers": [{
                                   "name": "postgres", "image": POSTGRES, "imagePullPolicy": "Never",
                                   "env": [{"name": "POSTGRES_USER", "value": "loomspan"}, {"name": "POSTGRES_DB", "value": DB},
                                           {"name": "POSTGRES_PASSWORD_FILE", "value": "/password/password"}],
                                   "readinessProbe": {"tcpSocket": {"port": 5432}, "periodSeconds": 2},
                                   "volumeMounts": [{"name": "password", "mountPath": "/password", "readOnly": True}],
                               }], "volumes": [{"name": "password", "secret": {"secretName": "phase1-postgres"}}]})
        postgres["metadata"]["labels"] = labels("phase1-postgres")
        issuer = object_spec("v1", "Pod", "phase1-issuer", MANAGEMENT,
                             spec={"securityContext": {"runAsUser": 10001, "runAsGroup": 10001, "fsGroup": 10001},
                                   "containers": [{
                                       "name": "issuer", "image": self.cloud_image, "imagePullPolicy": "Never",
                                       "command": ["/bin/sh", "-ec"],
                                       "args": ['loomspan-testissuer init -dir /issuer/state -issuer "$ISSUER"; '
                                                'exec loomspan-testissuer serve -dir /issuer/state -listen 0.0.0.0:8443'],
                                       "env": [{"name": "ISSUER", "value": ISSUER}],
                                       "readinessProbe": {"tcpSocket": {"port": 8443}, "periodSeconds": 2},
                                       "volumeMounts": [{"name": "state", "mountPath": "/issuer"}],
                                   }], "volumes": [{"name": "state", "emptyDir": {}}]})
        issuer["metadata"]["labels"] = labels("phase1-issuer")
        self.apply(postgres, issuer)
        self.kube("-n", MANAGEMENT, "wait", "--for=condition=Ready", "pod/phase1-postgres", "pod/phase1-issuer", "--timeout=120s")
        ca = self.kube("-n", MANAGEMENT, "exec", "phase1-issuer", "--", "cat", "/issuer/state/ca.pem")
        self.apply(object_spec("v1", "ConfigMap", "phase1-issuer-ca", MANAGEMENT, data={"ca.pem": ca}))

    def deploy_storage(self):
        dirs = [DATA_ROOT + "/" + path for path in [
            "packs", "engine-traces", "manual-uploads", "application-logs", "catalogs", "config"]]
        self.docker("exec", self.scope, "mkdir", "-p", *dirs)
        self.docker("exec", self.scope, "chown", "10001:10001", *dirs)
        for namespace, claim, directory in [(MANAGEMENT, "loomspan-data", DATA_ROOT), (ENGINE, "loomspan-engine-traces", dirs[1])]:
            volume = claim + "-phase1"
            self.apply(object_spec("v1", "PersistentVolume", volume,
                                   spec={"storageClassName": "", "capacity": {"storage": "1Gi"},
                                         "accessModes": ["ReadWriteOnce"], "persistentVolumeReclaimPolicy": "Retain",
                                         "claimRef": {"name": claim, "namespace": namespace},
                                         "hostPath": {"path": directory, "type": "Directory"}}),
                       object_spec("v1", "PersistentVolumeClaim", claim, namespace,
                                   spec={"storageClassName": "", "accessModes": ["ReadWriteOnce"],
                                         "volumeName": volume, "resources": {"requests": {"storage": "1Gi"}}}))
            self.kube("-n", namespace, "wait", "--for=jsonpath={.status.phase}=Bound", f"pvc/{claim}", "--timeout=90s")

    def write_mission_config(self, default, maximum):
        config = self.dir / "cloud.yaml"
        config.write_text(f"""startup:
  mission-timeout-default: {default}s
  mission-timeout-maximum: {maximum}s
  issuer: {ISSUER}
  postgres:
    host: {DB_SERVICE}
    port: 5432
    database: {DB}
    user: loomspan
    tls:
      mode: disable
    password-file: /etc/loomspan/postgres/password
reloadable: {{}}
""", encoding="ascii")
        target = f"{DATA_ROOT}/config/cloud.yaml"
        self.docker("cp", config, f"{self.scope}:{target}.new")
        self.docker("exec", self.scope, "mv", f"{target}.new", target)

    def inspect_mission_config(self):
        name = "phase1-inspect-mission"
        manifest = (MANIFESTS / "mission-timeout-inspector.yaml").read_text(encoding="utf-8")
        inspector, = self.decode_manifests(manifest.replace("__NAME__", name).replace("__IMAGE__", self.cloud_image))
        inspector["spec"]["containers"][0]["imagePullPolicy"] = "Never"
        self.apply(inspector)
        try:
            self.kube("-n", MANAGEMENT, "wait", "--for=jsonpath={.status.phase}=Succeeded", f"pod/{name}", "--timeout=45s")
            return json.loads(self.kube("-n", MANAGEMENT, "logs", name))
        finally:
            self.kube("-n", MANAGEMENT, "delete", "pod", name, "--ignore-not-found", "--timeout=30s")

    def stop_workload(self, namespace, app):
        self.kube("-n", namespace, "scale", f"deploy/{app}", "--replicas=0")

        def stopped():
            deploy = json.loads(self.kube("-n", namespace, "get", f"deploy/{app}", "-o", "json"))
            status = deploy["status"]
            if status.get("observedGeneration", 0) < deploy["metadata"]["generation"] or status.get("replicas", 0):
                return False
            pods = json.loads(self.kube("-n", namespace, "get", "pods", "-l",
                                       f"app.kubernetes.io/name={app}", "-o", "json"))
            return not pods["items"]

        wait_until(stopped, f"{app} workload and its pods exiting", seconds=120)

    def deploy_product(self):
        policy = self.inspect_mission_config()
        invoke_service = (MANIFESTS / "invoke-service.yaml").read_text(encoding="utf-8")
        ingress = (MANIFESTS / "ingress.yaml").read_text(encoding="utf-8")
        self.apply(invoke_service.replace("__PUBLIC_NANOS__", policy["publicNanoseconds"]))
        self.apply(ingress.replace("__HOSTNAME__", HOST).replace("__INGRESS_TLS__", "phase1-ingress")
                   .replace("__PUBLIC_BUDGET__", policy["public"])
                   .replace("__PUBLIC_NANOS__", policy["publicNanoseconds"]))
        backend = (MANIFESTS / "backend.yaml").read_text(encoding="utf-8")
        backend = (backend.replace("__IMAGE__", self.cloud_image).replace("__POSTGRES_SECRET__", "phase1-postgres")
                   .replace("__POSTGRES_KEY__", "password").replace("              __POSTGRES_CA_ITEM__\n", "")
                   .replace("__PUBLIC_NANOS__", policy["publicNanoseconds"]).replace("__MISSION_DEFAULT__", policy["default"])
                   .replace("__MISSION_MAXIMUM__", policy["maximum"]))
        engine = (MANIFESTS / "engine.yaml").read_text(encoding="utf-8").replace("__ENGINE_IMAGE__", self.engine_image)
        cloud_deploy, service = self.decode_manifests(backend)
        engine_deploy, = self.decode_manifests(engine)
        c_spec = cloud_deploy["spec"]["template"]["spec"]
        c_spec["containers"][0].update(imagePullPolicy="Never",
                                      env=[{"name": "SSL_CERT_FILE", "value": "/etc/loomspan/issuer/ca.pem"}])
        c_spec["containers"][0]["volumeMounts"].append({"name": "issuer", "mountPath": "/etc/loomspan/issuer", "readOnly": True})
        c_spec["volumes"].append({"name": "issuer", "configMap": {"name": "phase1-issuer-ca"}})
        java = engine_deploy["spec"]["template"]["spec"]["containers"][0]
        java["imagePullPolicy"] = "Never"
        java["env"][0]["value"] = "k3s,milestone-fixture"
        java["env"].append({"name": "SPRING_MAIN_SOURCES",
                            "value": "ai.loomspan.cloud.engine.fixture.MilestoneExecutorConfiguration"})
        self.apply(cloud_deploy, service, engine_deploy)
        self.policy = policy

    def decode_manifests(self, manifest):
        remaining = self.kube("create", "--dry-run=client", "-f", "-", "-o", "json", data=manifest).lstrip()
        decoder = json.JSONDecoder()
        while remaining:
            obj, offset = decoder.raw_decode(remaining)
            if obj.get("kind") == "List":
                yield from obj["items"]
            else:
                yield obj
            remaining = remaining[offset:].lstrip()

    def pod(self, namespace, app):
        pods = json.loads(self.kube("-n", namespace, "get", "pods", "-l", f"app.kubernetes.io/name={app}", "-o", "json"))["items"]
        available = [pod for pod in pods if "deletionTimestamp" not in pod["metadata"]]
        assert len(available) == 1, f"expected one active {app} Pod"
        return available[0]

    def mint(self, *flags):
        return self.kube("-n", MANAGEMENT, "exec", "phase1-issuer", "--", "/usr/local/bin/loomspan-testissuer",
                         "mint", "-dir", "/issuer/state", "-ttl", "15m", *flags, quiet=True).strip()

    def sql(self, sql):
        return self.kube("-n", MANAGEMENT, "exec", "phase1-postgres", "--", "psql", "-XAt", "-v", "ON_ERROR_STOP=1",
                         "-U", "loomspan", "-d", DB, "-c", sql).strip()

    def engine_log(self, marker):
        lines = self.kube("-n", ENGINE, "logs", "deploy/execution-engine").splitlines()
        return [line.removeprefix(marker) for line in lines if line.startswith(marker)]

    def snapshot(self):
        script = """
printf 'header = "X-loomspan-Api-Key: %s"\\n' "$LOOMSPAN_CONSOLE_API_KEY" |
curl --disable --config - --silent --show-error --fail --noproxy '*' --connect-timeout 2 --max-time 5 \
    --resolve execution-engine.loomspan-engine.svc:8443:127.0.0.1 \
    --cacert /var/run/loomspan/engine-transport/ca.crt \
    --cert /var/run/loomspan/engine-readiness/tls.crt --key /var/run/loomspan/engine-readiness/tls.key \
    https://execution-engine.loomspan-engine.svc:8443/_loomspan/observability/v1/instance
"""
        return json.loads(self.kube("-n", ENGINE, "exec", "deploy/execution-engine", "--", "/bin/sh", "-ec", script))

    def route(self, expected_seconds=90):
        routers = json.loads(self.kube("-n", "default", "exec", "deploy/phase1-traefik", "--",
                                      "wget", "-qO-", "http://127.0.0.1:8080/api/http/routers"))
        invoke = [row for row in routers if row.get("priority") == 200 and HOST in row.get("rule", "")]
        if len(invoke) != 1 or invoke[0]["status"] != "enabled":
            return None
        minutes, seconds = divmod(expected_seconds, 60)
        expected = f"{minutes}m{seconds}s" if minutes else f"{seconds}s"
        if invoke[0]["respondingTimeouts"] != {"readTimeout": expected, "writeTimeout": expected}:
            return None
        return invoke[0]

    def cleanup(self):
        errors = []
        commands = []
        if self.owned_node:
            commands.append(("rm", "-f", "-v", self.scope))
        if self.owned_network:
            commands.append(("network", "rm", self.scope))
        if self.owned_images:
            commands.append(("image", "rm", *self.owned_images))
        for command in commands:
            try:
                self.docker(*command, timeout=60)
            except RuntimeError as error:
                errors.append(str(error))
        if errors:
            raise RuntimeError("Fixture cleanup failed: " + "; ".join(errors))
        emit("cleanup", scope=self.scope)


class LocalHTTPS(http.client.HTTPSConnection):
    def connect(self):
        endpoint = socket.create_connection(("127.0.0.1", self.port), self.timeout)
        self.sock = self._context.wrap_socket(endpoint, server_hostname=HOST)


class PublicClient:
    def __init__(self, fixture, token):
        self.port = fixture.port
        self.trust = ssl.create_default_context(cafile=str(fixture.dir / "fixture-ca.pem"))
        self.token = token

    def request(self, path, body=None, *, method=None, token=None, kind="application/json", chunked=False, rate=None):
        headers = {"Authorization": "Bearer " + (self.token if token is None else token)}
        if body is not None:
            headers["Content-Type"] = kind
        if isinstance(body, dict):
            body = json.dumps(body, separators=(",", ":")).encode()
        if chunked or rate is not None:
            raw = body
            block = 64 << 10

            def parts():
                start = time.monotonic()
                for offset in range(0, len(raw), block):
                    if rate is not None:
                        time.sleep(max(0, start + offset / rate - time.monotonic()))
                    yield raw[offset: offset + block]
            body = parts()
            if not chunked:
                headers["Content-Length"] = str(len(raw))
        connection = LocalHTTPS(HOST, port=self.port, context=self.trust, timeout=220)
        start = time.monotonic()
        try:
            operation = method or ("GET" if body is None else "POST")
            connection.request(operation, path, body=body, headers=headers, encode_chunked=chunked)
            response = connection.getresponse()
            data = response.read()
            elapsed = time.monotonic() - start
            if response.getheader("Content-Type", "").split(";")[0] == "application/json":
                data = json.loads(data)
            return response.status, data, elapsed
        finally:
            connection.close()


def pack(namespace, release="staged"):
    stream = io.BytesIO()
    sources = [
        ("SKILL.md", (SAMPLE / "SKILL.md").read_bytes().replace(b"APPLICATION_NAMESPACE", namespace.encode(), 1)),
        ("loomspan/execution.yaml", (SAMPLE / "execution.yaml").read_bytes()),
        ("loomspan/skills/echo-authored.yaml", (SAMPLE / "echo-authored.yaml").read_bytes().replace(
            b"release: staged", f"release: {release}".encode(), 1)),
    ]
    with ZipFile(stream, mode="w", compression=ZIP_DEFLATED) as archive:
        for name, data in sources:
            archive.writestr(ZipInfo(f"{namespace}/{name}"), data, compress_type=ZIP_DEFLATED)
    return stream.getvalue()


def expect(response, want_status, **fields):
    actual, body, _ = response
    assert actual == want_status and isinstance(body, dict), (want_status, response)
    assert all(body.get(key) == value for key, value in fields.items()), (fields, response)
    return body


def mission_timeout_rollout(fixture):
    fixture.stage = "mission timeout startup policy"
    client = PublicClient(fixture, fixture.mint("-email", "Owner@Example.com"))
    route = wait_until(fixture.route, "90s Invoke route")
    wait_until(lambda: client.request(ENTRY + "/u9-missing/requests/u9-missing")[0] == 404, "public Cloud API")
    inherit, explicit = [
        expect(client.request(ENTRY, {"slug": slug}), 201, existing=False)["namespace"]
        for slug in ("inherit", "override")
    ]
    for namespace in (inherit, explicit):
        assert re.fullmatch(r"u[0-9]+-(?:inherit|override)", namespace)
    engine_id = fixture.snapshot()["instanceId"]

    def override(duration, status=204):
        reply = client.request(f"{ENTRY}/{explicit}/settings/mission-timeout", {"override": duration}, method="PUT")
        assert reply[0] == status, reply

    def publish(namespace, release, timeout):
        prefix = f"{ENTRY}/{namespace}"
        data = pack(namespace, release)

        def validated():
            stage = expect(client.request(prefix + "/staging", data, kind="application/zip"), 200)
            return stage if stage["validation"]["status"] == "completed" else None

        staged = wait_until(validated, "completed validation against the authenticated JVM")
        assert staged["validation"]["engineReport"]["valid"], staged
        receipt = expect(client.request(prefix + "/publish", {"selectedRevisionId": staged["stagedRevisionId"]}),
                         200, status="succeeded")
        snapshot = fixture.snapshot()
        assert snapshot["instanceId"] == engine_id
        active, = [row for row in snapshot["namespaces"] if row["namespace"] == namespace]
        assert active["publicationVersion"] == receipt["targetVersion"] and active["missionTimeout"] == timeout, active
        emit("timeoutGeneration", namespace=namespace, active=timeout, instanceId=engine_id,
             version=active["publicationVersion"], generation=active["generationId"])

    def invoke(namespace, status, result=None, timeout=None):
        started = len(fixture.engine_log("MILESTONE_INVOKE_STARTED "))
        response = client.request(f"{ENTRY}/{namespace}/invoke", {"skill": "echo", "input": {"text": "slow"}})
        body = expect(response, status, **({"result": result} if result else {}))
        assert body["sessionId"], body
        java = [json.loads(line) for line in fixture.engine_log("MILESTONE_INVOKE_RESULT ")]
        assert len(java) == started + 1 and java[-1]["count"] == started + 1
        assert java[-1]["sessionId"] == body["sessionId"] and java[-1]["namespace"] == namespace
        assert java[-1]["status"] == status
        if timeout is not None:
            retained_trace(fixture, namespace, body["sessionId"])
            assert timeout - 0.25 <= response[2] <= timeout + 5, (timeout, response[2], body)
        else:
            assert response[2] >= 32, response
        emit("timeoutInvoke", namespace=namespace, status=status, elapsedSeconds=round(response[2], 3),
             sessionId=body["sessionId"], expectedTimeoutSeconds=timeout)

    def restart(expected_seconds):
        nonlocal engine_id
        old_cloud = fixture.pod(MANAGEMENT, "loomspan-cloud")["metadata"]["uid"]
        old_invoke = "loomspan-invoke-" + fixture.policy["publicNanoseconds"]
        fixture.stop_workload(ENGINE, "execution-engine")
        fixture.stop_workload(MANAGEMENT, "loomspan-cloud")
        fixture.deploy_product()
        fixture.wait_for_product()
        expected = wait_until(lambda: fixture.route(expected_seconds), f"{expected_seconds}s Invoke route")
        new_cloud = fixture.pod(MANAGEMENT, "loomspan-cloud")
        new_engine = fixture.snapshot()["instanceId"]
        assert new_cloud["metadata"]["uid"] != old_cloud and new_engine != engine_id
        engine_id = new_engine
        public_nanos = str(expected_seconds * 1_000_000_000)
        assert new_cloud["metadata"]["labels"]["loomspan.ai/invoke-budget-ns"] == public_nanos
        service_name = f"loomspan-invoke-{public_nanos}"
        ingress = json.loads(fixture.kube("-n", MANAGEMENT, "get", "ingressroute", "loomspan-cloud", "-o", "json"))
        configured, = [row for row in ingress["spec"]["routes"] if row["priority"] == 200]
        service, = configured["services"]
        assert service["name"] == service_name and service["port"] == 8080 and service["nativeLB"] is True
        new_service = json.loads(fixture.kube("-n", MANAGEMENT, "get", "service", service_name, "-o", "json"))
        previous = json.loads(fixture.kube("-n", MANAGEMENT, "get", "service", old_invoke, "-o", "json"))
        assert new_service["spec"]["selector"]["loomspan.ai/invoke-budget-ns"] == public_nanos
        assert previous["spec"]["clusterIP"] != new_service["spec"]["clusterIP"]
        slices = json.loads(fixture.kube("-n", MANAGEMENT, "get", "endpointslices", "-l",
                                        f"kubernetes.io/service-name={old_invoke}", "-o", "json"))
        assert not any(endpoint.get("conditions", {}).get("ready")
                       for endpoint_slice in slices["items"] for endpoint in (endpoint_slice.get("endpoints") or [])), slices
        fixture.kube("-n", MANAGEMENT, "delete", "service", old_invoke, "--timeout=30s")
        wait_until(lambda: client.request(ENTRY + "/u9-missing/requests/u9-missing")[0] == 404, "replacement Cloud API")
        emit("timeoutRollout", budgets=expected["respondingTimeouts"], policy=fixture.policy,
             cloudUid=new_cloud["metadata"]["uid"], instanceId=engine_id, priorInvokeServiceEmpty=True)

    emit("timeoutRollout", budgets=route["respondingTimeouts"], policy=fixture.policy, instanceId=engine_id)
    override("50s")
    publish(inherit, "inherited-first", "15s")
    publish(explicit, "override-first", "50s")
    invoke(inherit, 500, timeout=15)
    invoke(explicit, 200, "override-first/slow")
    fixture.write_mission_config(40, 90)
    time.sleep(2.5)  # Allow the production config poll before checking the retained startup policy.
    override("70s", status=400)
    route_after_edit = wait_until(fixture.route, "unchanged 90s Invoke route after file edit")
    assert route_after_edit["respondingTimeouts"] == route["respondingTimeouts"]
    publish(inherit, "inherited-after-edit", "15s")

    fixture.stage = "mission timeout increase through ingress"
    restart(120)
    publish(inherit, "inherited-increase", "40s")
    invoke(inherit, 200, "inherited-increase/slow")

    fixture.stage = "mission timeout decrease through ingress"
    fixture.write_mission_config(15, 25)
    restart(55)
    assert fixture.sql(f"SELECT mission_timeout_override_ns FROM cloud_applications WHERE namespace='{explicit}'") == "50000000000"
    publish(explicit, "override-capped", "25s")
    invoke(explicit, 500, timeout=25)


def retained_trace(fixture, namespace, session):
    assert re.fullmatch(r"[0-9A-Za-z-]+", namespace) and re.fullmatch(r"[0-9A-Za-z-]+", session)
    engine = "deploy/execution-engine"
    mount = f"{TRACE_ROOT}/{namespace}"
    path = wait_until(lambda: fixture.kube("-n", ENGINE, "exec", engine, "--", "find", mount, "-maxdepth", "1",
                                           "-type", "f", "-name", session + ".*.execution-trace.ndjson").strip(),
                      "finalized ONERROR trace")
    assert re.fullmatch(re.escape(mount) + "/" + re.escape(session) + r"\.[0-9A-Za-z-]+\.execution-trace\.ndjson", path), path
    events = fixture.kube("-n", ENGINE, "exec", engine, "--", "cat", path).splitlines()
    header, terminal = json.loads(events[0]), json.loads(events[-1])
    assert terminal["recordType"] == "TRACE_COMPLETED" and terminal["sessionId"] == session
    assert terminal["metadata"]["persistencePolicy"] == "ONERROR" and terminal["metadata"]["errored"]
    assert header["recordType"] == "TRACE_STARTED" and header["metadata"]["entryNamespace"] == namespace
    engine_digest = fixture.kube("-n", ENGINE, "exec", engine, "--", "sha256sum", path).split()[0]
    management_digest = fixture.kube("-n", MANAGEMENT, "exec", "deploy/loomspan-cloud", "--", "sha256sum", path).split()[0]
    assert engine_digest == management_digest
    return path, engine_digest


def walkthrough(fixture):
    fixture.stage = "trusted HTTPS and publication"
    route = wait_until(fixture.route, "active priority-200 Invoke route")
    emit("route", name=route["name"], priority=route["priority"], budgets=route["respondingTimeouts"])
    owner = fixture.mint("-email", "Owner@Example.com")
    nonowner = fixture.mint("-user", "nonowner")
    client = PublicClient(fixture, owner)
    assert fixture.sql("SELECT count(*) FROM cloud_applications") == "0"
    missing = wait_until(
        lambda: (response if (response := client.request(ENTRY + "/u9-missing/requests/u9-missing"))[0] == 404
                 and isinstance(response[1], dict) else None),
        "trusted ingress backend",
    )
    expect(missing, 404, message="Application not found.")
    created = expect(client.request(ENTRY, {"slug": "sales"}), 201, existing=False)
    namespace = created["namespace"]
    assert created["applicationId"] == namespace and re.fullmatch(r"u[0-9]+-sales", namespace)
    expect(client.request(ENTRY, {"slug": "sales"}), 200, existing=True, applicationId=namespace, namespace=namespace)
    prefix = f"{ENTRY}/{namespace}"
    invoke_path = prefix + "/invoke"
    call = lambda value, **kwargs: client.request(invoke_path, value, **kwargs)
    hello = {"skill": "echo", "input": {"text": "hello"}}
    offline = {"outcome": "rejected_before_execution", "reason": "no_eligible_engine"}
    started = lambda: fixture.engine_log("MILESTONE_INVOKE_STARTED ")
    assert started() == []
    expect(call(hello), 409, outcome="rejected_before_execution", reason="not_yet_published")
    denied = expect(call(hello, token=nonowner), 404)
    assert denied == expect(client.request(ENTRY + "/u9-missing/invoke", hello, token=nonowner), 404)
    assert started() == []
    data = pack(namespace)
    checksum = digest(data)
    staged = expect(client.request(prefix + "/staging", data, kind="application/zip"), 200)
    validation = staged["validation"]
    expected_skill = {"namespace": namespace, "localName": "echo"}
    report = validation["engineReport"]
    assert validation["status"] == "completed" and validation["missingVariables"] == []
    assert report["valid"] and len(report["skills"]) == 1 and not report["issues"]
    assert all(report["skills"][0][key] == value for key, value in expected_skill.items())
    revision = staged["stagedRevisionId"]
    retained = fixture.kube("-n", MANAGEMENT, "exec", "deploy/loomspan-cloud", "--", "sha256sum",
                            f"/var/lib/loomspan/packs/{namespace}/{checksum}.zip").split()[0]
    assert retained == checksum
    receipt = expect(client.request(prefix + "/publish", {"selectedRevisionId": revision}), 200, status="succeeded")
    request_id, version = receipt["requestId"], receipt["targetVersion"]
    assert receipt["confirmedAt"] and expect(client.request(prefix + "/requests/" + request_id), 200) == receipt
    durable = json.loads(fixture.sql(f"""
SELECT json_build_object('version', p.target_version, 'revision', p.revision_id, 'digest', p.digest, 'request', p.request_id,
                         'podUid', p.pod_uid, 'instanceId', p.instance_id, 'tracePolicy', a.trace_persistence)::text
FROM cloud_applications a JOIN cloud_publication_requests p ON p.namespace=a.namespace AND p.request_id=a.current_publication_request_id
WHERE a.namespace='{namespace}' AND p.status='succeeded'
"""))
    assert {key: durable[key] for key in ("version", "revision", "digest", "request", "tracePolicy")} == {
        "version": version, "revision": revision, "digest": checksum, "request": request_id, "tracePolicy": "ONERROR"}, durable
    assert fixture.pod(ENGINE, "execution-engine")["metadata"]["uid"] == durable["podUid"]
    instance = fixture.snapshot()
    observed = [row for row in instance["namespaces"] if row["namespace"] == namespace]
    assert len(observed) == 1 and observed[0]["publicationVersion"] == version and observed[0]["tracePersistencePolicy"] == "ONERROR"
    assert instance["instanceId"] == durable["instanceId"], (observed, durable)
    emit("publication", namespace=namespace, createStatuses=[201, 200], stageStatus=200, publishStatus=200,
         **durable, generation=observed[0]["generationId"], predispatch={"unpublished": 409, "inaccessible": 404, "javaCalls": 0})

    fixture.stage = "real Java Invoke"
    caller = {"issuer": "loomspan-cloud", "subject": "owner@example.com", "roles": []}
    evidence = lambda: [json.loads(line) for line in fixture.engine_log("MILESTONE_INVOKE_RESULT ")]

    def java_parity(response, count, status, **fields):
        body = expect(response, status, **fields)
        latest = evidence()
        assert len(latest) == count and started() == [str(n) for n in range(1, count + 1)], latest
        java = latest[-1]
        assert java["count"] == count and java["namespace"] == namespace and java["caller"] == caller and java["status"] == status, java
        assert body == {key: java[key] for key in ("sessionId", "result", "issues", "message") if key in java}, (body, java)
        assert (status == 400 and "sessionId" not in body and body["issues"]) or (
            status != 400 and isinstance(body.get("sessionId"), str) and body["sessionId"].strip()), body
        emit("invoke", call=count, status=status, elapsedSeconds=round(response[2], 3), sessionId=body.get("sessionId"),
             result=body.get("result"), validationIssues=len(body.get("issues", [])), caller=caller)
        return body

    java_parity(call(hello), 1, 200, result="staged/hello")
    fail = java_parity(call({"skill": "echo", "input": {"text": "fail"}}), 2, 500)
    java_parity(call({"skill": "echo", "input": {}}), 3, 400)
    fixture.sql(f"UPDATE cloud_applications SET requests_enabled=false WHERE namespace='{namespace}'")
    expect(call(hello), 503, outcome="rejected_before_execution", reason="requests_disabled")
    assert len(started()) == 3
    fixture.sql(f"UPDATE cloud_applications SET requests_enabled=true WHERE namespace='{namespace}'")
    delay = call({"skill": "echo", "input": {"text": "slow"}})
    java_parity(delay, 4, 200, result="staged/slow")
    assert 30 < delay[2] < 60

    fixture.stage = "ingress byte boundary"
    head = b'{"skill":"echo","input":{"text":"'
    tail = b'"}}'
    maximum = 20_971_520
    exact = head + b"x" * (maximum - len(head) - len(tail)) + tail
    excess = exact[:-len(tail)] + b"x" + tail
    assert (len(exact), len(excess)) == (maximum, maximum + 1)
    for count, chunked in [(5, False), (6, True)]:
        accepted = call(exact, chunked=chunked)
        java_parity(accepted, count, 200, result="staged/large")
        rejected = call(excess, chunked=chunked)
        expect(rejected, 413, outcome="rejected_before_execution", reason="body_too_large",
               message="The Invoke body exceeds 20,971,520 bytes. The skill did not start.")
        assert len(started()) == count
        emit("byteLimit", transfer="chunked" if chunked else "Content-Length", accepted=len(exact), rejected=len(excess),
             status=[200, 413], dispatched=[1, 0], elapsedSeconds=[round(accepted[2], 3), round(rejected[2], 3)])
    paced = call(exact, rate=300 << 10)
    java_parity(paced, 7, 200, result="staged/large")
    assert 60 < paced[2] < 90, paced[2]
    emit("pacedUpload", bytes=len(exact), bytesPerSecond=300 << 10, elapsedSeconds=round(paced[2], 3))

    fixture.stage = "lost real Java response"
    lost = call({"skill": "echo", "input": {"text": "lost-reply"}})
    expect(lost, 502, outcome="unknown", message="The skill may have run. Retrying could repeat side effects.")
    assert 74 < lost[2] < 90, lost[2]
    replies = evidence()
    assert len(replies) == len(started()) == 8 and replies[-1]["count"] == 8 and replies[-1]["status"] == 200
    assert replies[-1]["result"] == "staged/lost-reply" and replies[-1]["sessionId"], replies[-1]
    emit("lostResponse", status=502, elapsedSeconds=round(lost[2], 3), javaStatus=200,
         javaSessionId=replies[-1]["sessionId"], javaCalls=1)

    fixture.stage = "trace retention and verified replacement"
    path, checksum = retained_trace(fixture, namespace, fail["sessionId"])
    deployment = "deploy/execution-engine"
    fixture.kube("-n", ENGINE, "scale", deployment, "--replicas=0")
    wait_until(lambda: not fixture.kube("-n", ENGINE, "get", "pods",
                                       "-l", "app.kubernetes.io/name=execution-engine", "-o", "name").strip(),
               "old engine fully removed")
    expect(call(hello), 503, **offline)
    fixture.kube("-n", ENGINE, "rollout", "restart", deployment)
    fixture.kube("-n", ENGINE, "scale", deployment, "--replicas=1")
    fixture.kube("-n", ENGINE, "rollout", "status", deployment, "--timeout=120s")
    replacement = fixture.pod(ENGINE, "execution-engine")["metadata"]["uid"]
    assert replacement != durable["podUid"]
    after = fixture.kube("-n", ENGINE, "exec", deployment, "--", "sha256sum", path).split()[0]
    assert after == checksum
    expect(call(hello), 503, **offline)
    assert started() == [] and fixture.sql(
        f"SELECT current_publication_request_id FROM cloud_applications WHERE namespace='{namespace}'") == request_id
    emit("trace", sessionId=fail["sessionId"], path=path.removeprefix(TRACE_ROOT + "/"),
         sha256=checksum, terminal="TRACE_COMPLETED", oldUid=durable["podUid"], newUid=replacement,
         offlineStatus=503, newJavaCalls=0, mountedAt=[MANAGEMENT, ENGINE])

    fixture.stage = "active ingress routing evidence"
    query = fixture.kube("-n", "default", "logs", "deploy/phase1-traefik")
    access = [json.loads(line) for line in query.splitlines() if line.startswith("{")]
    calls = [entry for entry in access if entry.get("RequestPath") == invoke_path and entry.get("RequestMethod") == "POST"]
    assert len(calls) == 15, [(row.get("DownstreamStatus"), row.get("RouterName")) for row in calls]
    assert all(row.get("RouterName") == route["name"] for row in calls)
    assert [line["DownstreamStatus"] for line in calls] == [409, 404, 200, 500, 400, 503, 200, 200, 413, 200, 413, 200, 502, 503, 503]
    for line in calls:
        assert line["OriginStatus"] == line["DownstreamStatus"]
    emit("ingress", router=route["name"], requests=[
        {key: line[key] for key in ("RequestPath", "OriginStatus", "DownstreamStatus", "Duration")} for line in calls])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--engine-jar", required=True, type=Path)
    parser.add_argument("--crds", required=True, type=Path)
    parser.add_argument("--rbac", required=True, type=Path)
    parser.add_argument("--context", required=True)
    parser.add_argument("--openssl", required=True)
    parser.add_argument("--mission-timeout-rollout", action="store_true")
    args = parser.parse_args()
    if not __debug__:
        parser.error("run without Python optimization so all acceptance assertions execute")
    build = MODULE / "build"
    build.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="phase1-acceptance-", dir=build) as directory:
        fixture = Fixture(args, Path(directory))
        try:
            version, engine_context, cloud_context = fixture.preflight()
            fixture.build_images(engine_context, cloud_context)
            fixture.start_node()
            fixture.deploy(version)
            if args.mission_timeout_rollout:
                mission_timeout_rollout(fixture)
            else:
                walkthrough(fixture)
            emit("complete", scope=fixture.scope)
        except Exception:
            emit("failed", scope=fixture.scope, stage=fixture.stage)
            raise
        finally:
            fixture.cleanup()


if __name__ == "__main__":
    main()
