package k3s

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

const inspectorPrefix = "loomspan-timeout-inspector-"

func runFakeDeployment(dir string, f *fixture, event kubeEvent) (bool, error) {
	args := event.Args
	switch args[2] {
	case "apply", "create":
		if len(event.Documents) != 1 {
			return false, nil
		}
		object := kubeObject(event.Documents[0])
		r := object.resource()
		switch args[2] {
		case "create":
			if r.kind == "pod" && strings.HasPrefix(r.name, "loomspan-probe-") {
				if slices.Contains(args, "--dry-run=server") {
					return true, json.NewEncoder(os.Stdout).Encode(object)
				}
				object.object("metadata")["uid"] = r.name + "-uid"
				message := r.name
				phase := "Succeeded"
				if path, ok := strings.CutPrefix(f.Fail, "probe:"); ok {
					message = path
					phase = "Failed"
				}
				object["status"] = document{"phase": phase, "containerStatuses": []document{{"name": "probe", "state": document{"terminated": document{"message": message}}}}}
				f.Objects[fixtureResourceKey(r)] = object
				if err := writeFixture(dir, *f); err != nil {
					return true, err
				}
				return true, json.NewEncoder(os.Stdout).Encode(object)
			}
			if r.kind != "pod" || !strings.HasPrefix(r.name, inspectorPrefix) {
				return false, nil
			}
		case "apply":
			if r.kind == "certificate" {
				return false, nil
			}
			if !slices.Contains(args, "--server-side") || !slices.Contains(args, installerFieldManager) {
				return true, errors.New("runtime apply must be server-side with the installer field manager")
			}
		}
		key := fixtureResourceKey(r)
		if f.Fail == "runtime:"+key ||
			(f.Fail == "ingress-dry-run" && r.kind == "ingressroute" && slices.Contains(args, "--dry-run=server")) {
			return true, errors.New("Forbidden")
		}
		if f.Fail == "pin:"+key {
			object.object("spec", "template", "spec")["nodeName"] = "unverified-worker"
		}
		if f.Fail == "admit:"+key {
			if r.kind == "deployment" {
				pod := object.object("spec", "template", "spec")
				container := kubeObject(pod.value("containers").([]any)[0].(map[string]any))
				container.object("readinessProbe")["periodSeconds"] = 42
			} else if r.kind == "ingressroute" {
				object.object("spec")["entryPoints"] = []string{"unexpected"}
			} else if r.kind == "service" {
				ports := object.value("spec", "ports").([]any)
				ports[0].(map[string]any)["protocol"] = "UDP"
			} else if r.kind == "networkpolicy" {
				spec := object.object("spec")
				spec["ingress"] = append(spec.value("ingress").([]any), document{})
			}
		}
		if f.Fail == "expose:"+key {
			object.object("spec")["externalIPs"] = []string{"192.0.2.40"}
		}
		if slices.Contains(args, "--dry-run=server") {
			if replicas := object.value("spec", "replicas"); replicas != nil && f.ScaleOwnsReplicas[key] &&
				replicas != kubeObject(f.Objects[key]).value("spec", "replicas") {
				return true, errors.New("Conflict: replica field is owned by the scale subresource")
			}
			return true, json.NewEncoder(os.Stdout).Encode(object)
		}
		meta := object.object("metadata")
		old := kubeObject(f.Objects[key])
		if version := object.string("metadata", "resourceVersion"); version != "" &&
			(version != old.string("metadata", "resourceVersion") || object.uid() != old.uid()) {
			return true, errors.New("Conflict")
		}
		if old == nil {
			f.NextBootstrapUID++
			meta["uid"] = "go-runtime-" + strconv.Itoa(f.NextBootstrapUID)
		} else {
			meta["uid"] = old.uid()
		}
		if r.kind == "deployment" {
			replicaCount, err := strconv.Atoi(fmt.Sprint(object.value("spec", "replicas")))
			if err != nil {
				return true, errors.New("expected a numeric deployment replica count")
			}
			replicas := float64(replicaCount)
			if f.ScaleOwnsReplicas[key] && old.value("spec", "replicas") != replicas {
				return true, errors.New("Conflict: replica field is owned by the scale subresource")
			}
			generation, _ := old.value("metadata", "generation").(float64)
			previous, _ := json.Marshal(old.value("spec"))
			desired, _ := json.Marshal(object.value("spec"))
			if old == nil || !bytes.Equal(previous, desired) {
				generation++
			}
			meta["generation"] = generation
			meta["resourceVersion"] = strconv.FormatInt(int64(generation), 10)
			object["status"] = fixtureDeploymentStatus(generation, replicas)
		}
		if r.kind == "pod" {
			phase := "Succeeded"
			if f.PolicyError != "" {
				phase = "Failed"
			}
			object["status"] = document{"phase": phase}
			if f.Fail == "admit-inspector" {
				object.object("spec")["hostNetwork"] = true
			}
		}
		f.Objects[key] = object
		if err := writeFixture(dir, *f); err != nil {
			return true, err
		}
		return true, json.NewEncoder(os.Stdout).Encode(object)
	case "logs":
		if len(args) < 4 || !strings.HasPrefix(args[3], inspectorPrefix) {
			return false, nil
		}
		if f.Fail == "inspector-logs" {
			return true, errors.New("Forbidden")
		}
		if !slices.Contains(args, "--limit-bytes=1024") || !slices.Contains(args, "inspector") {
			return true, errors.New("expected bounded inspector container logs")
		}
		budgets := f.PolicyJSON
		if budgets == "" {
			budgets = `{"default":"60s","maximum":"120s","engine":"135s","public":"150s","publicNanoseconds":"150000000000"}`
		}
		_, err := fmt.Fprintln(os.Stdout, budgets)
		return true, err
	case "delete":
		if len(args) > 4 && strings.Contains(args[4], "/pods/loomspan-probe-") {
			parts := strings.Split(args[4], "/")
			key := "pod/" + parts[4] + "/" + parts[6]
			if kubeObject(event.Documents[0]).string("preconditions", "uid") != kubeObject(f.Objects[key]).uid() {
				return true, errors.New("Conflict")
			}
			delete(f.Objects, key)
			return true, writeFixture(dir, *f)
		}
		if len(args) >= 5 && strings.HasPrefix(args[4], "/api/v1/namespaces/"+managementNS+"/services/") {
			if args[3] != "--raw" || len(event.Documents) != 1 {
				return true, errors.New("expected UID-guarded service cleanup")
			}
			name := args[4][strings.LastIndexByte(args[4], '/')+1:]
			key := "service/" + managementNS + "/" + name
			object := kubeObject(f.Objects[key])
			if object == nil || kubeObject(event.Documents[0]).string("preconditions", "uid") != object.uid() || f.Fail == "delete:"+key {
				return true, errors.New("Conflict")
			}
			delete(f.Objects, key)
			return true, writeFixture(dir, *f)
		}
		if len(args) < 5 || !strings.HasPrefix(args[4], "/api/v1/namespaces/"+managementNS+"/pods/"+inspectorPrefix) {
			return false, nil
		}
		if args[3] != "--raw" || len(event.Documents) != 1 {
			return true, errors.New("expected UID-guarded inspector cleanup")
		}
		if f.Fail == "inspector-cleanup" {
			return true, errors.New("Forbidden")
		}
		name := args[4][strings.LastIndexByte(args[4], '/')+1:]
		key := "pod/" + managementNS + "/" + name
		object := kubeObject(f.Objects[key])
		if object == nil || kubeObject(event.Documents[0]).string("preconditions", "uid") != object.uid() {
			return true, errors.New("Conflict")
		}
		delete(f.Objects, key)
		return true, writeFixture(dir, *f)
	case "scale":
		name := strings.TrimPrefix(args[3], "deployment/")
		namespaceIndex := slices.Index(args, "-n")
		if namespaceIndex == -1 {
			return true, errors.New("missing scale namespace")
		}
		key := "deployment/" + args[namespaceIndex+1] + "/" + name
		object := kubeObject(f.Objects[key])
		replicas, _ := object.value("spec", "replicas").(float64)
		to, scaleErr := strconv.Atoi(strings.TrimPrefix(args[4], "--replicas="))
		if object == nil || scaleErr != nil || to < 0 || to > 1 || replicas == float64(to) || object.string("metadata", "resourceVersion") == "" ||
			!slices.Contains(args, "--resource-version="+object.string("metadata", "resourceVersion")) ||
			!slices.Contains(args, "--current-replicas="+strconv.FormatInt(int64(replicas), 10)) ||
			(f.Fail == "scale/"+name && to == 0) || (f.Fail == "start/"+name && to == 1) {
			return true, errors.New("Conflict")
		}
		generation, _ := object.value("metadata", "generation").(float64)
		generation++
		object.object("spec")["replicas"] = to
		object.object("metadata")["generation"] = generation
		object.object("metadata")["resourceVersion"] = strconv.FormatInt(int64(generation), 10)
		object["status"] = fixtureDeploymentStatus(generation, float64(to))
		if f.ScaleOwnsReplicas == nil {
			f.ScaleOwnsReplicas = make(map[string]bool)
		}
		f.ScaleOwnsReplicas[key] = true
		return true, writeFixture(dir, *f)
	case "get":
		if len(args) >= 7 && args[3] == "pods" {
			if i := slices.Index(args, "-l"); i != -1 {
				name := strings.TrimPrefix(args[i+1], "app.kubernetes.io/name=")
				namespace := args[slices.Index(args, "-n")+1]
				key := "deployment/" + namespace + "/" + name
				items := []document{}
				dep := kubeObject(f.Objects[key])
				if name == "execution-engine" && dep.value("spec", "replicas") == float64(1) {
					spec := dep.object("spec", "template", "spec")
					spec["nodeName"] = "worker"
					items = append(items, document{"metadata": document{"name": "execution-engine-one", "namespace": namespace}, "spec": spec, "status": document{"phase": "Running"}})
				}
				if f.DrainPodReads[key] > 0 {
					f.DrainPodReads[key]--
					if err := writeFixture(dir, *f); err != nil {
						return true, err
					}
					items = append(items, document{"metadata": document{
						"name": name + "-old", "namespace": namespace, "deletionTimestamp": "synthetic",
					}})
				}
				return true, json.NewEncoder(os.Stdout).Encode(document{"items": items})
			}
		}
		if len(args) < 7 || args[3] != "deployment" {
			return false, nil
		}
		index := slices.Index(args, "-n")
		if index == -1 {
			return false, nil
		}
		key := "deployment/" + args[index+1] + "/" + args[4]
		object := kubeObject(f.Objects[key])
		if object == nil {
			return false, nil
		}
		if reads, blocked := f.RolloutReadsBeforeBlock[key]; blocked {
			if reads == 0 {
				time.Sleep(30 * time.Second)
				return true, errors.New("fixture blocked rollout read")
			}
			f.RolloutReadsBeforeBlock[key]--
			if err := writeFixture(dir, *f); err != nil {
				return true, err
			}
		}
		if f.HoldRollout[key] == 0 || object.value("spec", "replicas") == float64(0) {
			return false, nil
		}
		if f.HoldRollout[key] > 0 {
			f.HoldRollout[key]--
			if err := writeFixture(dir, *f); err != nil {
				return true, err
			}
		}
		generation := object.value("metadata", "generation")
		object["status"] = document{"observedGeneration": generation, "replicas": 2, "updatedReplicas": 1, "readyReplicas": 1, "availableReplicas": 1,
			"conditions": []document{{"type": "Available", "status": "True"}}}
		return true, json.NewEncoder(os.Stdout).Encode(object)
	default:
		return false, nil
	}
}

func fixtureDeploymentStatus(generation, replicas float64) document {
	return document{"observedGeneration": generation, "replicas": replicas, "updatedReplicas": replicas,
		"readyReplicas": replicas, "availableReplicas": replicas}
}
