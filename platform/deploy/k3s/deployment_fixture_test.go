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
			return true, json.NewEncoder(os.Stdout).Encode(object)
		}
		meta := object.object("metadata")
		old := kubeObject(f.Objects[key])
		if old == nil {
			f.NextBootstrapUID++
			meta["uid"] = "go-runtime-" + strconv.Itoa(f.NextBootstrapUID)
		} else {
			meta["uid"] = old.uid()
		}
		if r.kind == "deployment" {
			generation, _ := old.value("metadata", "generation").(float64)
			previous, _ := json.Marshal(old.value("spec"))
			desired, _ := json.Marshal(object.value("spec"))
			if old == nil || !bytes.Equal(previous, desired) {
				generation++
			}
			meta["generation"] = generation
			object["status"] = document{"observedGeneration": generation, "replicas": 1, "updatedReplicas": 1, "readyReplicas": 1, "availableReplicas": 1}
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
	case "get":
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
		if f.HoldRollout[key] == 0 {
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
