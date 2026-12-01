"""Run the production Cloud REST acceptance checks in a disposable Docker/K3s node."""

import argparse
import base64
from concurrent.futures import ThreadPoolExecutor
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
from typing import NamedTuple
from zipfile import ZIP_DEFLATED, ZipFile, ZipInfo

MODULE = Path(__file__).resolve().parents[3]
REPO = MODULE.parent
MANIFESTS = MODULE / "deploy/k3s/manifests"
SAMPLE = MODULE / "internal/cloudbackend/testdata/staging"
WORKED = REPO / ".framework-inputs/loomspan-variable-fixtures/worked"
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
        if getattr(self.args, "publication_recovery", False) or getattr(self.args, "phase_two_lifecycle", False):
            assert "MilestonePublicationEvidence.class" in names, "rebuild the pinned recovery test classes"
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
        worked_config = ""
        if self.args.phase_two_lifecycle:
            startup = engine_context / "milestone-worked.yaml"
            startup.write_text("loomspan: {executor-config: {milestone-host: {targets: {}}}}\n", encoding="ascii")
            worked_config = "COPY milestone-worked.yaml /app/milestone-worked.yaml"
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
{worked_config}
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
        self.write_mission_config(15 if self.args.mission_timeout_rollout or self.args.phase_two_lifecycle else 60, 60)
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
  supabase-publishable-key: sb_publishable_local_fixture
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
        mcp_budget = policy["public"] if int(policy["publicNanoseconds"]) > 210_000_000_000 else "210s"
        invoke_service = (MANIFESTS / "invoke-service.yaml").read_text(encoding="utf-8")
        ingress = (MANIFESTS / "ingress.yaml").read_text(encoding="utf-8")
        self.apply(invoke_service.replace("__PUBLIC_NANOS__", policy["publicNanoseconds"]))
        self.apply(ingress.replace("__HOSTNAME__", HOST).replace("__INGRESS_TLS__", "phase1-ingress")
                   .replace("__PUBLIC_BUDGET__", policy["public"])
                   .replace("__MCP_BUDGET__", mcp_budget)
                   .replace("__PUBLIC_NANOS__", policy["publicNanoseconds"]))
        backend = (MANIFESTS / "backend.yaml").read_text(encoding="utf-8")
        backend = (backend.replace("__IMAGE__", self.cloud_image).replace("__POSTGRES_SECRET__", "phase1-postgres")
                   .replace("__POSTGRES_KEY__", "password").replace("              __POSTGRES_CA_ITEM__\n", "")
                   .replace("__PUBLIC_ORIGIN__", f"https://{HOST}")
                   .replace("__PUBLIC_NANOS__", policy["publicNanoseconds"]).replace("__MISSION_DEFAULT__", policy["default"])
                   .replace("__MISSION_MAXIMUM__", policy["maximum"]))
        engine = (MANIFESTS / "engine.yaml").read_text(encoding="utf-8").replace("__ENGINE_IMAGE__", self.engine_image)
        cloud_deploy, service = self.decode_manifests(backend)
        engine_deploy, = self.decode_manifests(engine)
        c_spec = cloud_deploy["spec"]["template"]["spec"]
        c_spec["containers"][0]["imagePullPolicy"] = "Never"
        c_spec["containers"][0]["env"].append({"name": "SSL_CERT_FILE", "value": "/etc/loomspan/issuer/ca.pem"})
        c_spec["containers"][0]["volumeMounts"].append({"name": "issuer", "mountPath": "/etc/loomspan/issuer", "readOnly": True})
        c_spec["volumes"].append({"name": "issuer", "configMap": {"name": "phase1-issuer-ca"}})
        java = engine_deploy["spec"]["template"]["spec"]["containers"][0]
        java["imagePullPolicy"] = "Never"
        java["env"][0]["value"] = "k3s,milestone-fixture"
        java["env"].append({"name": "SPRING_MAIN_SOURCES",
                            "value": "ai.loomspan.cloud.engine.fixture.MilestoneExecutorConfiguration"})
        if self.args.publication_recovery or self.args.phase_two_lifecycle:
            java["env"].append({"name": "LOOMSPAN_MILESTONE_PUBLICATION_RECOVERY", "value": "true"})
        if self.args.phase_two_lifecycle:
            java["env"].append({"name": "LOOMSPAN_MILESTONE_PHASE_TWO_LIFECYCLE", "value": "true"})
            java["env"].append({"name": "SPRING_CONFIG_ADDITIONAL_LOCATION", "value": "file:/app/milestone-worked.yaml"})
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

    def publication_gate(self, operation, mode):
        marker = f"{operation} {mode} "

        def count():
            return sum(line.startswith(marker) for line in self.engine_log("MILESTONE_PUBLICATION_GATE "))

        before = count()
        self.kube("-n", ENGINE, "exec", "deploy/execution-engine", "--", "/bin/sh", "-ec",
                  f"printf %s {mode} > /tmp/loomspan-fixture-{operation}")
        return lambda: wait_until(lambda: count() == before + 1, f"Java {operation} {mode} boundary")

    def release_publication_gate(self, operation, decision="continue"):
        engine = "deploy/execution-engine"
        self.kube("-n", ENGINE, "exec", engine, "--", "/bin/sh", "-ec",
                  f"printf %s {decision} > /tmp/loomspan-fixture-{operation}.release")
        wait_until(lambda: not self.kube("-n", ENGINE, "exec", engine, "--", "/bin/sh", "-ec",
                   f"if test -e /tmp/loomspan-fixture-{operation}.claimed; then echo waiting; fi").strip(),
                   f"release of {operation} fixture gate")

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


class PublicResponse(NamedTuple):
    status: int
    body: dict | bytes
    elapsed: float
    headers: dict[str, str]


class PublicClient:
    def __init__(self, fixture, token):
        self.port = fixture.port
        self.trust = ssl.create_default_context(cafile=str(fixture.dir / "fixture-ca.pem"))
        self.token = token

    def request(self, path, body=None, *, method=None, token=None, kind="application/json", chunked=False,
                rate=None, disconnect_after=None):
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
            if disconnect_after is not None:
                disconnect_after()
                return None
            response = connection.getresponse()
            data = response.read()
            elapsed = time.monotonic() - start
            if response.getheader("Content-Type", "").split(";")[0] == "application/json":
                data = json.loads(data)
            return PublicResponse(response.status, data, elapsed, {key.lower(): value for key, value in response.getheaders()})
        finally:
            connection.close()


def pack(namespace, release="staged"):
    return publication_zip(namespace, [
        ("loomspan/execution.yaml", (SAMPLE / "execution.yaml").read_bytes()),
        ("loomspan/skills/echo-authored.yaml", (SAMPLE / "echo-authored.yaml").read_bytes().replace(
            b"release: staged", f"release: {release}".encode(), 1)),
    ])


def publication_zip(namespace, sources):
    stream = io.BytesIO()
    metadata = (SAMPLE / "SKILL.md").read_bytes().replace(b"APPLICATION_NAMESPACE", namespace.encode(), 1)
    with ZipFile(stream, mode="w", compression=ZIP_DEFLATED) as archive:
        for name, data in [("SKILL.md", metadata), *sources]:
            archive.writestr(ZipInfo(f"{namespace}/{name}"), data, compress_type=ZIP_DEFLATED)
    return stream.getvalue()


def expect(response, want_status, **fields):
    actual, body = response.status, response.body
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


class LifecycleApplication:
    def __init__(self, client, fixture, slug):
        self.client = client
        self.fixture = fixture
        self.namespace = expect(client.request(ENTRY, {"slug": slug}), 201)["namespace"]
        assert re.fullmatch(r"u[0-9]+-" + re.escape(slug), self.namespace)
        self.prefix = f"{ENTRY}/{self.namespace}"

    def request(self, suffix, body=None, **kwargs):
        return self.client.request(self.prefix + suffix, body, **kwargs)

    def set(self, suffix, payload, status=204):
        response = self.request(suffix, payload, method="PUT")
        assert response.status == status, response

    def status(self, **fields):
        return expect(self.request("/status"), 200, applicationId=self.namespace, **fields)

    def await_serving(self):
        def serving():
            response = self.request("/status")
            if response.status == 200 and response.body["servingStatus"] == "serving":
                return response.body
            return None

        return wait_until(serving, "signed serving status of " + self.namespace)

    def stage(self, data):
        def validated():
            report = expect(self.request("/staging", data, kind="application/zip"), 200)
            return report if report["validation"]["status"] == "completed" else None

        return wait_until(validated, "authenticated Stage validation")

    def publish(self, revision):
        return expect(self.request("/publish", {"selectedRevisionId": revision}), 200,
                      operation="publish", status="succeeded")

    def restart(self, version):
        return expect(self.request("/restart", method="POST"), 200,
                      operation="restart", status="succeeded", targetVersion=version)

    def invoke(self, skill, payload):
        return self.request("/invoke", {"skill": skill, "input": payload})

    def generation(self, version, timeout=None):
        def observed():
            snapshot = self.fixture.snapshot()
            for row in snapshot["namespaces"]:
                if (row["namespace"] == self.namespace and row["publicationVersion"] == version
                        and (timeout is None or row["missionTimeout"] == timeout)):
                    return snapshot["instanceId"], row["generationId"]
            return None

        return wait_until(observed, "authenticated generation of " + self.namespace)

    def durable_version(self):
        return self.fixture.sql(f"""SELECT p.target_version FROM cloud_applications a
            JOIN cloud_publication_requests p
            ON p.namespace=a.namespace AND p.request_id=a.current_publication_request_id
            WHERE a.namespace='{self.namespace}'""")


def lifecycle_timeout(fixture, inherit, explicit):
    fixture.stage = "two Java namespaces with independent timeouts"
    route = wait_until(fixture.route, "90s Invoke route")
    explicit.set("/settings/mission-timeout", {"override": "50s"})
    versions = []
    for app, release, duration in [(inherit, "inherited", "15s"), (explicit, "explicit", "50s")]:
        staged = app.stage(pack(app.namespace, release))
        assert staged["validation"]["engineReport"]["valid"], staged
        version = app.publish(staged["stagedRevisionId"])["targetVersion"]
        versions.append(version)
        app.generation(version, duration)
        app.await_serving()
    inherited_version, explicit_version = versions
    old_generation = explicit.generation(explicit_version, "50s")
    assert inherit.generation(inherited_version, "15s")[0] == old_generation[0]

    def prove_slow(app, response, seconds, expected=None):
        status = 200 if expected is not None else 500
        result = expect(response, status, **({"result": expected} if expected is not None else {}))
        session = result["sessionId"]
        java, = [line for line in map(json.loads, fixture.engine_log("MILESTONE_INVOKE_RESULT "))
                 if line.get("sessionId") == session]
        assert java["namespace"] == app.namespace and java["status"] == status, java
        assert seconds - 0.5 <= response.elapsed <= seconds + 5, response
        if expected is None:
            retained_trace(fixture, app.namespace, session)
        emit("lifecycleSlowInvoke", namespace=app.namespace, status=status, sessionId=session,
             elapsedSeconds=round(response.elapsed, 3), expectedSeconds=seconds)

    def slow(app):
        return app.invoke("echo", {"text": "slow"})

    prove_slow(inherit, slow(inherit), 15)
    prove_slow(explicit, slow(explicit), 33, "explicit/slow")
    fixture.stage = "in-flight timeout change and disabled admission"
    with ThreadPoolExecutor(max_workers=1) as calls:
        marker = "MILESTONE_EXECUTOR_STARTED slow"
        count = len(fixture.engine_log(marker))
        admitted = calls.submit(slow, explicit)
        wait_until(lambda: len(fixture.engine_log(marker)) == count + 1, "fresh 33s invocation admission")
        explicit.set("/settings/mission-timeout", {"override": None})
        assert explicit.status()["missionTimeout"] == {
            "override": None, "maximum": "60s", "effective": "15s", "aboveMaximum": False, "active": "50s"}
        for _ in range(2):
            explicit.set("/settings/requests", {"requestsEnabled": False})
        explicit.status(requestsEnabled=False, servingStatus="requests_disabled")
        call_count = len(fixture.engine_log("MILESTONE_INVOKE_STARTED "))
        denied = explicit.invoke("echo", {"text": "disabled"})
        expect(denied, 503, reason="requests_disabled")
        assert "retry-after" not in denied.headers
        assert len(fixture.engine_log("MILESTONE_INVOKE_STARTED ")) == call_count
        restarted = explicit.restart(explicit_version)
        new_generation = explicit.generation(explicit_version, "15s")
        assert new_generation[0] == old_generation[0] and new_generation[1] != old_generation[1]
        assert explicit.status(requestsEnabled=False)["missionTimeout"]["active"] == "15s"
        assert not admitted.done(), "Restart must finish before the captured invocation"
        explicit.set("/settings/requests", {"requestsEnabled": True})
        explicit.status(requestsEnabled=True, servingStatus="serving")
        prove_slow(explicit, admitted.result(timeout=45), 33, "explicit/slow")
    prove_slow(explicit, slow(explicit), 15)
    emit("lifecycleTimeoutCutover", namespace=explicit.namespace, jvm=new_generation[0],
         version=explicit_version, oldGeneration=old_generation[1], generation=new_generation[1],
         request=restarted["requestId"], disabledCallStatus=denied.status)

    fixture.stage = "installation decrease and automatic restore of the same versions"
    explicit.set("/settings/mission-timeout", {"override": "50s"})
    explicit.set("/settings/mission-timeout", {"override": "61s"}, status=400)
    assert explicit.status()["missionTimeout"]["override"] == "50s"
    before = [app.status() for app in (inherit, explicit)]
    old_cloud = fixture.pod(MANAGEMENT, "loomspan-cloud")["metadata"]["uid"]
    fixture.write_mission_config(15, 25)
    fixture.stop_workload(ENGINE, "execution-engine")
    fixture.stop_workload(MANAGEMENT, "loomspan-cloud")
    fixture.deploy_product()
    fixture.wait_for_product()
    lower_route = wait_until(lambda: fixture.route(55), "55s Invoke route")
    new_cloud = fixture.pod(MANAGEMENT, "loomspan-cloud")["metadata"]["uid"]
    assert new_cloud != old_cloud
    for app, version, previous, duration in zip((inherit, explicit), versions, before, ("15s", "25s")):
        restored = app.generation(version, duration)
        assert restored[0] != old_generation[0] and app.durable_version() == version
        status = app.await_serving()
        assert status["restoreFailure"] is None
        assert status["latestOperation"] == previous["latestOperation"]
        assert status["lastConfirmation"] == previous["lastConfirmation"]
    assert fixture.engine_log("MILESTONE_PUBLICATION_CALL ").count("publish") == 2
    assert explicit.status()["missionTimeout"] == {
        "override": "50s", "maximum": "25s", "effective": "25s", "aboveMaximum": True, "active": "25s"}
    prove_slow(explicit, slow(explicit), 25)
    for saved in ("20s", None):
        explicit.set("/settings/mission-timeout", {"override": saved})
        assert explicit.status()["missionTimeout"] == {
            "override": saved, "maximum": "25s", "effective": saved or "15s",
            "aboveMaximum": False, "active": "25s"}
    emit("lifecycleInstallationRestore", initialBudgets=route["respondingTimeouts"],
         reducedBudgets=lower_route["respondingTimeouts"], originalOverride="50s", active="25s",
         versions=versions, cloudUid=new_cloud, jvm=restored[0])
    return restarted


def lifecycle_reviewed_publish(fixture, app):
    fixture.stage = "reviewed Publish after lost caller response"
    reviewed_pack = pack(app.namespace, "reviewed-a")
    newer_pack = pack(app.namespace, "staged-b")
    reviewed = app.stage(reviewed_pack)
    newer = app.stage(newer_pack)
    a, b = (item["stagedRevisionId"] for item in (reviewed, newer))
    prior = app.status()["latestOperation"]
    warning = expect(app.request("/publish", {"selectedRevisionId": a}), 409,
                     code="stale_selection", selectedRevisionId=a, currentStagedRevisionId=b)
    assert "requestId" not in warning and "targetVersion" not in warning
    expect(app.request("/latest-operation"), 200, latestOperation=prior)
    gated = fixture.publication_gate("publish", "before")
    assert app.request("/publish", {"selectedRevisionId": a, "currentStagedRevisionId": b},
                       disconnect_after=gated) is None
    fixture.release_publication_gate("publish")

    def completed():
        candidate = app.status()["latestOperation"]
        return candidate if candidate != prior and candidate["status"] == "succeeded" else None

    receipt = wait_until(completed, "lost caller receipt visible through status")
    request, version = receipt["requestId"], receipt["targetVersion"]
    expect(app.request("/latest-operation"), 200, latestOperation=receipt)
    assert expect(app.request("/requests/" + request), 200, operation="publish") == receipt
    active = app.generation(version)
    assert app.durable_version() == version
    app.await_serving()
    expect(app.invoke("echo", {"text": "probe"}), 200, result="reviewed-a/probe")
    current, = [row for row in expect(app.request("/packs"), 200)["staged"] if row["current"]]
    assert current["stagedRevisionId"] == b
    emit("lifecycleLostCaller", originalReceipt=request, latest=request, current=version, served=version,
         instanceId=active[0], selectedRevision=a, retainedStagedRevision=b)

    fixture.stage = "same-JVM Restart after its Java reply is lost"
    call_count = fixture.engine_log("MILESTONE_PUBLICATION_CALL ").count("publish")
    gated = fixture.publication_gate("publish", "after")
    with ThreadPoolExecutor(max_workers=1) as calls:
        future = calls.submit(app.request, "/restart", method="POST")
        try:
            gated()

            def advanced():
                observed = app.generation(version)
                return observed if observed[1] != active[1] else None

            replacement = wait_until(advanced, "same-version generation change before Java reply")
            response = future.result(timeout=45)
            restarted = expect(response, 200, operation="restart", status="succeeded", targetVersion=version)
        finally:
            fixture.release_publication_gate("publish")
    # The gate stayed closed until Go's exchange deadline and observation delivered the public receipt.
    assert response.elapsed >= 29.5 and replacement[0] == active[0], response
    assert fixture.engine_log("MILESTONE_PUBLICATION_CALL ").count("publish") == call_count + 1
    assert expect(app.request("/requests/" + restarted["requestId"]), 200) == restarted
    expect(app.request("/latest-operation"), 200, latestOperation=restarted)
    assert app.durable_version() == version
    emit("lifecycleLostJavaReply", originalReceipt=restarted["requestId"], latest=restarted["requestId"],
         current=version, served=version, instanceId=replacement[0], elapsedSeconds=round(response.elapsed, 3))
    return reviewed, reviewed_pack, newer, newer_pack, receipt, restarted


def lifecycle_worked_values(fixture, apps):
    fixture.stage = "worked provider and executor generations"
    corpus = json.loads((WORKED / "expected.json").read_bytes())
    assert len(corpus["names"]) == 4 and len(corpus["occurrences"]) == 6
    settings = [
        {"provider.key": "fixture-key-west", "app.region": "west",
         "records.url": "https://west.records.example.test", "records.lookup-path": "/west/{recordId}"},
        {"provider.key": "fixture-key-east", "app.region": "east",
         "records.url": "https://east.records.example.test", "records.lookup-path": "/east/{recordId}"},
    ]

    provider_marker = "MILESTONE_WORKED_PROVIDER "

    def check(app, receipt, values, provider_offset=0):
        version = receipt["targetVersion"]
        jvm, generation = app.generation(version)
        expected_provider = " ".join((app.namespace, generation, version, "PRIVATE", "OPENAI",
                                      values["app.region"], digest(values["provider.key"].encode())))

        def current_provider_matches():
            samples = fixture.engine_log(provider_marker)[provider_offset:]
            latest = next((line for line in reversed(samples) if line.partition(" ")[0] == app.namespace), None)
            return latest == expected_provider

        wait_until(current_provider_matches, "prepared real Java OpenAI connection for " + app.namespace)
        expected_result = "|".join(("GET", values["records.url"], values["app.region"], values["app.region"],
                                    "application/json", values["records.lookup-path"]))
        app.await_serving()
        expect(app.invoke("read-record", {}), 200, result=expected_result)
        assert app.durable_version() == version
        emit("lifecycleWorkedGeneration", namespace=app.namespace, version=version, generation=generation,
             instanceId=jvm, expectedProviderMatched=True, expectedExecutorMatched=True)
        return generation, expected_result

    receipts, revisions, initial_provider_offset = [], [], 0
    for app, values in zip(apps, settings):
        execution = (WORKED / "loomspan/execution.yaml").read_bytes()
        skill = (WORKED / "loomspan/skills/read-record.yaml").read_bytes()
        # Qualify the executor just as the real Java corpus integration does.
        assert execution.count(b"    sales:") == 1 and skill.count(b"\nexecutor: http\n") == 1
        authored = publication_zip(app.namespace, [
            ("loomspan/execution.yaml", execution.replace(b"    sales:", f"    {app.namespace}:".encode(), 1)),
            ("loomspan/skills/read-record.yaml", skill.replace(b"\nexecutor: http\n", b"\nexecutor: milestone-host:http\n", 1)),
        ])
        stage = app.stage(authored)
        report = stage["validation"]
        expected_occurrences = [{**entry, "path": entry["path"].replace(
            "executor-config.sales.", f"executor-config.{app.namespace}.")} for entry in corpus["occurrences"]]
        assert report["missingVariables"] == expected_occurrences
        assert list(dict.fromkeys(item["name"] for item in report["missingVariables"])) == corpus["names"]
        for name, value in values.items():
            app.set("/variables", {"name": name, "value": value})
        revisions.append(stage["stagedRevisionId"])
        if receipts:
            check(apps[0], receipts[0], settings[0])
            initial_provider_offset = len(fixture.engine_log(provider_marker))
        receipts.append(app.publish(revisions[-1]))
    previous = [check(app, receipt, values, initial_provider_offset) for app, receipt, values in zip(apps, receipts, settings)]
    first, second = apps
    first_version = receipts[0]["targetVersion"]
    marker = "MILESTONE_WORKED_EXECUTOR_STARTED"
    count = len(fixture.engine_log(marker))
    with ThreadPoolExecutor(max_workers=1) as calls:
        original = calls.submit(first.invoke, "read-record", {"wait": True})
        try:
            wait_until(lambda: len(fixture.engine_log(marker)) == count + 1, "worked executor captured its configuration")
            restart_provider_offset = len(fixture.engine_log(provider_marker))
            settings[0]["app.region"] = "north"
            first.set("/variables", {"name": "app.region", "value": "north"})
            receipts[0] = first.restart(first_version)
            assert not original.done(), "the worked call must still hold its original generation"
        finally:
            fixture.kube("-n", ENGINE, "exec", "deploy/execution-engine", "--", "/bin/sh", "-ec",
                         "touch /tmp/loomspan-fixture-worked.release")
        expect(original.result(timeout=16), 200, result=previous[0][1])
    assert check(first, receipts[0], settings[0], restart_provider_offset)[0] != previous[0][0]
    assert check(second, receipts[1], settings[1], restart_provider_offset)[0] == previous[1][0]
    return receipts, revisions, settings, check


def lifecycle_offline_history(fixture, app, peer, reviewed_evidence, timeout_restart, worked_restart, worked_revision):
    fixture.stage = "offline authenticated pack and operations history"
    reviewed, reviewed_pack, newer, newer_pack, publish, restart = reviewed_evidence
    for selector, key, data in [
        ("publicationVersion", publish["targetVersion"], reviewed_pack),
        ("stagedRevisionId", newer["stagedRevisionId"], newer_pack),
    ]:
        path = f"/packs/download?{selector}={key}"
        response = app.request(path)
        assert response.status == 200 and response.body == data
        assert response.headers["content-type"] == "application/zip"
        assert response.headers["x-content-sha256"] == digest(data)
        expect(app.request(path, token=peer), 404)
        emit("lifecycleOfflineZip", selector=selector, id=key, sha256=digest(data), bytes=len(data))
    history = expect(app.request("/packs?includeValidation=true"), 200)
    staged_current, = [row for row in history["staged"] if row["current"]]
    published_current, = [row for row in history["published"] if row["current"]]
    assert staged_current["stagedRevisionId"] == worked_revision
    assert published_current["publicationVersion"] == worked_restart["targetVersion"]
    by_revision = {row["stagedRevisionId"]: row for row in history["staged"]}
    for original in (reviewed, newer):
        row = by_revision[original["stagedRevisionId"]]
        assert row["stagedBy"] == "owner@example.com" and row["stagedAt"]
        assert row["validation"] == original["validation"]
    published, = [row for row in history["published"] if row["publicationVersion"] == publish["targetVersion"]]
    assert published == {"publicationVersion": publish["targetVersion"], "publishedBy": "owner@example.com",
                         "firstConfirmedAt": publish["confirmedAt"], "current": False}

    route = "/operations-log"
    entries = expect(app.request(route), 200)["entries"]
    expect(app.request(route, token=peer), 404)
    assert all(entry["actor"] == "owner@example.com" and entry["at"] for entry in entries)
    base_fields = {"actor", "at", "action"}
    assert [entry["action"] for entry in entries if entry["action"].startswith("requests_")] == [
        "requests_disabled", "requests_enabled"]
    for receipt in (timeout_restart, publish, restart, worked_restart):
        matching = [entry for entry in entries if entry.get("requestId") == receipt["requestId"]]
        assert [entry["event"] for entry in matching] == ["accepted", "outcome"], matching
        for entry in matching:
            fields = base_fields | {"requestId", "targetVersion", "event"}
            assert entry["action"] == receipt["operation"] and entry["targetVersion"] == receipt["targetVersion"]
            if entry["event"] == "outcome":
                fields.add("status")
                assert entry["status"] == "succeeded"
            assert set(entry) == fields, entry
    pushes = [entry for entry in entries if entry["action"] == "push"]
    assert all(set(entry) == base_fields | {"stagedRevisionId"} for entry in pushes)
    assert all(sum(entry["stagedRevisionId"] == item["stagedRevisionId"] for entry in pushes) == 1
               for item in (reviewed, newer))
    variable_entries = [entry for entry in entries if entry["action"].startswith("variable_")]
    assert all(set(entry) == base_fields | {"name"} for entry in variable_entries)
    for action, name in [("variable_set", "provider.key"), ("variable_replace", "app.region"),
                         ("variable_remove", "fixture-unused")]:
        assert any(entry["action"] == action and entry["name"] == name for entry in variable_entries)
    emit("lifecycleOfflineLog", namespace=app.namespace, entries=len(entries), requestsToggles=2)
    return entries


def phase_two_lifecycle(fixture):
    client = PublicClient(fixture, fixture.mint("-email", "Owner@Example.com"))
    peer = fixture.mint("-email", "Other@Example.com")
    wait_until(lambda: client.request(ENTRY + "/u9-missing/status").status == 404, "public Cloud API")
    inherit = LifecycleApplication(client, fixture, "inherit")
    explicit = LifecycleApplication(client, fixture, "override")
    timeout_restart = lifecycle_timeout(fixture, inherit, explicit)
    reviewed = lifecycle_reviewed_publish(fixture, explicit)
    apps = (explicit, inherit)
    receipts, revisions, settings, check = lifecycle_worked_values(fixture, apps)
    explicit.set("/variables", {"name": "fixture-unused", "value": "fixture-temporary"})
    response = explicit.request("/variables?name=fixture-unused", method="DELETE")
    assert response.status == 204, response
    prior_jvm = fixture.snapshot()["instanceId"]
    prior_status = [app.status() for app in apps]
    fixture.stop_workload(ENGINE, "execution-engine")

    def offline():
        status = explicit.status()
        return status if status["servingStatus"] == "temporarily_unavailable" else None

    offline_status = wait_until(offline, "signed temporarily unavailable status")
    assert offline_status["missionTimeout"]["active"] is None and offline_status["tracePersistencePolicy"]["active"] is None
    entries = lifecycle_offline_history(fixture, explicit, peer, reviewed, timeout_restart, receipts[0], revisions[0])
    fixture.stage = "worked values automatically restored on replacement JVM"
    fixture.kube("-n", ENGINE, "scale", "deploy/execution-engine", "--replicas=1")
    fixture.kube("-n", ENGINE, "rollout", "status", "deploy/execution-engine", "--timeout=120s")
    for app, receipt in zip(apps, receipts):
        assert app.generation(receipt["targetVersion"])[0] != prior_jvm
    # The second restore samples both loaded namespaces after the first sampled one.
    wait_until(lambda: len(fixture.engine_log("MILESTONE_WORKED_PROVIDER ")) >= 3,
               "combined provider samples after both restores")
    for app, receipt, values, expected in zip(apps, receipts, settings, prior_status):
        check(app, receipt, values)
        active = app.status(servingStatus="serving")
        assert active["latestOperation"] == expected["latestOperation"]
        assert active["lastConfirmation"] == expected["lastConfirmation"]
    assert fixture.engine_log("MILESTONE_PUBLICATION_CALL ").count("publish") == 2
    expect(explicit.request("/operations-log"), 200, entries=entries)
    emit("lifecycleWorkedRestore", jvm=fixture.snapshot()["instanceId"],
         priorJvm=prior_jvm, versions=[receipt["targetVersion"] for receipt in receipts])


def publication_recovery(fixture):
    """Exercise the deployed receipt and JVM recovery boundaries."""
    fixture.stage = "recovery setup"
    client = PublicClient(fixture, fixture.mint("-email", "Owner@Example.com"))
    namespace = expect(client.request(ENTRY, {"slug": "sales"}), 201)["namespace"]
    assert re.fullmatch(r"u[0-9]+-sales", namespace)
    prefix = f"{ENTRY}/{namespace}"
    engine = "deploy/execution-engine"
    cloud = "deploy/loomspan-cloud"

    def stage(release):
        data = pack(namespace, release)

        def validated():
            staged = expect(client.request(prefix + "/staging", data, kind="application/zip"), 200)
            if staged["validation"]["status"] == "completed":
                return staged["stagedRevisionId"]
            return None

        return wait_until(validated, "authenticated engine validation of the staged revision")

    def publish(revision):
        return client.request(prefix + "/publish", {"selectedRevisionId": revision})

    def post_restart():
        return client.request(prefix + "/restart", method="POST")

    def engine_publishes():
        return fixture.engine_log("MILESTONE_PUBLICATION_CALL ").count("publish")

    def receipt(request, status, **fields):
        def read():
            response = client.request(prefix + "/requests/" + request)
            if response[0] == 200 and response[1]["status"] == status:
                return expect(response, 200, requestId=request, status=status, **fields)
            return None
        return wait_until(read, f"receipt {status}")

    def row(request=None):
        if request is not None:
            assert re.fullmatch(r"[A-Z0-9]+", request)
        where = "" if request is None else f" AND p.request_id='{request}'"
        return json.loads(fixture.sql(f"""SELECT json_build_object('id',p.request_id,'operation',p.operation,
          'order',p.acceptance_order,'target',p.target_version,'status',p.status,'failure',p.failure_status,
          'pod',p.pod_uid,'jvm',p.instance_id,'container',p.engine_container_id,'exited',p.original_jvm_exited_at,
          'current',origin.target_version)::text
          FROM cloud_publication_requests p JOIN cloud_applications a ON a.namespace=p.namespace
          LEFT JOIN cloud_publication_requests origin ON origin.namespace=a.namespace AND origin.request_id=a.current_publication_request_id
          WHERE p.namespace='{namespace}'{where} ORDER BY p.acceptance_order DESC LIMIT 1"""))

    def after(previous, *, dispatched):
        def discover():
            latest = row()
            return latest if latest["order"] > previous and bool(latest["jvm"]) is dispatched else None
        return wait_until(discover, "accepted receipt and dispatch evidence")

    def active_version(expected):
        def observed():
            snapshot = fixture.snapshot()
            for item in snapshot["namespaces"]:
                if item["namespace"] == namespace and item["publicationVersion"] == expected:
                    return snapshot["instanceId"], item["generationId"]
            return None
        return wait_until(observed, f"authenticated version {expected}")

    def run_echo(release):
        def invoke():
            response = client.request(prefix + "/invoke", {"skill": "echo", "input": {"text": "probe"}})
            if response[0] == 503:
                return None
            return expect(response, 200, result=f"{release}/probe")
        return wait_until(invoke, "signed invocation of restored generation")

    gate = fixture.publication_gate
    release = fixture.release_publication_gate

    def kill_main(scope, pod):
        status = pod["status"]["containerStatuses"][0]
        identity = status["containerID"].removeprefix("containerd://")
        assert re.fullmatch(r"[a-f0-9]{64}", identity)
        details = json.loads(fixture.docker("exec", fixture.scope, "crictl", "inspect", identity))
        assert details["status"]["id"] == identity
        assert details["status"]["labels"]["io.kubernetes.pod.namespace"] == scope
        assert details["status"]["labels"]["io.kubernetes.pod.uid"] == pod["metadata"]["uid"]
        pid = details["info"]["pid"]
        assert isinstance(pid, int) and pid > 1
        fixture.docker("exec", fixture.scope, "kill", "-KILL", str(pid))

    def crash_go(*, replace_pod=False):
        pod = fixture.pod(MANAGEMENT, "loomspan-cloud")
        uid = pod["metadata"]["uid"]
        status = pod["status"]["containerStatuses"][0]
        count = status["restartCount"]
        kill_main(MANAGEMENT, pod)
        if replace_pod:
            original = status["containerID"].removeprefix("containerd://")
            def exited():
                detail = json.loads(fixture.docker("exec", fixture.scope, "crictl", "inspect", original))
                return detail["status"]["state"] == "CONTAINER_EXITED"
            wait_until(exited, "Go PID exit before Pod deletion")
            fixture.kube("-n", MANAGEMENT, "delete", "pod", pod["metadata"]["name"], "--timeout=60s")
            def replaced():
                current = fixture.pod(MANAGEMENT, "loomspan-cloud")
                return current["metadata"]["uid"] != uid and current["status"]["containerStatuses"][0]["ready"]
            wait_until(replaced, "ready replacement Go Pod")
            return
        def restarted():
            current = fixture.pod(MANAGEMENT, "loomspan-cloud")
            status = current["status"]["containerStatuses"][0]
            return current["metadata"]["uid"] == uid and status["restartCount"] > count and status["ready"]
        wait_until(restarted, "same-Pod Go process interruption and restart")

    def interrupted(future):
        try:
            result = future.result(timeout=20)
        except (OSError, http.client.HTTPException):
            return
        assert result[0] in (502, 503, 504), result

    p = expect(publish(stage("prior")), 200, status="succeeded")
    prior = p["targetVersion"]
    run_echo("prior")
    with ThreadPoolExecutor(max_workers=2) as executor:
        fixture.stage = "Go interruption before dispatch evidence"
        revision = stage("pre-marker")
        gate_wait = gate("validate", "before")
        future = executor.submit(publish, revision)
        gate_wait()
        before = after(row(p["requestId"])["order"], dispatched=False)
        crash_go()
        release("validate")
        interrupted(future)
        receipt(before["id"], "failed", operation="publish", targetVersion=before["target"],
                message="Interrupted before dispatch")
        latest = row()
        assert (latest["id"], latest["status"], latest["failure"], latest["current"]) == (
            before["id"], "failed", 503, prior)
        active_version(prior)
        run_echo("prior")
        emit("recoveryBoundary", point="beforeMarker", request=before["id"], target=before["target"],
             latest=latest["id"], current=latest["current"], served=prior)

        fixture.stage = "Go interruption after dispatch evidence before Java applies"
        revision = stage("marked")
        calls = engine_publishes()
        gate_wait = gate("publish", "before")
        future = executor.submit(publish, revision)
        gate_wait()
        marked = after(before["order"], dispatched=True)
        assert marked["pod"] and marked["container"] and marked["status"] == "pending"
        active_version(prior)
        start = time.monotonic()
        crash_go()
        interrupted(future)
        receipt(marked["id"], "unconfirmed", operation="publish", targetVersion=marked["target"])
        newer = expect(publish(stage("newer")), 200, status="succeeded")
        assert time.monotonic() - start < 60
        assert engine_publishes() == calls + 2
        assert row(marked["id"])["exited"] is None and row()["id"] == newer["requestId"]
        release("publish")
        late = receipt(marked["id"], "succeeded")
        run_echo("marked")
        current = newer["targetVersion"]
        assert row()["current"] == current and active_version(marked["target"]) and engine_publishes() == calls + 2
        emit("recoveryBoundary", point="afterMarker", request=marked["id"], target=marked["target"],
             latest=newer["requestId"], current=current, served=late["targetVersion"])

        fixture.stage = "Go interruption after Java applies while a successor is queued"
        revision = stage("applied")
        gate_wait = gate("publish", "after")
        future = executor.submit(publish, revision)
        gate_wait()
        applied = after(row(newer["requestId"])["order"], dispatched=True)
        assert applied["status"] == "pending" and active_version(applied["target"])
        queued_revision = stage("queued")
        queued_future = executor.submit(publish, queued_revision)
        queued = after(applied["order"], dispatched=False)
        crash_go()
        release("publish")
        interrupted(future)
        interrupted(queued_future)
        receipt(applied["id"], "succeeded")
        receipt(queued["id"], "failed", operation="publish", targetVersion=queued["target"],
                message="Interrupted before dispatch")
        assert row(queued["id"])["failure"] == 503 and row()["current"] == current
        active_version(current)
        run_echo("newer")
        emit("recoveryBoundary", point="afterApplyWithQueuedSuccessor", request=applied["id"],
             target=applied["target"], latest=queued["id"], current=current, served=current)

        fixture.stage = "Go restarts during the confirmation hold and a newer candidate fails"
        late_revision = stage("late")
        calls = engine_publishes()
        gate_wait = gate("publish", "before")
        future = executor.submit(publish, late_revision)
        gate_wait()
        delayed = after(queued["order"], dispatched=True)
        wait_until(lambda: row(delayed["id"])["status"] == "unconfirmed", "durable original confirmation hold")
        held = time.monotonic()
        crash_go(replace_pod=True)
        interrupted(future)
        receipt(delayed["id"], "unconfirmed", operation="publish", targetVersion=delayed["target"])
        rejected = expect(publish(stage("{$var: missing}")), 422, status="failed")
        assert time.monotonic() - held < 60 and row()["current"] == current
        release("publish")
        receipt(delayed["id"], "succeeded")
        run_echo("late")
        assert row()["id"] == rejected["requestId"] and row()["current"] == current and engine_publishes() == calls + 1
        emit("recoveryBoundary", point="oldHoldNewerFailure", request=delayed["id"], target=delayed["target"],
             latest=rejected["requestId"], latestStatus="failed", current=current, served=delayed["target"])

        fixture.stage = "JVM replacement preserves later failure and restores durable current"
        old_jvm, _ = active_version(delayed["target"])
        fixture.stop_workload(ENGINE, "execution-engine")
        fixture.kube("-n", ENGINE, "scale", engine, "--replicas=1")
        fixture.kube("-n", ENGINE, "rollout", "status", engine, "--timeout=120s")
        replacement_jvm, _ = active_version(current)
        assert replacement_jvm != old_jvm
        run_echo("newer")
        receipt(delayed["id"], "succeeded", targetVersion=delayed["target"])
        receipt(rejected["requestId"], "failed", targetVersion=rejected["targetVersion"])
        assert row()["id"] == rejected["requestId"] and row()["current"] == current and engine_publishes() == 1
        emit("recoveryBoundary", point="replacementAfterNewerFailure", request=delayed["id"], target=delayed["target"],
             latest=rejected["requestId"], latestStatus="failed", current=current, served=current, replacementJvm=replacement_jvm)

        for operation in ("publish", "restart"):
            fixture.stage = f"original JVM exits before {operation} is confirmed"
            previous = row()["order"]
            revision = stage("original-exit") if operation == "publish" else None
            gate_wait = gate("publish", "before")
            if operation == "publish":
                future = executor.submit(publish, revision)
            else:
                future = executor.submit(post_restart)
            gate_wait()
            original = after(previous, dispatched=True)
            assert original["operation"] == operation and original["container"]
            assert (original["target"] == current) is (operation == "restart")
            engine_before = fixture.pod(ENGINE, "execution-engine")
            assert engine_before["metadata"]["uid"] == original["pod"]
            kill_main(ENGINE, engine_before)

            def replacement():
                pod = fixture.pod(ENGINE, "execution-engine")
                status = pod["status"]["containerStatuses"][0]
                return (pod["metadata"]["uid"] == original["pod"] and status["ready"] and
                        status.get("lastState", {}).get("terminated", {}).get("containerID") == original["container"])

            wait_until(replacement, "exact original Java container termination")
            expect(future.result(timeout=45), 202, requestId=original["id"], operation=operation,
                   targetVersion=original["target"], status="unconfirmed")
            message = "The original JVM exited before publication could be confirmed."
            receipt(original["id"], "unconfirmed", message=message)
            jvm, _ = active_version(current)
            assert jvm != original["jvm"] and row(original["id"])["exited"]
            run_echo("newer")
            assert engine_publishes() == 1
            crash_go()
            receipt(original["id"], "unconfirmed", message=message)
            assert row(original["id"])["exited"] and row()["current"] == current
            emit("recoveryBoundary", point="originalContainerExit", operation=operation,
                 request=original["id"], target=original["target"], latest=row()["id"],
                 current=current, served=current, originalPod=original["pod"], replacementJvm=jvm)

        fixture.stage = "Go misses all original JVM exit evidence"
        revision = stage("missed-exit")
        gate_wait = gate("publish", "before")
        future = executor.submit(publish, revision)
        gate_wait()
        missed = after(original["order"], dispatched=True)
        kill_main(MANAGEMENT, fixture.pod(MANAGEMENT, "loomspan-cloud"))
        fixture.stop_workload(MANAGEMENT, "loomspan-cloud")
        fixture.stop_workload(ENGINE, "execution-engine")
        fixture.kube("-n", ENGINE, "scale", engine, "--replicas=1")
        fixture.kube("-n", ENGINE, "rollout", "status", engine, "--timeout=120s")
        fixture.kube("-n", MANAGEMENT, "scale", cloud, "--replicas=1")
        fixture.kube("-n", MANAGEMENT, "rollout", "status", cloud, "--timeout=120s")
        interrupted(future)
        receipt(missed["id"], "unconfirmed", message="Installation is unconfirmed and may still complete.")
        assert fixture.pod(ENGINE, "execution-engine")["metadata"]["uid"] != missed["pod"]
        assert row(missed["id"])["exited"] is None and row()["current"] == current
        active_version(current)
        run_echo("newer")
        assert engine_publishes() == 1
        emit("recoveryBoundary", point="missedExit", request=missed["id"], target=missed["target"],
             latest=row()["id"], current=current, served=current)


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
    def restored():
        state = fixture.snapshot()
        if any(row["namespace"] == namespace and row["publicationVersion"] == version for row in state["namespaces"]):
            return state
        return None
    state = wait_until(restored, "restored publication on replacement")
    assert state["instanceId"] != durable["instanceId"]
    replacement_statuses = []
    def restored_invoke():
        candidate = call(hello)
        replacement_statuses.append(candidate[0])
        if candidate[0] == 503:
            expect(candidate, 503, **offline)
            return None
        return expect(candidate, 200, result="staged/hello")
    response = wait_until(restored_invoke, "Cloud routes to the restored generation")
    assert response["sessionId"] and started() == ["1"] and fixture.sql(
        f"SELECT current_publication_request_id FROM cloud_applications WHERE namespace='{namespace}'") == request_id
    emit("trace", sessionId=fail["sessionId"], path=path.removeprefix(TRACE_ROOT + "/"),
         sha256=checksum, terminal="TRACE_COMPLETED", oldUid=durable["podUid"], newUid=replacement,
         offlineStatus=503, restoredStatus=200, restoredVersion=version, newJavaCalls=1, mountedAt=[MANAGEMENT, ENGINE])

    fixture.stage = "active ingress routing evidence"
    query = fixture.kube("-n", "default", "logs", "deploy/phase1-traefik")
    access = [json.loads(line) for line in query.splitlines() if line.startswith("{")]
    calls = [entry for entry in access if entry.get("RequestPath") == invoke_path and entry.get("RequestMethod") == "POST"]
    assert len(calls) == 14 + len(replacement_statuses), [(row.get("DownstreamStatus"), row.get("RouterName")) for row in calls]
    assert all(row.get("RouterName") == route["name"] for row in calls)
    assert [line["DownstreamStatus"] for line in calls] == [
        409, 404, 200, 500, 400, 503, 200, 200, 413, 200, 413, 200, 502, 503, *replacement_statuses]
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
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--mission-timeout-rollout", action="store_true")
    modes.add_argument("--publication-recovery", action="store_true")
    modes.add_argument("--phase-two-lifecycle", action="store_true")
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
            elif args.publication_recovery:
                publication_recovery(fixture)
            elif args.phase_two_lifecycle:
                phase_two_lifecycle(fixture)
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
