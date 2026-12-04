package cloudbackend

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	engineNamespace = "loomspan-engine"
	engineLabel     = "app.kubernetes.io/name"
	engineName      = "execution-engine"
	podCollection   = "/api/v1/namespaces/" + engineNamespace + "/pods"
	serviceAccount  = "/var/run/secrets/kubernetes.io/serviceaccount"
	podListLimit    = 4 << 20
	podEventLimit   = 1 << 20
)

type EnginePod struct {
	Namespace, Name, UID, IP string
	Ready, Terminating       bool
	ContainerID              string
	containerTerminated      bool
}

func (pod EnginePod) samePeer(other EnginePod) bool {
	return pod.Namespace == other.Namespace && pod.Name == other.Name && pod.UID == other.UID && pod.IP == other.IP
}

type engineExit struct {
	identity    EngineIdentity
	containerID string
	finishedAt  time.Time
}

type podUpdate func(pods map[string]EnginePod, synchronized bool, exits ...engineExit)
type podSource func(context.Context, *slog.Logger, podUpdate)

type podWatcher struct {
	api        string
	projection string
	client     *http.Client
	wait       func(context.Context, time.Duration) bool
}

func inClusterPods(ctx context.Context, logger *slog.Logger, update podUpdate) {
	const initialDelay = time.Second
	for delay := initialDelay; ctx.Err() == nil; delay = min(delay*2, 15*time.Second) {
		host, port := os.Getenv("KUBERNETES_SERVICE_HOST"), os.Getenv("KUBERNETES_SERVICE_PORT")
		portNumber, err := strconv.ParseUint(port, 10, 16)
		if net.ParseIP(host) != nil && err == nil && portNumber > 0 {
			watcher, err := newPodWatcher("https://"+net.JoinHostPort(host, port), serviceAccount)
			if err == nil {
				watcher.run(ctx, logger, update)
				return
			}
		}
		if delay == initialDelay {
			logger.Warn("Engine Pod discovery is waiting for Kubernetes service account configuration")
		}
		if !waitFor(ctx, delay) {
			return
		}
	}
}

func newPodWatcher(api, projection string) (*podWatcher, error) {
	ca, err := readSmallFile(filepath.Join(projection, "ca.crt"))
	if err != nil {
		return nil, errors.New("cannot read Kubernetes service account CA")
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		return nil, errors.New("invalid Kubernetes service account CA")
	}
	transport := &http.Transport{
		DialContext:            (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:    5 * time.Second,
		ResponseHeaderTimeout:  10 * time.Second,
		MaxResponseHeaderBytes: 64 << 10,
		IdleConnTimeout:        90 * time.Second,
		DisableCompression:     true,
		TLSClientConfig:        &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
	}
	return &podWatcher{
		api: api, projection: projection, wait: waitFor,
		client: &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}, nil
}

func (watcher *podWatcher) run(ctx context.Context, logger *slog.Logger, update podUpdate) {
	defer watcher.client.CloseIdleConnections()
	var lastFailure string
	for delay := 250 * time.Millisecond; ctx.Err() == nil; {
		pods, version, exits, err := watcher.list(ctx)
		if err == nil {
			err = watcher.watch(ctx, pods, version, exits, func(pods map[string]EnginePod, synchronized bool, exits ...engineExit) {
				delay = 250 * time.Millisecond
				lastFailure = ""
				update(pods, synchronized, exits...)
			})
		}
		update(nil, false)
		if ctx.Err() != nil {
			return
		}
		if reason := err.Error(); reason != lastFailure {
			logger.Warn("Engine Pod watch unavailable", "reason", reason)
			lastFailure = reason
		}
		if !watcher.wait(ctx, delay) {
			return
		}
		delay = min(delay*2, 15*time.Second)
	}
}

func (watcher *podWatcher) request(ctx context.Context, parameters url.Values) (*http.Response, error) {
	token, err := readSmallFile(filepath.Join(watcher.projection, "token"))
	if err != nil || strings.TrimSpace(string(token)) == "" {
		return nil, errors.New("missing Kubernetes service account token")
	}
	parameters.Set("labelSelector", engineLabel+"="+engineName)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, watcher.api+podCollection+"?"+parameters.Encode(), nil)
	if err != nil {
		return nil, errors.New("invalid Kubernetes API URL")
	}
	request.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Accept-Encoding", "identity")
	response, err := watcher.client.Do(request)
	if err != nil {
		return nil, errors.New("Kubernetes API connection failed")
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, fmt.Errorf("Kubernetes API returned HTTP %d", response.StatusCode)
	}
	mediaType, _, _ := mime.ParseMediaType(response.Header.Get("Content-Type"))
	encoding := response.Header.Get("Content-Encoding")
	if mediaType != "application/json" || encoding != "" && !strings.EqualFold(encoding, "identity") {
		response.Body.Close()
		return nil, errors.New("unexpected Kubernetes API response encoding")
	}
	return response, nil
}

type podContainerState struct {
	Running    *struct{}
	Waiting    *struct{}
	Terminated *terminatedContainer
}

func (state podContainerState) conflicting() bool {
	return state.Running != nil && state.Waiting != nil ||
		state.Terminated != nil && (state.Running != nil || state.Waiting != nil)
}

type terminatedContainer struct {
	ContainerID string
	FinishedAt  string
	Message     string
}

const instanceMarker = "loomspan-console-instance="

var canonicalInstanceMarker = regexp.MustCompile(`\n` + instanceMarker +
	`([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})\n$`)

type podDocument struct {
	Metadata struct {
		Namespace, Name, UID string
		Labels               map[string]string
		DeletionTimestamp    *time.Time
	}
	Status struct {
		PodIP             string
		Conditions        []struct{ Type, Status string }
		ContainerStatuses []struct {
			Name, ContainerID string
			State             podContainerState
			LastState         podContainerState
		}
	}
}

func (document podDocument) pod() (EnginePod, error) {
	meta := document.Metadata
	if meta.Namespace != engineNamespace || meta.Labels[engineLabel] != engineName ||
		strings.TrimSpace(meta.Name) == "" || strings.TrimSpace(meta.UID) == "" {
		return EnginePod{}, errors.New("invalid Pod identity")
	}
	pod := EnginePod{Namespace: meta.Namespace, Name: meta.Name, UID: meta.UID,
		IP: document.Status.PodIP, Terminating: meta.DeletionTimestamp != nil}
	if pod.IP != "" && net.ParseIP(pod.IP) == nil {
		return EnginePod{}, errors.New("invalid Pod IP")
	}
	seenReady := false
	for _, condition := range document.Status.Conditions {
		if condition.Type == "Ready" {
			if seenReady {
				return EnginePod{}, errors.New("duplicate Pod readiness condition")
			}
			pod.Ready = condition.Status == "True"
			seenReady = true
		}
	}
	seenEngine := false
	for _, container := range document.Status.ContainerStatuses {
		if container.Name != engineName {
			continue
		}
		if seenEngine {
			return EnginePod{}, errors.New("duplicate engine container status")
		}
		seenEngine = true
		if container.State.Running != nil && container.State.Terminated == nil {
			pod.ContainerID = container.ContainerID
		}
		pod.containerTerminated = container.State.Terminated != nil
	}
	return pod, nil
}

func (document podDocument) engineExits() []engineExit {
	var exits []engineExit
	for _, container := range document.Status.ContainerStatuses {
		if container.Name != engineName {
			continue
		}
		current, previous := container.State, container.LastState
		if current.conflicting() || previous.conflicting() ||
			current.Terminated != nil && previous.Terminated != nil &&
				current.Terminated.ContainerID == previous.Terminated.ContainerID {
			return nil
		}
		for index, state := range []podContainerState{current, previous} {
			terminated := state.Terminated
			if terminated == nil || strings.TrimSpace(terminated.ContainerID) == "" ||
				strings.Count(terminated.Message, instanceMarker) != 1 {
				continue
			}
			if index == 0 && container.ContainerID != "" && terminated.ContainerID != container.ContainerID ||
				index == 1 && current.Running != nil && terminated.ContainerID == container.ContainerID {
				continue
			}
			marker := canonicalInstanceMarker.FindStringSubmatch(terminated.Message)
			finishedAt, err := time.Parse(time.RFC3339Nano, terminated.FinishedAt)
			if err == nil && !finishedAt.IsZero() && len(marker) == 2 {
				exits = append(exits, engineExit{
					identity:    EngineIdentity{PodUID: document.Metadata.UID, InstanceID: marker[1]},
					containerID: terminated.ContainerID, finishedAt: finishedAt,
				})
			}
		}
	}
	if len(exits) == 2 && exits[0].identity == exits[1].identity {
		return nil
	}
	return exits
}

func (watcher *podWatcher) list(parent context.Context) (map[string]EnginePod, string, []engineExit, error) {
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	response, err := watcher.request(ctx, url.Values{})
	if err != nil {
		return nil, "", nil, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, podListLimit+1))
	var list struct {
		Kind     string
		Metadata struct{ ResourceVersion, Continue string }
		Items    []podDocument
	}
	if err != nil || len(data) > podListLimit || json.Unmarshal(data, &list) != nil ||
		list.Kind != "PodList" || list.Items == nil || strings.TrimSpace(list.Metadata.ResourceVersion) == "" ||
		list.Metadata.Continue != "" {
		return nil, "", nil, errors.New("invalid or incomplete Kubernetes Pod list")
	}
	pods := make(map[string]EnginePod, len(list.Items))
	var exits []engineExit
	for _, item := range list.Items {
		pod, err := item.pod()
		if err != nil || pods[pod.UID].UID != "" {
			return nil, "", nil, errors.New("invalid or duplicate Kubernetes Pod in list")
		}
		pods[pod.UID] = pod
		exits = append(exits, item.engineExits()...)
	}
	return pods, list.Metadata.ResourceVersion, exits, nil
}

func (watcher *podWatcher) watch(parent context.Context, pods map[string]EnginePod, version string, listedExits []engineExit, update podUpdate) error {
	ctx, cancel := context.WithTimeout(parent, 310*time.Second)
	defer cancel()
	response, err := watcher.request(ctx, url.Values{
		"watch": {"true"}, "allowWatchBookmarks": {"true"}, "resourceVersion": {version}, "timeoutSeconds": {"300"},
	})
	if err != nil {
		return err
	}
	defer response.Body.Close()
	update(pods, true, listedExits...)
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 8192), podEventLimit)
	for scanner.Scan() {
		var event struct {
			Type   string
			Object json.RawMessage
		}
		if json.Unmarshal(scanner.Bytes(), &event) != nil {
			return errors.New("invalid Kubernetes Pod watch event")
		}
		switch event.Type {
		case "BOOKMARK":
			var bookmark struct {
				Metadata struct{ ResourceVersion string }
			}
			if json.Unmarshal(event.Object, &bookmark) != nil || strings.TrimSpace(bookmark.Metadata.ResourceVersion) == "" {
				return errors.New("invalid Kubernetes Pod watch bookmark")
			}
			continue
		case "ADDED", "MODIFIED", "DELETED":
			var item podDocument
			if json.Unmarshal(event.Object, &item) != nil {
				return errors.New("invalid Kubernetes Pod watch object")
			}
			pod, err := item.pod()
			if err != nil {
				return err
			}
			if event.Type == "DELETED" {
				delete(pods, pod.UID)
			} else {
				pods[pod.UID] = pod
			}
			update(pods, true, item.engineExits()...)
		case "ERROR":
			return errors.New("Kubernetes reported a Pod watch error")
		default:
			return errors.New("unknown Kubernetes Pod watch event")
		}
	}
	return errors.New("Kubernetes Pod watch ended")
}

func readSmallFile(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	const limit = 64 << 10
	content, err := io.ReadAll(io.LimitReader(file, limit+1))
	if len(content) > limit {
		return nil, errors.New("projected file exceeds its size bound")
	}
	return content, err
}
